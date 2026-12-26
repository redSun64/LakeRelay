package cdcpipeline

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/redSun64/agent-data-studio/internal/direct"
	"github.com/redSun64/agent-data-studio/internal/engine"
	"github.com/redSun64/agent-data-studio/internal/model"
	"github.com/redSun64/agent-data-studio/internal/runner"
	"github.com/redSun64/agent-data-studio/internal/store"
)

const (
	// OLakeMinInitialWaitSeconds matches OLake v1.3.2 minCDCInitialWaitTime.
	// Passing a smaller value causes OLake's PG driver to silently fall back to 10800s (3h).
	OLakeMinInitialWaitSeconds = 120
	DefaultOLakeSyncInterval   = 5 * time.Minute
	olakeDefaultTimeout        = 15 * time.Minute
)

// OLakeConfig controls how Manager dispatches CDC capture through OLake Go
// driver binaries (github.com/datazip-inc/olake-go, Apache-2.0).
type OLakeConfig struct {
	// Engine selects CDC backend: "auto" (default), "olake", or "native".
	Engine       string
	SyncInterval time.Duration
	BinDir       string
	PostgresBin  string
	MySQLBin     string
	Bins         map[string]string
	RunTimeout   time.Duration
}

// olakeCheckpoint wraps the opaque OLake state.json inside cdc_jobs.published_position
// so checkpoint advancement commits in the exact same SQLite transaction as
// ducklake_publications, asset_versions, and cdc_batches.
type olakeCheckpoint struct {
	Engine   string          `json:"engine"`
	Family   string          `json:"family"`
	Position string          `json:"position"`
	State    json.RawMessage `json:"state"`
}

func (c OLakeConfig) normalized() OLakeConfig {
	out := c
	out.Engine = strings.ToLower(strings.TrimSpace(out.Engine))
	if out.Engine == "" {
		out.Engine = "auto"
	}
	if out.SyncInterval <= 0 {
		out.SyncInterval = DefaultOLakeSyncInterval
	}
	if out.RunTimeout <= 0 {
		out.RunTimeout = olakeDefaultTimeout
	}
	return out
}

// ResolveBinary returns the OLake Go CLI binary path for a connector family.
func (c OLakeConfig) ResolveBinary(family string) (string, error) {
	driver := model.OLakeDriverName(family)
	if driver == "" {
		return "", fmt.Errorf("OLake 暂不支持数据源家族 %s", family)
	}
	defaultName := "olake-" + driver
	var configured string
	if c.Bins != nil {
		configured = strings.TrimSpace(c.Bins[family])
	}
	if configured == "" {
		switch family {
		case model.FamilyPostgreSQL:
			configured = strings.TrimSpace(c.PostgresBin)
		case model.FamilyMySQL:
			configured = strings.TrimSpace(c.MySQLBin)
		}
	}
	if configured != "" {
		if st, err := os.Stat(configured); err == nil && !st.IsDir() {
			return configured, nil
		}
		return "", fmt.Errorf("配置的 OLake 二进制不存在: %s", configured)
	}
	candidates := []string{}
	if strings.TrimSpace(c.BinDir) != "" {
		candidates = append(candidates, filepath.Join(strings.TrimSpace(c.BinDir), defaultName))
	}
	candidates = append(candidates, filepath.Join("/usr/local/bin", defaultName))
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	if p, err := exec.LookPath(defaultName); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("未找到 OLake 驱动 %s（可通过 ADS_OLAKE_BIN_DIR 或 ADS_OLAKE_%s_BIN 指定）", defaultName, strings.ToUpper(driver))
}

func (c OLakeConfig) shouldUseOLake(family string) (string, bool, error) {
	cfg := c.normalized()
	switch cfg.Engine {
	case "native":
		return "", false, nil
	case "olake":
		bin, err := cfg.ResolveBinary(family)
		if err != nil {
			return "", false, err
		}
		return bin, true, nil
	default: // "auto"
		bin, err := cfg.ResolveBinary(family)
		if err != nil {
			return "", false, nil
		}
		return bin, true, nil
	}
}

func encodeOLakeCheckpoint(family string, stateBytes []byte) (string, error) {
	trimmed := strings.TrimSpace(string(stateBytes))
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return "", fmt.Errorf("OLake state.json 非法或为空")
	}
	pos := summarizeOLakePosition(family, []byte(trimmed))
	b, err := json.Marshal(olakeCheckpoint{
		Engine:   "olake",
		Family:   family,
		Position: pos,
		State:    json.RawMessage(trimmed),
	})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeOLakeCheckpoint(raw string) (olakeCheckpoint, bool) {
	var cp olakeCheckpoint
	if strings.TrimSpace(raw) == "" {
		return cp, false
	}
	if err := json.Unmarshal([]byte(raw), &cp); err != nil {
		return cp, false
	}
	if cp.Engine != "olake" || len(cp.State) == 0 {
		return cp, false
	}
	return cp, true
}

func summarizeOLakePosition(family string, stateBytes []byte) string {
	var doc struct {
		Global *struct {
			State map[string]any `json:"state"`
		} `json:"global"`
	}
	if err := json.Unmarshal(stateBytes, &doc); err != nil || doc.Global == nil || doc.Global.State == nil {
		return family + ":synced"
	}
	st := doc.Global.State
	if lsn, ok := st["lsn"].(string); ok && lsn != "" {
		return "LSN " + lsn
	}
	if scn := firstAny(st, "scn", "SCN"); scn != 0 {
		return fmt.Sprintf("SCN %v", scn)
	}
	if tok := firstString(st, "resume_token", "resumeToken"); tok != "" {
		if len(tok) > 32 {
			return "TOKEN " + tok[:32] + "..."
		}
		return "TOKEN " + tok
	}
	if ver := firstAny(st, "change_version", "changeVersion"); ver != 0 {
		return fmt.Sprintf("VER %v", ver)
	}
	if cur := firstString(st, "last_modified", "cursor", "offset"); cur != "" {
		if len(cur) > 40 {
			return cur[:40] + "..."
		}
		return cur
	}
	if inner, ok := st["state"].(map[string]any); ok {
		if gtid, ok := inner["gtid_set"].(string); ok && gtid != "" {
			if len(gtid) > 40 {
				return "GTID " + gtid[:40] + "..."
			}
			return "GTID " + gtid
		}
		if posMap, ok := inner["position"].(map[string]any); ok {
			name := firstString(posMap, "Name", "name")
			if name != "" {
				return fmt.Sprintf("%s:%v", name, firstAny(posMap, "Pos", "pos"))
			}
		}
		if name := firstString(inner, "name", "Name"); name != "" {
			return fmt.Sprintf("%s:%v", name, firstAny(inner, "pos", "Pos"))
		}
		if tok := firstString(inner, "resume_token", "resumeToken"); tok != "" {
			if len(tok) > 32 {
				return "TOKEN " + tok[:32] + "..."
			}
			return "TOKEN " + tok
		}
		if lsn := firstString(inner, "lsn", "LSN"); lsn != "" {
			return "LSN " + lsn
		}
		if scn := firstAny(inner, "scn", "SCN"); scn != 0 {
			return fmt.Sprintf("SCN %v", scn)
		}
	}
	return family + ":synced"
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func firstAny(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return 0
}

func olakeSSLMode(sslMode string) string {
	switch strings.ToLower(strings.TrimSpace(sslMode)) {
	case "require":
		return "require"
	case "verify-ca":
		return "verify-ca"
	case "verify-full":
		return "verify-full"
	case "", "disable":
		return "disable"
	default:
		// OLake Go v1.3.2 supports disable/require/verify-ca/verify-full (no "prefer").
		slog.Warn("olake cdc ssl mode mapped to disable", "configured", sslMode)
		return "disable"
	}
}

func buildOLakeSourceConfig(family string, conn model.Connection, password, schema, slotName, pubName string) (map[string]any, error) {
	ssl := map[string]any{"mode": olakeSSLMode(conn.SSLMode)}
	switch family {
	case model.FamilyPostgreSQL:
		if strings.TrimSpace(schema) == "" {
			schema = "public"
		}
		return map[string]any{
			"host":        conn.Host,
			"port":        conn.Port,
			"database":    conn.Database,
			"username":    conn.Username,
			"password":    password,
			"ssl":         ssl,
			"schemas":     []string{schema},
			"max_threads": 2,
			"update_method": map[string]any{
				"type":              "CDC",
				"replication_slot":  slotName,
				"publication":       pubName,
				"initial_wait_time": OLakeMinInitialWaitSeconds,
			},
		}, nil
	case model.FamilyMySQL:
		return map[string]any{
			"hosts":       conn.Host,
			"port":        conn.Port,
			"database":    conn.Database,
			"username":    conn.Username,
			"password":    password,
			"ssl":         ssl,
			"max_threads": 2,
			"update_method": map[string]any{
				"type":              "CDC",
				"initial_wait_time": OLakeMinInitialWaitSeconds,
			},
		}, nil
	case model.FamilySQLServer:
		if strings.TrimSpace(schema) == "" {
			schema = "dbo"
		}
		return map[string]any{
			"host":        conn.Host,
			"port":        conn.Port,
			"database":    conn.Database,
			"username":    conn.Username,
			"password":    password,
			"ssl":         ssl,
			"schemas":     []string{schema},
			"max_threads": 2,
			"update_method": map[string]any{
				"type":              "CDC",
				"initial_wait_time": OLakeMinInitialWaitSeconds,
			},
		}, nil
	case model.FamilyMongoDB:
		hosts := []string{fmt.Sprintf("%s:%d", conn.Host, conn.Port)}
		cfg := map[string]any{
			"hosts":       hosts,
			"database":    conn.Database,
			"username":    conn.Username,
			"password":    password,
			"ssl":         ssl,
			"max_threads": 2,
			"update_method": map[string]any{
				"type":              "CDC",
				"initial_wait_time": OLakeMinInitialWaitSeconds,
			},
		}
		return cfg, nil
	case model.FamilyOracle:
		return map[string]any{
			"host":        conn.Host,
			"port":        conn.Port,
			"database":    conn.Database,
			"username":    conn.Username,
			"password":    password,
			"ssl":         ssl,
			"max_threads": 2,
			"update_method": map[string]any{
				"type":              "CDC",
				"initial_wait_time": OLakeMinInitialWaitSeconds,
			},
		}, nil
	case model.FamilyKafka:
		bootstrap := conn.Host
		if conn.Port > 0 && !strings.Contains(bootstrap, ":") {
			bootstrap = fmt.Sprintf("%s:%d", bootstrap, conn.Port)
		}
		cfg := map[string]any{
			"bootstrap_servers": bootstrap,
			"max_threads":       2,
		}
		if strings.TrimSpace(conn.Database) != "" {
			cfg["consumer_group_id"] = conn.Database
		}
		if strings.TrimSpace(conn.Username) != "" && password != "" {
			cfg["protocol"] = map[string]any{
				"security_protocol": "SASL_SSL",
				"sasl_mechanism":    "PLAIN",
				"sasl_jaas_config": map[string]any{
					"username": conn.Username,
					"password": password,
				},
			}
		}
		return cfg, nil
	case model.FamilyS3:
		cfg := map[string]any{
			"bucket_name": conn.Database,
			"max_threads": 2,
		}
		if strings.TrimSpace(conn.Host) != "" {
			ep := strings.TrimSpace(conn.Host)
			if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
				scheme := "https"
				if olakeSSLMode(conn.SSLMode) == "disable" {
					scheme = "http"
				}
				ep = fmt.Sprintf("%s://%s", scheme, ep)
				if conn.Port > 0 && conn.Port != 80 && conn.Port != 443 {
					ep = fmt.Sprintf("%s:%d", ep, conn.Port)
				}
			}
			cfg["endpoint"] = ep
		}
		if strings.TrimSpace(conn.Username) != "" {
			cfg["access_key_id"] = conn.Username
		}
		if password != "" {
			cfg["secret_access_key"] = password
		}
		if strings.TrimSpace(schema) != "" {
			cfg["path_prefix"] = schema
		}
		return cfg, nil
	case model.FamilyDB2:
		return map[string]any{
			"host":        conn.Host,
			"port":        conn.Port,
			"database":    conn.Database,
			"username":    conn.Username,
			"password":    password,
			"ssl":         ssl,
			"max_threads": 2,
			"update_method": map[string]any{
				"type":              "CDC",
				"initial_wait_time": OLakeMinInitialWaitSeconds,
			},
		}, nil
	default:
		return nil, fmt.Errorf("OLake CDC 暂不支持数据源家族 %s", family)
	}
}

func buildOLakeDestConfig(localDir string) map[string]any {
	return map[string]any{
		"type": "PARQUET",
		"writer": map[string]any{
			"local_path": localDir,
		},
	}
}

type olakeAvailableStreams struct {
	Streams []struct {
		Stream struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"stream"`
	} `json:"streams"`
}

func buildOLakeSelectedStreams(availableJSON []byte, schema, table string) ([]byte, string, error) {
	var avail olakeAvailableStreams
	if err := json.Unmarshal(availableJSON, &avail); err != nil {
		return nil, "", fmt.Errorf("解析 OLake available_streams.json 失败: %w", err)
	}
	matchedNS := ""
	matchedName := ""
	for _, s := range avail.Streams {
		if strings.EqualFold(s.Stream.Namespace, schema) && strings.EqualFold(s.Stream.Name, table) {
			matchedNS = s.Stream.Namespace
			matchedName = s.Stream.Name
			break
		}
	}
	if matchedName == "" {
		return nil, "", fmt.Errorf("OLake 未在源库发现目标表 %s.%s", schema, table)
	}
	norm := true
	selected := map[string]any{
		"selected_streams": map[string]any{
			matchedNS: []map[string]any{
				{
					"stream_name":             matchedName,
					"partition_regex":         "",
					"sync_mode":               "cdc",
					"normalization":           &norm,
					"use_source_column_names": true,
					"destination_database":    matchedNS,
					"destination_table":       matchedName,
				},
			},
		},
	}
	b, err := json.MarshalIndent(selected, "", "  ")
	if err != nil {
		return nil, "", err
	}
	return b, matchedNS + "." + matchedName, nil
}

// ensurePostgresCDCPrereqs guarantees the publication and logical replication
// slot exist before OLake v1.3.2 runs (OLake validates them and fails loudly if absent).
func ensurePostgresCDCPrereqs(ctx context.Context, conn model.Connection, password, schema, table, slotName, pubName string) error {
	dsn := pgConnString(conn, password, false)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(2)

	var walLevel string
	if err := db.QueryRowContext(ctx, `SHOW wal_level`).Scan(&walLevel); err != nil {
		return fmt.Errorf("读取 PostgreSQL wal_level 失败: %w", err)
	}
	if !strings.EqualFold(walLevel, "logical") {
		return fmt.Errorf("PostgreSQL 需要 wal_level=logical 才能启用 CDC（当前为 %s）", walLevel)
	}

	var pubExists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_publication WHERE pubname=$1)`, pubName).Scan(&pubExists); err != nil {
		return err
	}
	if !pubExists {
		q := fmt.Sprintf(`CREATE PUBLICATION %s FOR TABLE %s.%s`, quotePGIdent(pubName), quotePGIdent(schema), quotePGIdent(table))
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("创建 PostgreSQL publication %s 失败: %w", pubName, err)
		}
	} else {
		var included bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_publication_tables WHERE pubname=$1 AND schemaname=$2 AND tablename=$3)`, pubName, schema, table).Scan(&included); err != nil {
			return err
		}
		if !included {
			return fmt.Errorf("现有 publication %s 未包含源表 %s.%s", pubName, schema, table)
		}
	}

	var slotExists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_replication_slots WHERE slot_name=$1)`, slotName).Scan(&slotExists); err != nil {
		return err
	}
	if !slotExists {
		if _, err := db.ExecContext(ctx, `SELECT pg_create_logical_replication_slot($1, 'pgoutput')`, slotName); err != nil {
			return fmt.Errorf("创建 PostgreSQL logical replication slot %s 失败: %w", slotName, err)
		}
	}
	return nil
}

func (m *Manager) runOLakeWorker(ctx context.Context, wsID, jobID, binPath string) {
	interval := m.OLake.normalized().SyncInterval
	for {
		if ctx.Err() != nil {
			return
		}
		if err := m.runOLakeCycle(ctx, wsID, jobID, binPath); err != nil {
			if ctx.Err() != nil {
				return
			}
			m.failJob(ctx, wsID, jobID, err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (m *Manager) runOLakeCycle(ctx context.Context, wsID, jobID, binPath string) error {
	job, err := m.Store.GetCDCJob(ctx, wsID, jobID)
	if err != nil {
		return err
	}
	ws, err := m.Store.GetWorkspace(ctx, wsID)
	if err != nil {
		return err
	}
	if !ws.DuckLakeEnabled {
		return fmt.Errorf("CDC 需要工作空间启用 DuckLake")
	}
	conn, err := m.Store.GetConnection(ctx, wsID, job.ConnectionID)
	if err != nil {
		return fmt.Errorf("CDC 任务引用的连接不存在")
	}
	if err := validateSyncConnection(conn); err != nil {
		return err
	}
	password, err := direct.ResolveConnectionPassword(conn, m.DataDir, "")
	if err != nil {
		return err
	}
	family := model.FamilyOfConnection(conn)

	// Load authoritative source schema & primary keys via existing lightweight SQL query.
	// Use native SQL connector for schema/slot prereqs only on PostgreSQL & MySQL;
	// all other OLake Go v1.3.2 drivers use OLake's own discover / Parquet schema directly.
	var cols []model.Column
	var pks []string
	var plan MappingPlan
	hasPlan := false
	if family == model.FamilyPostgreSQL || family == model.FamilyMySQL {
		connector, err := NewConnector(m.DataDir, conn, job)
		if err != nil {
			return err
		}
		sourceCols, sourcePKs, schemaErr := connector.LoadSchema(ctx)
		_ = connector.Close()
		if schemaErr != nil {
			return schemaErr
		}
		cols = sourceCols
		pks = job.PrimaryKeys
		if len(pks) == 0 {
			pks = sourcePKs
		}
		if len(pks) == 0 {
			return fmt.Errorf("源表 %s.%s 没有主键，暂不支持无主键表的 CDC", job.SourceSchema, job.SourceTable)
		}
		plan, err = BuildMappingPlan(cols, pks, job.ColumnMappings)
		if err != nil {
			return err
		}
		hasPlan = true
	} else {
		pks = job.PrimaryKeys
		if len(pks) == 0 {
			pks = []string{"_olake_id"}
		}
		cols = job.Columns
		if len(cols) > 0 {
			var perr error
			plan, perr = BuildMappingPlan(cols, pks, job.ColumnMappings)
			if perr != nil {
				return perr
			}
			hasPlan = true
		}
	}

	sourceSchema := job.SourceSchema
	if strings.TrimSpace(sourceSchema) == "" {
		if family == model.FamilyPostgreSQL {
			if conn.Schema != "" {
				sourceSchema = conn.Schema
			} else {
				sourceSchema = "public"
			}
		} else if family == model.FamilySQLServer {
			sourceSchema = "dbo"
		} else if family == model.FamilyMySQL {
			sourceSchema = conn.Database
		}
	}

	slotName, pubName := job.SlotName, job.PublicationName
	if family == model.FamilyPostgreSQL {
		if slotName == "" {
			slotName = cdcSlotName(job.ID)
		}
		if pubName == "" {
			pubName = cdcPublicationName(job.ID)
		}
		if err := ensurePostgresCDCPrereqs(ctx, conn, password, sourceSchema, job.SourceTable, slotName, pubName); err != nil {
			return err
		}
	}
	_ = m.Store.UpdateCDCJobMeta(ctx, wsID, jobID, slotName, pubName, cols)
	job.Columns = cols
	if len(job.PrimaryKeys) == 0 {
		job.PrimaryKeys = pks
	}
	job.SlotName = slotName
	job.PublicationName = pubName

	// Refuse starting a new OLake cycle if an earlier CDC publication is still pending recovery.
	if pending, perr := m.Store.ListPendingPublications(ctx, wsID); perr == nil {
		for _, p := range pending {
			if p.JobID == jobID {
				return fmt.Errorf("存在待确认的 CDC 发布 %s，请先执行 DuckLake 恢复", p.ID)
			}
		}
	}

	// Private per-cycle temp dir containing ephemeral config/secrets; deleted on exit.
	baseDir := m.jobDir(wsID, jobID)
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return err
	}
	runDir, err := os.MkdirTemp(baseDir, "olake-run-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(runDir)

	outDir := filepath.Join(runDir, "out")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return err
	}
	srcCfg, err := buildOLakeSourceConfig(family, conn, password, sourceSchema, slotName, pubName)
	if err != nil {
		return err
	}
	srcPath := filepath.Join(runDir, "source.json")
	dstPath := filepath.Join(runDir, "destination.json")
	availPath := filepath.Join(runDir, "available_streams.json")
	selPath := filepath.Join(runDir, "selected_streams.json")
	statePath := filepath.Join(runDir, "state.json")

	if err := writePrivateJSON(srcPath, srcCfg); err != nil {
		return err
	}
	if err := writePrivateJSON(dstPath, buildOLakeDestConfig(outDir)); err != nil {
		return err
	}

	runTimeout := m.OLake.normalized().RunTimeout
	env := runner.SafeEnv(map[string]string{"TELEMETRY_DISABLED": "true"})

	// Step 1: discover schema for streams v2 catalog files.
	// Omit --available-streams/--selected-streams so OLake creates them in runDir
	// instead of trying to read non-existent prior files.
	discRes := runner.Run(ctx, runTimeout, runDir, env, binPath, "discover",
		"--config", srcPath,
		"--destination", dstPath,
		"--max-discover-threads", "2",
	)
	if discRes.ExitCode != 0 {
		return fmt.Errorf("OLake discover 失败（退出码 %d）: %s", discRes.ExitCode, tailText(discRes.Stderr+"\n"+discRes.Stdout, 1200))
	}
	availBytes, err := os.ReadFile(availPath)
	if err != nil {
		return fmt.Errorf("读取 OLake available_streams.json 失败: %w", err)
	}
	selBytes, _, err := buildOLakeSelectedStreams(availBytes, sourceSchema, job.SourceTable)
	if err != nil {
		return err
	}
	if err := os.WriteFile(selPath, selBytes, 0o600); err != nil {
		return err
	}

	// Step 2: seed state.json strictly from the last confirmed published_position.
	// Omit --state on initial snapshot so OLake initializes a fresh checkpoint and writes runDir/state.json.
	prevPos := job.PublishedPosition
	mode := "incremental"
	syncArgs := []string{
		"sync",
		"--config", srcPath,
		"--destination", dstPath,
		"--available-streams", availPath,
		"--selected-streams", selPath,
	}
	if cp, ok := decodeOLakeCheckpoint(prevPos); ok {
		if err := os.WriteFile(statePath, cp.State, 0o600); err != nil {
			return err
		}
		syncArgs = append(syncArgs, "--state", statePath)
	} else {
		mode = "snapshot"
		_ = os.Remove(statePath)
	}

	// Step 3: run OLake sync (batch CDC to local Parquet).
	syncRes := runner.Run(ctx, runTimeout, runDir, env, binPath, syncArgs...)
	if syncRes.ExitCode != 0 {
		return fmt.Errorf("OLake sync 失败（退出码 %d）: %s", syncRes.ExitCode, tailText(syncRes.Stderr+"\n"+syncRes.Stdout, 1500))
	}

	stateBytes, err := os.ReadFile(statePath)
	if err != nil {
		// If OLake emitted no state file on a clean empty incremental run, keep running without new version.
		if errors.Is(err, os.ErrNotExist) && mode == "incremental" {
			_ = m.Store.UpdateCDCJobStatus(ctx, wsID, jobID, "running", "")
			return nil
		}
		return fmt.Errorf("读取 OLake state.json 失败: %w", err)
	}
	nextPos, err := encodeOLakeCheckpoint(family, stateBytes)
	if err != nil {
		return err
	}

	parquetFiles, err := findParquetFiles(outDir)
	if err != nil {
		return err
	}
	if len(parquetFiles) == 0 && mode == "incremental" {
		// No row changes in this interval: keep DuckLake snapshot clean.
		_ = m.Store.UpdateCDCJobStatus(ctx, wsID, jobID, "running", "")
		return nil
	}

	if !hasPlan {
		// Derive schema directly from the Parquet emitted by OLake for non-PG/MySQL drivers.
		if len(parquetFiles) == 0 {
			_ = m.Store.UpdateCDCJobStatus(ctx, wsID, jobID, "running", "")
			return nil
		}
		presentCols, derr := m.Engine.DescribeParquetColumns(ctx, parquetFiles)
		if derr != nil {
			return fmt.Errorf("读取 OLake Parquet 结构失败: %w", derr)
		}
		names := make([]string, 0, len(presentCols))
		for k := range presentCols {
			if !strings.HasPrefix(k, "_olake_") && !strings.HasPrefix(k, "_cdc_") && k != "_op_type" {
				names = append(names, k)
			}
		}
		sort.Strings(names)
		derivedCols := make([]model.Column, 0, len(names))
		for _, name := range names {
			colType := strings.TrimSpace(presentCols[name])
			if colType == "" {
				colType = "VARCHAR"
			}
			derivedCols = append(derivedCols, model.Column{Name: name, Type: colType})
		}
		_, hasOlakeID := presentCols["_olake_id"]
		derivedPKs := pks
		if len(derivedPKs) == 0 || (len(derivedPKs) == 1 && derivedPKs[0] == "_olake_id" && !hasOlakeID) {
			if hasOlakeID {
				derivedPKs = []string{"_olake_id"}
			} else if len(names) > 0 {
				derivedPKs = []string{names[0]}
			}
		}
		var perr error
		plan, perr = BuildMappingPlan(derivedCols, derivedPKs, job.ColumnMappings)
		if perr != nil {
			return perr
		}
		_ = m.Store.UpdateCDCJobMeta(ctx, wsID, jobID, slotName, pubName, derivedCols)
		job.Columns = derivedCols
		job.PrimaryKeys = derivedPKs
	}

	// Step 4: fold OLake append-only Parquet + apply columnMappings into a staged batch.parquet.
	nonce := store.NewID("olake")
	batchDir := filepath.Join(baseDir, "staging", nonce)
	if err := os.MkdirAll(batchDir, 0o700); err != nil {
		return err
	}
	stagedFile := filepath.Join(batchDir, "batch.parquet")
	liveCount, deleteCount, err := foldOLakeParquet(ctx, m.Engine, parquetFiles, plan, stagedFile, mode == "snapshot")
	if err != nil {
		_ = os.RemoveAll(batchDir)
		return err
	}

	files := []string{stagedFile}
	inputHash := hashFiles(files)
	batchKey := MakeBatchKey(job.ID, mode, prevPos, nextPos, []byte(inputHash))
	batch := &WALBatch{
		BatchKey:      batchKey,
		Mode:          mode,
		PositionStart: prevPos,
		PositionEnd:   nextPos,
		Columns:       plan.Columns,
		Files:         files,
		StagingDir:    batchDir,
		RowCount:      liveCount,
		DeleteCount:   deleteCount,
		CreatedAt:     model.NowISO(),
	}

	// Step 5: reuse existing DuckLake atomic publication + checkpoint confirmation.
	// ConfirmCDCPublication writes published_position = nextPos (containing OLake state.json)
	// in the exact same SQLite transaction as asset_versions and cdc_batches.
	if err := m.applyPreparedBatch(ctx, ws, &job, nil, 0, batch, plan); err != nil {
		return err
	}
	return nil
}

func writePrivateJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func findParquetFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".parquet") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func foldOLakeParquet(ctx context.Context, eng *engine.Engine, inputFiles []string, plan MappingPlan, targetPath string, isSnapshot bool) (int64, int64, error) {
	if len(inputFiles) == 0 {
		if !isSnapshot {
			return 0, 0, fmt.Errorf("OLake 增量批次没有 Parquet 文件")
		}
		if err := eng.WriteEmptyParquet(ctx, StageColumns(plan.Columns), targetPath); err != nil {
			return 0, 0, err
		}
		return 0, 0, nil
	}

	present, err := eng.DescribeParquetColumns(ctx, inputFiles)
	if err != nil {
		return 0, 0, fmt.Errorf("读取 OLake Parquet 结构失败: %w", err)
	}
	pqExpr := duckParquetListExpr(inputFiles)
	foldSQL, err := buildFoldOLakeSQL(pqExpr, present, plan)
	if err != nil {
		return 0, 0, err
	}
	live, deletes, err := eng.CopyQueryToParquet(ctx, foldSQL, CDCDeletedColumn, targetPath)
	if err != nil {
		return 0, 0, fmt.Errorf("折叠 OLake Parquet 失败: %w", err)
	}
	return live, deletes, nil
}

// buildFoldOLakeSQL builds the DuckDB SQL query that deduplicates append-only
// OLake CDC Parquet records per primary key, maps _op_type='d' to __cdc_deleted,
// and projects all enabled columns through MappingPlan.
func buildFoldOLakeSQL(pqExpr string, presentCols map[string]string, plan MappingPlan) (string, error) {
	if len(plan.SourcePKs) == 0 {
		return "", fmt.Errorf("OLake CDC 缺少主键列")
	}
	resolveCol := func(want string) (string, bool) {
		if actual, ok := presentCols[strings.ToLower(want)]; ok {
			return actual, true
		}
		return "", false
	}
	pkExprs := make([]string, 0, len(plan.SourcePKs))
	for _, pk := range plan.SourcePKs {
		actual, ok := resolveCol(pk)
		if !ok {
			return "", fmt.Errorf("OLake Parquet 缺少主键列 %s", pk)
		}
		pkExprs = append(pkExprs, quoteDuckIdent(actual))
	}

	var orderParts []string
	if cdcTS, ok := resolveCol("_cdc_timestamp"); ok {
		orderParts = append(orderParts, quoteDuckIdent(cdcTS)+" DESC NULLS LAST")
	}
	if cdcLSN, ok := resolveCol("_cdc_lsn"); ok {
		// Parse PostgreSQL hex LSN "HI/LO" numerically so ordering is exact across transactions
		// that share the same commit timestamp.
		lsnCol := quoteDuckIdent(cdcLSN)
		hiExpr := "TRY_CAST('0x' || split_part(" + lsnCol + ", '/', 1) AS UBIGINT)"
		loExpr := "TRY_CAST('0x' || split_part(" + lsnCol + ", '/', 2) AS UBIGINT)"
		orderParts = append(orderParts, hiExpr+" DESC NULLS LAST", loExpr+" DESC NULLS LAST")
	}
	if olTS, ok := resolveCol("_olake_timestamp"); ok {
		orderParts = append(orderParts, quoteDuckIdent(olTS)+" DESC NULLS LAST")
	}
	// Tie-break deterministically by file row order when timestamps match.
	orderParts = append(orderParts, "__ads_rn_in DESC")

	opExpr := "''"
	if opCol, ok := resolveCol("_op_type"); ok {
		opExpr = "COALESCE(LOWER(CAST(" + quoteDuckIdent(opCol) + " AS VARCHAR)), '')"
	}

	projections := make([]string, 0, len(plan.mappings)+1)
	for _, m := range plan.mappings {
		actual, ok := resolveCol(m.source)
		var expr string
		if !ok {
			expr = "CAST(NULL AS " + m.targetType + ")"
		} else {
			colSQL := quoteDuckIdent(actual)
			switch m.transform {
			case "mask_phone":
				s := "CAST(" + colSQL + " AS VARCHAR)"
				expr = "CASE WHEN " + colSQL + " IS NULL THEN NULL WHEN length(" + s + ") >= 7 THEN concat(substr(" + s + ", 1, 3), '****', right(" + s + ", 4)) ELSE '****' END"
			case "mask_email":
				s := "CAST(" + colSQL + " AS VARCHAR)"
				localPart := "split_part(" + s + ", '@', 1)"
				expr = "CASE WHEN " + colSQL + " IS NULL THEN NULL WHEN contains(" + s + ", '@') THEN concat(CASE WHEN length(" + localPart + ") > 0 THEN substr(" + localPart + ", 1, 1) ELSE '' END, '***@', substr(" + s + ", instr(" + s + ", '@') + 1)) ELSE '***' END"
			case "sha256":
				expr = "CASE WHEN " + colSQL + " IS NULL THEN NULL ELSE substr(sha256(CAST(" + colSQL + " AS VARCHAR)), 1, 16) END"
			default:
				expr = colSQL
			}
			if strings.TrimSpace(m.targetType) != "" {
				expr = "CAST(" + expr + " AS " + m.targetType + ")"
			}
		}
		projections = append(projections, expr+" AS "+quoteDuckIdent(m.target))
	}
	projections = append(projections, "("+opExpr+" = 'd') AS "+quoteDuckIdent(CDCDeletedColumn))

	return "WITH numbered AS (SELECT *, row_number() OVER () AS __ads_rn_in FROM " + pqExpr + "), " +
		"ranked AS (SELECT *, row_number() OVER (PARTITION BY " + strings.Join(pkExprs, ", ") +
		" ORDER BY " + strings.Join(orderParts, ", ") + ") AS __ads_dedup_rn FROM numbered) " +
		"SELECT " + strings.Join(projections, ", ") + " FROM ranked WHERE __ads_dedup_rn = 1", nil
}

func duckParquetListExpr(files []string) string {
	if len(files) == 1 {
		return "read_parquet(" + quoteDuckString(files[0]) + ")"
	}
	quoted := make([]string, len(files))
	for i, f := range files {
		quoted[i] = quoteDuckString(f)
	}
	return "read_parquet([" + strings.Join(quoted, ",") + "], union_by_name=true)"
}

func quoteDuckIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func quoteDuckString(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}

func tailText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[len(s)-maxLen:]
}
