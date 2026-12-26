package cdcpipeline

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/redSun64/agent-data-studio/internal/direct"
	"github.com/redSun64/agent-data-studio/internal/ducklake"
	"github.com/redSun64/agent-data-studio/internal/engine"
	"github.com/redSun64/agent-data-studio/internal/model"
	"github.com/redSun64/agent-data-studio/internal/store"
)

// TestOLakePostgresEndToEnd exercises the real OLake Go v1.3.2 driver against
// PostgreSQL logical replication and commits into a real DuckLake catalog.
// Set ADS_TEST_OLAKE_PG_HOST and ADS_OLAKE_POSTGRES_BIN to run it.
func TestOLakePostgresEndToEnd(t *testing.T) {
	host := os.Getenv("ADS_TEST_OLAKE_PG_HOST")
	bin := os.Getenv("ADS_OLAKE_POSTGRES_BIN")
	if host == "" || bin == "" {
		t.Skip("set ADS_TEST_OLAKE_PG_HOST and ADS_OLAKE_POSTGRES_BIN to run live OLake E2E test")
	}
	port, _ := strconv.Atoi(envOr("ADS_TEST_OLAKE_PG_PORT", "5432"))
	dbName := envOr("ADS_TEST_OLAKE_PG_DB", "appdb")
	user := envOr("ADS_TEST_OLAKE_PG_USER", "postgres")
	pass := envOr("ADS_TEST_OLAKE_PG_PASSWORD", "testpw")
	schema := envOr("ADS_TEST_OLAKE_PG_SCHEMA", "public")
	table := envOr("ADS_TEST_OLAKE_PG_TABLE", "orders")

	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng := engine.New(dataDir)
	dl := ducklake.NewManager(st, dataDir)
	eng.PinResolver = dl
	mgr := NewManager(st, eng, dl, dataDir)
	mgr.OLake = OLakeConfig{Engine: "olake", PostgresBin: bin}

	ws, err := st.GetWorkspace(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}
	encPass, err := direct.EncryptPassword(pass, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.CreateConnection(ctx, model.Connection{
		WorkspaceID:       ws.ID,
		Name:              "olake-e2e-pg",
		Kind:              "postgres",
		Dialect:           "postgresql",
		Purpose:           "sync",
		AllowSync:         true,
		AllowDirectQuery:  false,
		Host:              host,
		Port:              port,
		Database:          dbName,
		Schema:            schema,
		Username:          user,
		EncryptedPassword: encPass,
		SSLMode:           "disable",
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := st.CreateCDCJob(ctx, model.CDCJob{
		WorkspaceID:  ws.ID,
		ConnectionID: conn.ID,
		Name:         "orders_olake_e2e",
		SourceSchema: schema,
		SourceTable:  table,
		TargetSchema: "main",
		TargetTable:  "orders_olake_e2e",
		ColumnMappings: []model.SyncColumnMapping{
			{SourceColumn: "id", TargetColumn: "order_id", TargetType: "BIGINT", Enabled: true, Transform: "passthrough"},
			{SourceColumn: "customer", TargetColumn: "customer", TargetType: "VARCHAR", Enabled: true, Transform: "passthrough"},
			{SourceColumn: "phone", TargetColumn: "phone_mask", TargetType: "VARCHAR", Enabled: true, Transform: "mask_phone"},
			{SourceColumn: "amount", TargetColumn: "amount", TargetType: "BIGINT", Enabled: true, Transform: "passthrough"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Initial snapshot cycle (also auto-creates PG publication + logical slot).
	if err := mgr.runOLakeCycle(ctx, ws.ID, job.ID, bin); err != nil {
		t.Fatalf("snapshot cycle failed: %v", err)
	}
	snapJob, err := st.GetCDCJob(ctx, ws.ID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	snapCP, ok := decodeOLakeCheckpoint(snapJob.PublishedPosition)
	if !ok {
		t.Fatalf("expected olake checkpoint in published_position, got %q", snapJob.PublishedPosition)
	}
	t.Logf("SNAPSHOT OK: position=%s version=%s asset=%s", snapCP.Position, snapJob.CurrentVersionID, snapJob.CurrentAssetID)
	snapRows := queryAssetRows(t, ctx, eng, st, snapJob)
	assertRowsEqual(t, snapRows, []string{
		"1|alice|138****5678|100",
		"2|bob|139****4321|200",
	})

	// 2. Mutate PG: update, delete, insert + second update on same PK to test LSN folding.
	pgDB, err := sql.Open("pgx", pgConnString(conn, pass, false))
	if err != nil {
		t.Fatal(err)
	}
	defer pgDB.Close()
	for _, stmt := range []string{
		fmt.Sprintf("UPDATE %s.%s SET amount = 150 WHERE id = 1", quotePGIdent(schema), quotePGIdent(table)),
		fmt.Sprintf("DELETE FROM %s.%s WHERE id = 2", quotePGIdent(schema), quotePGIdent(table)),
		fmt.Sprintf("INSERT INTO %s.%s VALUES (3, 'carol', '13600001111', 300)", quotePGIdent(schema), quotePGIdent(table)),
		fmt.Sprintf("UPDATE %s.%s SET amount = 350 WHERE id = 3", quotePGIdent(schema), quotePGIdent(table)),
	} {
		if _, err := pgDB.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("mutate pg %q: %v", stmt, err)
		}
	}

	// 3. Incremental CDC cycle seeded strictly from published_position.
	if err := mgr.runOLakeCycle(ctx, ws.ID, job.ID, bin); err != nil {
		t.Fatalf("incremental cycle failed: %v", err)
	}
	incrJob, err := st.GetCDCJob(ctx, ws.ID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	incrCP, ok := decodeOLakeCheckpoint(incrJob.PublishedPosition)
	if !ok {
		t.Fatalf("expected olake checkpoint after incremental, got %q", incrJob.PublishedPosition)
	}
	if incrJob.CurrentVersionID == snapJob.CurrentVersionID {
		t.Fatalf("expected new asset version after incremental changes")
	}
	t.Logf("INCREMENTAL OK: position=%s version=%s", incrCP.Position, incrJob.CurrentVersionID)
	incrRows := queryAssetRows(t, ctx, eng, st, incrJob)
	assertRowsEqual(t, incrRows, []string{
		"1|alice|138****5678|150",
		"3|carol|136****1111|350",
	})

	// 4. Zero-change incremental cycle should NOT create a redundant asset version.
	if err := mgr.runOLakeCycle(ctx, ws.ID, job.ID, bin); err != nil {
		t.Fatalf("idle incremental cycle failed: %v", err)
	}
	idleJob, err := st.GetCDCJob(ctx, ws.ID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if idleJob.CurrentVersionID != incrJob.CurrentVersionID {
		t.Fatalf("idle incremental cycle should keep version %s, got %s", incrJob.CurrentVersionID, idleJob.CurrentVersionID)
	}
	t.Logf("IDLE NO-OP OK: version=%s unchanged", idleJob.CurrentVersionID)
}

// TestOLakeMySQLEndToEnd exercises the real OLake Go v1.3.2 MySQL/MariaDB driver
// against binlog CDC and commits into a real DuckLake catalog.
// Set ADS_TEST_OLAKE_MYSQL_HOST and ADS_OLAKE_MYSQL_BIN to run it.
func TestOLakeMySQLEndToEnd(t *testing.T) {
	host := os.Getenv("ADS_TEST_OLAKE_MYSQL_HOST")
	bin := os.Getenv("ADS_OLAKE_MYSQL_BIN")
	if host == "" || bin == "" {
		t.Skip("set ADS_TEST_OLAKE_MYSQL_HOST and ADS_OLAKE_MYSQL_BIN to run live OLake MySQL E2E test")
	}
	port, _ := strconv.Atoi(envOr("ADS_TEST_OLAKE_MYSQL_PORT", "3306"))
	dbName := envOr("ADS_TEST_OLAKE_MYSQL_DB", "shop")
	user := envOr("ADS_TEST_OLAKE_MYSQL_USER", "root")
	pass := envOr("ADS_TEST_OLAKE_MYSQL_PASSWORD", "testpw")
	table := envOr("ADS_TEST_OLAKE_MYSQL_TABLE", "orders")

	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng := engine.New(dataDir)
	dl := ducklake.NewManager(st, dataDir)
	eng.PinResolver = dl
	mgr := NewManager(st, eng, dl, dataDir)
	mgr.OLake = OLakeConfig{Engine: "olake", MySQLBin: bin}

	ws, err := st.GetWorkspace(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}
	encPass, err := direct.EncryptPassword(pass, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.CreateConnection(ctx, model.Connection{
		WorkspaceID:       ws.ID,
		Name:              "olake-e2e-mysql",
		Kind:              "mysql",
		Dialect:           "mysql",
		Purpose:           "sync",
		AllowSync:         true,
		AllowDirectQuery:  false,
		Host:              host,
		Port:              port,
		Database:          dbName,
		Schema:            dbName,
		Username:          user,
		EncryptedPassword: encPass,
		SSLMode:           "disable",
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := st.CreateCDCJob(ctx, model.CDCJob{
		WorkspaceID:  ws.ID,
		ConnectionID: conn.ID,
		Name:         "orders_olake_mysql_e2e",
		SourceSchema: dbName,
		SourceTable:  table,
		TargetSchema: "main",
		TargetTable:  "orders_olake_e2e",
		ColumnMappings: []model.SyncColumnMapping{
			{SourceColumn: "id", TargetColumn: "order_id", TargetType: "BIGINT", Enabled: true, Transform: "passthrough"},
			{SourceColumn: "customer", TargetColumn: "customer", TargetType: "VARCHAR", Enabled: true, Transform: "passthrough"},
			{SourceColumn: "phone", TargetColumn: "phone_mask", TargetType: "VARCHAR", Enabled: true, Transform: "mask_phone"},
			{SourceColumn: "amount", TargetColumn: "amount", TargetType: "BIGINT", Enabled: true, Transform: "passthrough"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Initial snapshot cycle.
	if err := mgr.runOLakeCycle(ctx, ws.ID, job.ID, bin); err != nil {
		t.Fatalf("mysql snapshot cycle failed: %v", err)
	}
	snapJob, err := st.GetCDCJob(ctx, ws.ID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	snapCP, ok := decodeOLakeCheckpoint(snapJob.PublishedPosition)
	if !ok {
		t.Fatalf("expected olake checkpoint in published_position, got %q", snapJob.PublishedPosition)
	}
	t.Logf("MYSQL SNAPSHOT OK: position=%s version=%s asset=%s", snapCP.Position, snapJob.CurrentVersionID, snapJob.CurrentAssetID)
	snapRows := queryAssetRows(t, ctx, eng, st, snapJob)
	assertRowsEqual(t, snapRows, []string{
		"1|alice|138****5678|100",
		"2|bob|139****4321|200",
	})

	// 2. Mutate MariaDB/MySQL: update, delete, insert + second update on same PK.
	myDB, err := sql.Open("mysql", mysqlConnConfig(conn, pass).FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer myDB.Close()
	for _, stmt := range []string{
		fmt.Sprintf("UPDATE `%s`.`%s` SET amount = 150 WHERE id = 1", dbName, table),
		fmt.Sprintf("DELETE FROM `%s`.`%s` WHERE id = 2", dbName, table),
		fmt.Sprintf("INSERT INTO `%s`.`%s` (id, customer, phone, amount) VALUES (3, 'carol', '13600001111', 300)", dbName, table),
		fmt.Sprintf("UPDATE `%s`.`%s` SET amount = 350 WHERE id = 3", dbName, table),
	} {
		if _, err := myDB.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("mutate mysql %q: %v", stmt, err)
		}
	}

	// 3. Incremental binlog CDC cycle seeded strictly from published_position.
	if err := mgr.runOLakeCycle(ctx, ws.ID, job.ID, bin); err != nil {
		t.Fatalf("mysql incremental cycle failed: %v", err)
	}
	incrJob, err := st.GetCDCJob(ctx, ws.ID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	incrCP, ok := decodeOLakeCheckpoint(incrJob.PublishedPosition)
	if !ok {
		t.Fatalf("expected olake checkpoint after mysql incremental, got %q", incrJob.PublishedPosition)
	}
	if incrJob.CurrentVersionID == snapJob.CurrentVersionID {
		t.Fatalf("expected new asset version after mysql incremental changes")
	}
	t.Logf("MYSQL INCREMENTAL OK: position=%s version=%s", incrCP.Position, incrJob.CurrentVersionID)
	incrRows := queryAssetRows(t, ctx, eng, st, incrJob)
	assertRowsEqual(t, incrRows, []string{
		"1|alice|138****5678|150",
		"3|carol|136****1111|350",
	})

	// 4. Zero-change incremental cycle should NOT create a redundant asset version.
	if err := mgr.runOLakeCycle(ctx, ws.ID, job.ID, bin); err != nil {
		t.Fatalf("mysql idle incremental cycle failed: %v", err)
	}
	idleJob, err := st.GetCDCJob(ctx, ws.ID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if idleJob.CurrentVersionID != incrJob.CurrentVersionID {
		t.Fatalf("mysql idle incremental cycle should keep version %s, got %s", incrJob.CurrentVersionID, idleJob.CurrentVersionID)
	}
	t.Logf("MYSQL IDLE NO-OP OK: version=%s unchanged", idleJob.CurrentVersionID)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func queryAssetRows(t *testing.T, ctx context.Context, eng *engine.Engine, st *store.Store, job model.CDCJob) []string {
	t.Helper()
	ver, err := st.GetAssetVersion(ctx, job.CurrentVersionID)
	if err != nil {
		t.Fatal(err)
	}
	if ver.DuckLake == nil {
		t.Fatalf("expected ducklake ref on asset version %s", ver.ID)
	}
	pin := model.AssetPin{
		AssetID:   job.CurrentAssetID,
		Name:      job.TargetTable,
		Schema:    job.TargetSchema,
		Version:   ver.Version,
		VersionID: ver.ID,
		DuckLake:  ver.DuckLake,
	}
	res, err := eng.ExecuteSQL(ctx, []model.AssetPin{pin},
		"SELECT order_id, customer, phone_mask, amount FROM "+quoteDuckIdent(job.TargetTable)+" ORDER BY order_id", nil, engine.QueryOptions{MaxRows: 100})
	if err != nil {
		t.Fatalf("query ducklake asset failed: %v", err)
	}
	out := make([]string, 0, len(res.Rows))
	for _, r := range res.Rows {
		out = append(out, fmt.Sprintf("%v|%v|%v|%v", r["order_id"], r["customer"], r["phone_mask"], r["amount"]))
	}
	return out
}

func assertRowsEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("row count mismatch:\n  got:  %v\n  want: %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row[%d] mismatch:\n  got:  %v\n  want: %v", i, got, want)
		}
	}
}
