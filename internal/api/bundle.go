package api

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

const (
	bundleFormatVersion = "1.0"
	bundleExportTTL     = 24 * time.Hour
	bundleMaxUploadSize = 512 << 20 // 512 MiB
	bundleMaxSingleFile = 256 << 20 // 256 MiB per extracted config/parquet check
)

type BundleInclude struct {
	Connections  bool `json:"connections"`
	SyncJobs     bool `json:"syncJobs"`
	CDCJobs      bool `json:"cdcJobs"`
	Models       bool `json:"models"`
	ModelData    bool `json:"modelData"`
	RawAssetData bool `json:"rawAssetData"`
	Workflows    bool `json:"workflows"`
	Tools        bool `json:"tools"`
	Endpoints    bool `json:"endpoints"`
	SavedQueries bool `json:"savedQueries"`
}

type BundleTableOption struct {
	Mode     string `json:"mode"`     // "all" | "sample" | "schema"
	RowLimit int64  `json:"rowLimit"` // used when Mode == "sample"
}

type BundleExportRequest struct {
	Format        string                       `json:"format"` // "zip" (default) | "yaml" | "toolbox_yaml"
	Include       BundleInclude                `json:"include"`
	ConnectionIDs []string                     `json:"connectionIds,omitempty"`
	ModelIDs      []string                     `json:"modelIds,omitempty"`
	WorkflowIDs   []string                     `json:"workflowIds,omitempty"`
	AssetIDs      []string                     `json:"assetIds,omitempty"`
	TableOptions  map[string]BundleTableOption `json:"tableOptions,omitempty"`
}

type BundleAssetEntry struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Schema   string         `json:"schema"`
	Origin   string         `json:"origin"`
	Folder   string         `json:"folder,omitempty"`
	RowCount int64          `json:"rowCount"`
	Columns  []model.Column `json:"columns"`
	File     string         `json:"file"`
	TrimMode string         `json:"trimMode"` // "all" | "sample" | "schema"
	Size     int64          `json:"sizeBytes"`
	SHA256   string         `json:"sha256"`
}

type BundleManifest struct {
	FormatVersion string             `json:"formatVersion"`
	SourceSlug    string             `json:"sourceWorkspace"`
	SourceName    string             `json:"sourceWorkspaceName"`
	ExportedAt    string             `json:"exportedAt"`
	Include       BundleInclude      `json:"include"`
	Counts        map[string]int     `json:"counts"`
	Assets        []BundleAssetEntry `json:"assets,omitempty"`
	Checksums     map[string]string  `json:"checksums"`
	Notes         []string           `json:"notes,omitempty"`
}

type BundleExportJob struct {
	ID             string `json:"id"`
	WorkspaceID    string `json:"workspaceId"`
	Format         string `json:"format"`
	Status         string `json:"status"` // "queued" | "running" | "completed" | "failed" | "canceled"
	Stage          string `json:"stage"`
	CurrentItem    string `json:"currentItem,omitempty"`
	ItemsDone      int    `json:"itemsDone"`
	ItemsTotal     int    `json:"itemsTotal"`
	BytesWritten   int64  `json:"bytesWritten"`
	EstimatedBytes int64  `json:"estimatedBytes"`
	FileName       string `json:"fileName"`
	Error          string `json:"error,omitempty"`
	CreatedAt      string `json:"createdAt"`
	FinishedAt     string `json:"finishedAt,omitempty"`
	ExpiresAt      string `json:"expiresAt,omitempty"`

	filePath string
	cancel   context.CancelFunc
}

type bundleManager struct {
	mu      sync.Mutex
	jobs    map[string]*BundleExportJob
	baseDir string
	sem     chan struct{}
}

func newBundleManager(dataDir string) *bundleManager {
	dir := filepath.Join(dataDir, "exports")
	_ = os.MkdirAll(dir, 0o700)
	return &bundleManager{
		jobs:    map[string]*BundleExportJob{},
		baseDir: dir,
		sem:     make(chan struct{}, 2),
	}
}

func (m *bundleManager) cleanupExpired() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for id, j := range m.jobs {
		if j.ExpiresAt == "" {
			continue
		}
		if exp, err := time.Parse(time.RFC3339, j.ExpiresAt); err == nil && now.After(exp) {
			if j.filePath != "" {
				_ = os.Remove(j.filePath)
			}
			delete(m.jobs, id)
		}
	}
}

func (m *bundleManager) list(wsID string) []BundleExportJob {
	m.cleanupExpired()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]BundleExportJob, 0)
	for _, j := range m.jobs {
		if j.WorkspaceID == wsID {
			out = append(out, *j)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (m *bundleManager) get(wsID, id string) (BundleExportJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok || j.WorkspaceID != wsID {
		return BundleExportJob{}, false
	}
	return *j, true
}

func (m *bundleManager) cancelAndDelete(wsID, id string) bool {
	m.mu.Lock()
	j, ok := m.jobs[id]
	if !ok || j.WorkspaceID != wsID {
		m.mu.Unlock()
		return false
	}
	cancel := j.cancel
	fp := j.filePath
	if j.Status == "queued" || j.Status == "running" {
		j.Status = "canceled"
		j.Stage = "canceled"
		j.FinishedAt = model.NowISO()
	} else {
		delete(m.jobs, id)
	}
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if fp != "" {
		_ = os.Remove(fp)
	}
	return true
}

func idFilterSet(ids []string) map[string]bool {
	if len(ids) == 0 {
		return nil
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if s := strings.TrimSpace(id); s != "" {
			set[s] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

func sanitizeBundleConn(c model.Connection) map[string]any {
	return map[string]any{
		"id": c.ID, "name": c.Name, "kind": c.Kind, "family": c.Family,
		"dialect": c.Dialect, "purpose": c.Purpose,
		"host": c.Host, "port": c.Port, "database": c.Database, "schema": c.Schema,
		"username": c.Username, "sslMode": c.SSLMode,
		"queryTimeoutSec": c.QueryTimeoutSec, "poolSize": c.PoolSize,
		"allowDirectQuery": c.AllowDirectQuery, "allowSync": c.AllowSync,
		"credentialsStripped": true,
	}
}

func sanitizeBundleEndpoint(ep model.Endpoint) map[string]any {
	return map[string]any{
		"id": ep.ID, "name": ep.Name, "slug": ep.Slug,
		"description": ep.Description, "toolIds": ep.ToolIDs,
		"authMode": ep.AuthMode, "publishedVersion": ep.PublishedVersion,
		"credentialsStripped": true,
	}
}

// handleBundleExport creates an async export job for .adsbundle.zip (or synchronous JSON/YAML download for config-only YAML).
func (s *Server) handleBundleExport(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	ws := workspaceFrom(r)
	var req BundleExportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "导出请求 JSON 非法: "+err.Error())
		return
	}
	req.Format = strings.ToLower(strings.TrimSpace(req.Format))
	if req.Format == "" {
		req.Format = "zip"
	}
	if req.Format != "zip" && req.Format != "yaml" && req.Format != "toolbox_yaml" {
		writeError(w, http.StatusBadRequest, "bad_request", "导出格式仅支持 zip / yaml / toolbox_yaml")
		return
	}

	if req.Format == "yaml" || req.Format == "toolbox_yaml" {
		raw, fileName, err := s.buildBundleYAML(r.Context(), ws, req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "export_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"format":   req.Format,
			"fileName": fileName,
			"content":  raw,
		})
		return
	}

	// Estimate size & total items without scanning tables.
	estBytes := int64(0)
	assets, _ := s.store.ListAssets(r.Context(), ws.ID)
	assetFilter := idFilterSet(req.AssetIDs)
	selectedAssets := s.selectBundleAssets(assets, req.Include, assetFilter)
	for _, a := range selectedAssets {
		estBytes += int64(a.CompressedSizeMb * 1024 * 1024)
	}

	exportID := store.NewID("exp")
	ts := time.Now().UTC().Format("20060102-150405")
	fileName := fmt.Sprintf("%s-%s.adsbundle.zip", safeFilePart(ws.Slug), ts)
	filePath := filepath.Join(s.bundles.baseDir, exportID+".zip")

	ctx, cancel := context.WithCancel(context.Background())
	job := &BundleExportJob{
		ID:             exportID,
		WorkspaceID:    ws.ID,
		Format:         "zip",
		Status:         "running",
		Stage:          "collecting",
		ItemsTotal:     1 + len(selectedAssets),
		EstimatedBytes: estBytes,
		FileName:       fileName,
		CreatedAt:      model.NowISO(),
		filePath:       filePath,
		cancel:         cancel,
	}
	s.bundles.mu.Lock()
	s.bundles.jobs[exportID] = job
	s.bundles.mu.Unlock()
	s.hub.Publish(ws.ID, "bundle_export", *job)

	go s.runBundleExportJob(ctx, ws, exportID, req, selectedAssets, filePath)
	writeJSON(w, http.StatusAccepted, *job)
}

func (s *Server) selectBundleAssets(assets []model.Asset, inc BundleInclude, filter map[string]bool) []model.Asset {
	if !inc.ModelData && !inc.RawAssetData {
		return nil
	}
	out := make([]model.Asset, 0)
	for _, a := range assets {
		if filter != nil && !filter[a.ID] {
			continue
		}
		isModel := a.Origin == "sql_model"
		if isModel && inc.ModelData {
			out = append(out, a)
		} else if !isModel && inc.RawAssetData {
			out = append(out, a)
		}
	}
	return out
}

func (s *Server) updateExportJob(wsID, id string, fn func(*BundleExportJob)) {
	s.bundles.mu.Lock()
	j, ok := s.bundles.jobs[id]
	if !ok {
		s.bundles.mu.Unlock()
		return
	}
	fn(j)
	snap := *j
	s.bundles.mu.Unlock()
	s.hub.Publish(wsID, "bundle_export", snap)
}

func (s *Server) runBundleExportJob(ctx context.Context, ws model.Workspace, exportID string, req BundleExportRequest, assets []model.Asset, outPath string) {
	fail := func(err error) {
		_ = os.Remove(outPath)
		s.updateExportJob(ws.ID, exportID, func(j *BundleExportJob) {
			if j.Status == "canceled" {
				return
			}
			j.Status = "failed"
			j.Stage = "failed"
			j.Error = err.Error()
			j.FinishedAt = model.NowISO()
		})
	}

	tmpPath := outPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		fail(err)
		return
	}
	defer func() {
		if f != nil {
			_ = f.Close()
		}
		_ = os.Remove(tmpPath)
	}()

	zw := zip.NewWriter(f)
	manifest := BundleManifest{
		FormatVersion: bundleFormatVersion,
		SourceSlug:    ws.Slug,
		SourceName:    ws.Name,
		ExportedAt:    model.NowISO(),
		Include:       req.Include,
		Counts:        map[string]int{},
		Checksums:     map[string]string{},
		Notes:         []string{"数据源密码与 MCP Endpoint Token 已默认脱敏，导入后请补全凭据。"},
	}

	writeJSONEntry := func(entryName string, payload any) error {
		b, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		manifest.Checksums[entryName] = hex.EncodeToString(sum[:])
		w, err := zw.Create(entryName)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	}

	connFilter := idFilterSet(req.ConnectionIDs)
	modelFilter := idFilterSet(req.ModelIDs)
	wfFilter := idFilterSet(req.WorkflowIDs)

	if req.Include.Connections {
		list, err := s.store.ListConnections(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]map[string]any, 0, len(list))
		for _, c := range list {
			if connFilter != nil && !connFilter[c.ID] {
				continue
			}
			out = append(out, sanitizeBundleConn(c))
		}
		if err := writeJSONEntry("config/connections.json", out); err != nil {
			fail(err)
			return
		}
		manifest.Counts["connections"] = len(out)
	}
	if req.Include.SyncJobs {
		list, err := s.store.ListSyncJobs(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]model.SyncJob, 0, len(list))
		for _, j := range list {
			if connFilter != nil && !connFilter[j.ConnectionID] {
				continue
			}
			j.S3AccessRef = ""
			j.S3SecretRef = ""
			out = append(out, j)
		}
		if err := writeJSONEntry("config/sync_jobs.json", out); err != nil {
			fail(err)
			return
		}
		manifest.Counts["syncJobs"] = len(out)
	}
	if req.Include.CDCJobs {
		list, err := s.store.ListCDCJobs(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]model.CDCJob, 0, len(list))
		for _, j := range list {
			if connFilter != nil && !connFilter[j.ConnectionID] {
				continue
			}
			j.SlotName = ""
			j.PublicationName = ""
			j.PublishedPosition = ""
			out = append(out, j)
		}
		if err := writeJSONEntry("config/cdc_jobs.json", out); err != nil {
			fail(err)
			return
		}
		manifest.Counts["cdcJobs"] = len(out)
	}
	if req.Include.Models {
		list, err := s.store.ListModels(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]model.SqlModel, 0, len(list))
		for _, m := range list {
			if modelFilter != nil && !modelFilter[m.ID] {
				continue
			}
			out = append(out, m)
		}
		if err := writeJSONEntry("config/models.json", out); err != nil {
			fail(err)
			return
		}
		manifest.Counts["models"] = len(out)
	}
	if req.Include.Workflows {
		list, err := s.store.ListWorkflows(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]model.Workflow, 0, len(list))
		for _, wf := range list {
			if wfFilter != nil && !wfFilter[wf.ID] {
				continue
			}
			out = append(out, wf)
		}
		if err := writeJSONEntry("config/workflows.json", out); err != nil {
			fail(err)
			return
		}
		manifest.Counts["workflows"] = len(out)
	}
	if req.Include.Tools {
		list, err := s.store.ListTools(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		if err := writeJSONEntry("config/tools.json", list); err != nil {
			fail(err)
			return
		}
		manifest.Counts["tools"] = len(list)
	}
	if req.Include.Endpoints {
		list, err := s.store.ListEndpoints(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]map[string]any, 0, len(list))
		for _, ep := range list {
			out = append(out, sanitizeBundleEndpoint(ep))
		}
		if err := writeJSONEntry("config/endpoints.json", out); err != nil {
			fail(err)
			return
		}
		manifest.Counts["endpoints"] = len(out)
	}
	if req.Include.SavedQueries {
		list, err := s.store.ListSavedQueries(ctx, ws.ID)
		if err != nil {
			fail(err)
			return
		}
		if err := writeJSONEntry("config/saved_queries.json", list); err != nil {
			fail(err)
			return
		}
		manifest.Counts["savedQueries"] = len(list)
	}

	var written int64
	s.updateExportJob(ws.ID, exportID, func(j *BundleExportJob) {
		j.Stage = "packaging_data"
		j.ItemsDone = 1
	})

	// Package selected Parquet asset snapshots using zip.Store (Parquet is already ZSTD-compressed).
	for idx, asset := range assets {
		if ctx.Err() != nil {
			fail(ctx.Err())
			return
		}
		opt := req.TableOptions[asset.ID]
		mode := strings.ToLower(strings.TrimSpace(opt.Mode))
		if mode != "sample" && mode != "schema" {
			mode = "all"
		}
		label := fmt.Sprintf("%s.%s", safeFilePart(asset.Schema), safeFilePart(asset.Name))
		s.updateExportJob(ws.ID, exportID, func(j *BundleExportJob) {
			j.CurrentItem = label
			j.ItemsDone = 1 + idx
		})

		pqPath, rowCount, cleanup, err := s.materializeBundleAssetParquet(ctx, ws, asset, mode, opt.RowLimit)
		if err != nil {
			fail(fmt.Errorf("导出资产 %s 失败: %w", label, err))
			return
		}
		entryName := fmt.Sprintf("data/assets/%s.parquet", label)
		size, sumHex, err := writeZipStoredFile(zw, entryName, pqPath)
		if cleanup != nil {
			cleanup()
		}
		if err != nil {
			fail(err)
			return
		}
		written += size
		manifest.Checksums[entryName] = sumHex
		manifest.Assets = append(manifest.Assets, BundleAssetEntry{
			ID: asset.ID, Name: asset.Name, Schema: asset.Schema, Origin: asset.Origin,
			Folder: asset.Folder, RowCount: rowCount, Columns: asset.Columns,
			File: entryName, TrimMode: mode, Size: size, SHA256: sumHex,
		})
		s.updateExportJob(ws.ID, exportID, func(j *BundleExportJob) {
			j.BytesWritten = written
			j.ItemsDone = 2 + idx
		})
	}
	manifest.Counts["assets"] = len(manifest.Assets)

	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		fail(err)
		return
	}
	mw, err := zw.Create("manifest.json")
	if err != nil {
		fail(err)
		return
	}
	if _, err := mw.Write(mb); err != nil {
		fail(err)
		return
	}
	if err := zw.Close(); err != nil {
		fail(err)
		return
	}
	if err := f.Close(); err != nil {
		fail(err)
		return
	}
	f = nil
	if err := os.Rename(tmpPath, outPath); err != nil {
		fail(err)
		return
	}
	st, _ := os.Stat(outPath)
	finalSize := written
	if st != nil {
		finalSize = st.Size()
	}
	now := time.Now().UTC()
	s.updateExportJob(ws.ID, exportID, func(j *BundleExportJob) {
		j.Status = "completed"
		j.Stage = "completed"
		j.CurrentItem = ""
		j.ItemsDone = j.ItemsTotal
		j.BytesWritten = finalSize
		j.FinishedAt = now.Format(time.RFC3339)
		j.ExpiresAt = now.Add(bundleExportTTL).Format(time.RFC3339)
	})
	s.audit(ws.ID, "admin", "info", "system", "bundle_export", ws.Slug, 0,
		fmt.Sprintf("导出迁移包 %s（%d 项资产，%d bytes）", filepath.Base(outPath), len(manifest.Assets), finalSize))
}

func (s *Server) materializeBundleAssetParquet(ctx context.Context, ws model.Workspace, asset model.Asset, mode string, rowLimit int64) (string, int64, func(), error) {
	if asset.CurrentVersionID == "" {
		return "", 0, nil, fmt.Errorf("资产没有已发布版本")
	}
	ver, err := s.store.GetAssetVersion(ctx, asset.CurrentVersionID)
	if err != nil {
		return "", 0, nil, err
	}
	tmpDir, err := os.MkdirTemp("", "ads-bexp-*")
	if err != nil {
		return "", 0, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	srcPath := filepath.Join(tmpDir, "src.parquet")
	if ver.DuckLake != nil && s.duckLake != nil {
		pin := model.AssetPin{Name: asset.Name, Schema: asset.Schema, DuckLake: ver.DuckLake}
		if err := s.duckLake.ExportPin(ctx, pin, srcPath); err != nil {
			cleanup()
			return "", 0, nil, err
		}
	} else if ver.StoragePath != "" {
		if _, err := os.Stat(ver.StoragePath); err != nil {
			cleanup()
			return "", 0, nil, fmt.Errorf("找不到本地 Parquet 文件: %s", ver.StoragePath)
		}
		srcPath = ver.StoragePath
	} else {
		cleanup()
		return "", 0, nil, fmt.Errorf("暂不支持直接导出无本地/DuckLake 路径的资产")
	}

	if mode == "all" {
		return srcPath, ver.RowCount, cleanup, nil
	}
	outPath := filepath.Join(tmpDir, "trimmed.parquet")
	if mode == "schema" {
		if err := s.engine.WriteEmptyParquet(ctx, asset.Columns, outPath); err != nil {
			cleanup()
			return "", 0, nil, err
		}
		return outPath, 0, cleanup, nil
	}
	if rowLimit <= 0 {
		rowLimit = 10000
	}
	esc := strings.ReplaceAll(filepath.ToSlash(srcPath), "'", "''")
	q := fmt.Sprintf("SELECT * FROM read_parquet('%s') LIMIT %d", esc, rowLimit)
	live, _, err := s.engine.CopyQueryToParquet(ctx, q, "", outPath)
	if err != nil {
		cleanup()
		return "", 0, nil, err
	}
	return outPath, live, cleanup, nil
}

func writeZipStoredFile(zw *zip.Writer, entryName, srcPath string) (int64, string, error) {
	in, err := os.Open(srcPath)
	if err != nil {
		return 0, "", err
	}
	defer in.Close()
	hdr := &zip.FileHeader{
		Name:   entryName,
		Method: zip.Store, // Parquet is already ZSTD-compressed: avoid costly double compression!
	}
	hdr.Modified = time.Now().UTC()
	out, err := zw.CreateHeader(hdr)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), in)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Server) buildBundleYAML(ctx context.Context, ws model.Workspace, req BundleExportRequest) (string, string, error) {
	ts := time.Now().UTC().Format("20060102-150405")
	if req.Format == "toolbox_yaml" {
		conns, _ := s.store.ListConnections(ctx, ws.ID)
		tools, _ := s.store.ListTools(ctx, ws.ID)
		connFilter := idFilterSet(req.ConnectionIDs)
		sources := map[string]any{}
		for _, c := range conns {
			if c.Purpose != "direct" {
				continue
			}
			if connFilter != nil && !connFilter[c.ID] {
				continue
			}
			sources[c.Name] = map[string]any{
				"kind":     c.Kind,
				"host":     c.Host,
				"port":     c.Port,
				"database": c.Database,
				"user":     c.Username,
				"password": "${" + strings.ToUpper(safeFilePart(c.Kind)) + "_PASSWORD}",
			}
		}
		toolMap := map[string]any{}
		toolNames := []string{}
		for _, t := range tools {
			toolMap[t.Name] = map[string]any{
				"kind":        t.Kind,
				"source":      t.ConnectionID,
				"description": t.Description,
				"statement":   t.Content,
			}
			toolNames = append(toolNames, t.Name)
		}
		doc := map[string]any{
			"sources":  sources,
			"tools":    toolMap,
			"toolsets": map[string]any{ws.Slug: toolNames},
		}
		b, err := yaml.Marshal(doc)
		return string(b), fmt.Sprintf("%s-toolbox-%s.yaml", safeFilePart(ws.Slug), ts), err
	}

	bundle, err := s.workspaceBundle(ctx, ws)
	if err != nil {
		return "", "", err
	}
	if !req.Include.Connections {
		delete(bundle, "sources")
	}
	if !req.Include.SyncJobs {
		delete(bundle, "syncJobs")
	}
	if !req.Include.Models {
		delete(bundle, "models")
	}
	if !req.Include.Workflows {
		delete(bundle, "workflows")
	}
	if !req.Include.Tools {
		delete(bundle, "tools")
	}
	if !req.Include.Endpoints {
		delete(bundle, "endpoints")
	}
	b, err := yaml.Marshal(bundle)
	return string(b), fmt.Sprintf("%s-bundle-%s.yaml", safeFilePart(ws.Slug), ts), err
}

func (s *Server) handleListBundleExports(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{"exports": s.bundles.list(ws.ID)})
}

func (s *Server) handleDownloadBundleExport(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	exportID := chi.URLParam(r, "exportId")
	job, ok := s.bundles.get(ws.ID, exportID)
	if !ok || job.Status != "completed" || job.filePath == "" {
		writeError(w, http.StatusNotFound, "not_found", "导出包不存在或尚未完成")
		return
	}
	f, err := os.Open(job.filePath)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "导出文件已过期或被清理")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "io_error", err.Error())
		return
	}
	contentType := "application/zip"
	switch job.Format {
	case "csv":
		contentType = "text/csv; charset=utf-8"
	case "parquet":
		contentType = "application/vnd.apache.parquet"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": job.FileName}))
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, job.FileName, st.ModTime(), f)
}

func (s *Server) handleDeleteBundleExport(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	ws := workspaceFrom(r)
	exportID := chi.URLParam(r, "exportId")
	if !s.bundles.cancelAndDelete(ws.ID, exportID) {
		writeError(w, http.StatusNotFound, "not_found", "导出任务不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

type BundlePreviewItem struct {
	Module   string `json:"module"`
	Name     string `json:"name"`
	Action   string `json:"action"` // "create" | "conflict" | "skip"
	Reason   string `json:"reason,omitempty"`
	RowCount int64  `json:"rowCount,omitempty"`
	Size     int64  `json:"sizeBytes,omitempty"`
}

func safeZipPath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
		return false
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return false
	}
	return true
}

func openUploadedBundle(r *http.Request) (*zip.Reader, *BundleManifest, func(), error) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return nil, nil, nil, fmt.Errorf("解析上传表单失败: %w", err)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("缺少上传文件 file")
	}
	defer file.Close()
	tmpDir, err := os.MkdirTemp("", "ads-bimp-*")
	if err != nil {
		return nil, nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	zipPath := filepath.Join(tmpDir, "upload.zip")
	out, err := os.Create(zipPath)
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	n, err := io.Copy(out, io.LimitReader(file, bundleMaxUploadSize+1))
	_ = out.Close()
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	if n > bundleMaxUploadSize {
		cleanup()
		return nil, nil, nil, fmt.Errorf("迁移包超出最大上传限制（%d MB）", bundleMaxUploadSize>>20)
	}
	zf, err := os.Open(zipPath)
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	zr, err := zip.NewReader(zf, n)
	if err != nil {
		_ = zf.Close()
		cleanup()
		return nil, nil, nil, fmt.Errorf("无效的 ZIP 文件: %w", err)
	}
	fullCleanup := func() {
		_ = zf.Close()
		cleanup()
	}
	var manifestBytes []byte
	for _, entry := range zr.File {
		if !safeZipPath(entry.Name) {
			fullCleanup()
			return nil, nil, nil, fmt.Errorf("检测到不安全的压缩包路径: %s", entry.Name)
		}
		if entry.Name == "manifest.json" {
			rc, err := entry.Open()
			if err != nil {
				fullCleanup()
				return nil, nil, nil, err
			}
			manifestBytes, err = io.ReadAll(io.LimitReader(rc, 4<<20))
			_ = rc.Close()
			if err != nil {
				fullCleanup()
				return nil, nil, nil, err
			}
		}
	}
	if len(manifestBytes) == 0 {
		fullCleanup()
		return nil, nil, nil, fmt.Errorf("迁移包缺少 manifest.json")
	}
	var manifest BundleManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		fullCleanup()
		return nil, nil, nil, fmt.Errorf("manifest.json 解析失败: %w", err)
	}
	// Verify SHA256 checksums for all listed files.
	byName := map[string]*zip.File{}
	for _, entry := range zr.File {
		byName[entry.Name] = entry
	}
	for name, want := range manifest.Checksums {
		if !safeZipPath(name) {
			fullCleanup()
			return nil, nil, nil, fmt.Errorf("manifest 路径非法: %s", name)
		}
		zfEntry, ok := byName[name]
		if !ok {
			fullCleanup()
			return nil, nil, nil, fmt.Errorf("迁移包缺少文件: %s", name)
		}
		rc, err := zfEntry.Open()
		if err != nil {
			fullCleanup()
			return nil, nil, nil, err
		}
		h := sha256.New()
		written, err := io.Copy(h, io.LimitReader(rc, bundleMaxSingleFile+1))
		_ = rc.Close()
		if err != nil {
			fullCleanup()
			return nil, nil, nil, err
		}
		if written > bundleMaxSingleFile {
			fullCleanup()
			return nil, nil, nil, fmt.Errorf("文件 %s 超出单文件上限", name)
		}
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			fullCleanup()
			return nil, nil, nil, fmt.Errorf("文件校验失败（SHA256 不匹配）: %s", name)
		}
	}
	return zr, &manifest, fullCleanup, nil
}

func readZipJSON[T any](zr *zip.Reader, name string) (T, bool, error) {
	var zero T
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return zero, false, err
			}
			defer rc.Close()
			var out T
			if err := json.NewDecoder(rc).Decode(&out); err != nil {
				return zero, false, err
			}
			return out, true, nil
		}
	}
	return zero, false, nil
}

func (s *Server) handleBundlePreview(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	zr, manifest, cleanup, err := openUploadedBundle(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_bundle", err.Error())
		return
	}
	defer cleanup()

	items := s.buildBundlePreviewItems(r.Context(), ws.ID, zr, manifest)
	writeJSON(w, http.StatusOK, map[string]any{
		"manifest": manifest,
		"items":    items,
	})
}

func (s *Server) buildBundlePreviewItems(ctx context.Context, wsID string, zr *zip.Reader, manifest *BundleManifest) []BundlePreviewItem {
	items := make([]BundlePreviewItem, 0)
	existingConns, _ := s.store.ListConnections(ctx, wsID)
	connNames := map[string]bool{}
	for _, c := range existingConns {
		connNames[strings.ToLower(c.Name)] = true
	}
	if conns, ok, _ := readZipJSON[[]model.Connection](zr, "config/connections.json"); ok {
		for _, c := range conns {
			act := "create"
			reason := "导入后需补全凭据"
			if connNames[strings.ToLower(c.Name)] {
				act = "conflict"
				reason = "同名连接已存在"
			}
			items = append(items, BundlePreviewItem{Module: "connections", Name: c.Name, Action: act, Reason: reason})
		}
	}
	existingModels, _ := s.store.ListModels(ctx, wsID)
	modelNames := map[string]bool{}
	for _, m := range existingModels {
		modelNames[strings.ToLower(m.Name)] = true
	}
	if models, ok, _ := readZipJSON[[]model.SqlModel](zr, "config/models.json"); ok {
		for _, m := range models {
			act := "create"
			reason := ""
			if modelNames[strings.ToLower(m.Name)] {
				act = "conflict"
				reason = "同名模型已存在"
			}
			items = append(items, BundlePreviewItem{Module: "models", Name: m.Name, Action: act, Reason: reason})
		}
	}
	existingAssets, _ := s.store.ListAssets(ctx, wsID)
	assetNames := map[string]bool{}
	for _, a := range existingAssets {
		assetNames[strings.ToLower(a.Schema+"."+a.Name)] = true
	}
	for _, a := range manifest.Assets {
		act := "create"
		reason := "Parquet 写入"
		if a.TrimMode == "schema" {
			reason = "仅表结构（0 行）"
		} else if a.TrimMode == "sample" {
			reason = fmt.Sprintf("抽样数据（%d 行）", a.RowCount)
		}
		if assetNames[strings.ToLower(a.Schema+"."+a.Name)] {
			act = "conflict"
			reason = "同名资产已存在"
		}
		items = append(items, BundlePreviewItem{
			Module: "assets", Name: a.Schema + "." + a.Name, Action: act, Reason: reason, RowCount: a.RowCount, Size: a.Size,
		})
	}
	existingSync, _ := s.store.ListSyncJobs(ctx, wsID)
	syncNames := map[string]bool{}
	for _, j := range existingSync {
		syncNames[strings.ToLower(j.Name)] = true
	}
	if jobs, ok, _ := readZipJSON[[]model.SyncJob](zr, "config/sync_jobs.json"); ok {
		for _, j := range jobs {
			act := "create"
			reason := "导入后默认暂停"
			if syncNames[strings.ToLower(j.Name)] {
				act = "conflict"
				reason = "同名同步任务已存在"
			}
			items = append(items, BundlePreviewItem{Module: "syncJobs", Name: j.Name, Action: act, Reason: reason})
		}
	}
	existingCDC, _ := s.store.ListCDCJobs(ctx, wsID)
	cdcNames := map[string]bool{}
	for _, j := range existingCDC {
		cdcNames[strings.ToLower(j.Name)] = true
	}
	if jobs, ok, _ := readZipJSON[[]model.CDCJob](zr, "config/cdc_jobs.json"); ok {
		for _, j := range jobs {
			act := "create"
			reason := "导入后默认暂停"
			if cdcNames[strings.ToLower(j.Name)] {
				act = "conflict"
				reason = "同名 CDC 任务已存在"
			}
			items = append(items, BundlePreviewItem{Module: "cdcJobs", Name: j.Name, Action: act, Reason: reason})
		}
	}
	existingWF, _ := s.store.ListWorkflows(ctx, wsID)
	wfNames := map[string]bool{}
	for _, wf := range existingWF {
		wfNames[strings.ToLower(wf.Name)] = true
	}
	if wfs, ok, _ := readZipJSON[[]model.Workflow](zr, "config/workflows.json"); ok {
		for _, wf := range wfs {
			act := "create"
			reason := "导入后默认暂停"
			if wfNames[strings.ToLower(wf.Name)] {
				act = "conflict"
				reason = "同名流程已存在"
			}
			items = append(items, BundlePreviewItem{Module: "workflows", Name: wf.Name, Action: act, Reason: reason})
		}
	}
	existingTools, _ := s.store.ListTools(ctx, wsID)
	toolNames := map[string]bool{}
	for _, t := range existingTools {
		toolNames[strings.ToLower(t.Name)] = true
	}
	if tools, ok, _ := readZipJSON[[]model.Tool](zr, "config/tools.json"); ok {
		for _, t := range tools {
			act := "create"
			reason := ""
			if toolNames[strings.ToLower(t.Name)] {
				act = "conflict"
				reason = "同名工具已存在"
			}
			items = append(items, BundlePreviewItem{Module: "tools", Name: t.Name, Action: act, Reason: reason})
		}
	}
	existingEP, _ := s.store.ListEndpoints(ctx, wsID)
	epSlugs := map[string]bool{}
	for _, e := range existingEP {
		epSlugs[strings.ToLower(e.Slug)] = true
	}
	if eps, ok, _ := readZipJSON[[]model.Endpoint](zr, "config/endpoints.json"); ok {
		for _, e := range eps {
			act := "create"
			reason := "不含 Token 明文"
			if epSlugs[strings.ToLower(e.Slug)] {
				act = "conflict"
				reason = "同名端点已存在"
			}
			items = append(items, BundlePreviewItem{Module: "endpoints", Name: e.Name, Action: act, Reason: reason})
		}
	}
	existingQ, _ := s.store.ListSavedQueries(ctx, wsID)
	qNames := map[string]bool{}
	for _, q := range existingQ {
		qNames[strings.ToLower(q.Name)] = true
	}
	if qs, ok, _ := readZipJSON[[]model.SavedQuery](zr, "config/saved_queries.json"); ok {
		for _, q := range qs {
			act := "create"
			reason := ""
			if qNames[strings.ToLower(q.Name)] {
				act = "conflict"
				reason = "同名查询已存在"
			}
			items = append(items, BundlePreviewItem{Module: "savedQueries", Name: q.Name, Action: act, Reason: reason})
		}
	}
	return items
}

func (s *Server) handleBundleImport(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	ws := workspaceFrom(r)
	zr, manifest, cleanup, err := openUploadedBundle(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_bundle", err.Error())
		return
	}
	defer cleanup()

	conflictMode := strings.ToLower(strings.TrimSpace(r.FormValue("conflictMode")))
	if conflictMode != "overwrite" && conflictMode != "rename" {
		conflictMode = "skip"
	}
	importData := r.FormValue("importData") != "false"
	selectedModules := map[string]bool{}
	if raw := strings.TrimSpace(r.FormValue("modules")); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if m := strings.TrimSpace(p); m != "" {
				selectedModules[m] = true
			}
		}
	}
	allowMod := func(mod string) bool {
		return len(selectedModules) == 0 || selectedModules[mod]
	}

	ctx := r.Context()
	connIDMap := map[string]string{}
	toolIDMap := map[string]string{}
	results := map[string]int{}
	skipped := map[string]int{}
	warnings := []string{}
	suffix := "_imp_" + strconv.FormatInt(time.Now().Unix()%10000, 10)

	// 1. Connections (always stripped of credentials)
	if allowMod("connections") {
		if conns, ok, _ := readZipJSON[[]model.Connection](zr, "config/connections.json"); ok {
			existing, _ := s.store.ListConnections(ctx, ws.ID)
			byName := map[string]model.Connection{}
			for _, ex := range existing {
				byName[strings.ToLower(ex.Name)] = ex
			}
			for _, c := range conns {
				origID := c.ID
				c.WorkspaceID = ws.ID
				c.SecretRef = ""
				c.Status = "standby"
				c.LastCheckedAt = "导入待补全凭据"
				ex, has := byName[strings.ToLower(c.Name)]
				if has && conflictMode == "skip" {
					connIDMap[origID] = ex.ID
					skipped["connections"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					c.ID = ex.ID
					if err := model.NormalizeConnection(&c); err != nil {
						warnings = append(warnings, fmt.Sprintf("连接 %s 跳过: %v", c.Name, err))
						skipped["connections"]++
						continue
					}
					if saved, err := s.store.UpdateConnection(ctx, c); err == nil {
						connIDMap[origID] = saved.ID
						results["connections"]++
					} else {
						warnings = append(warnings, fmt.Sprintf("更新连接 %s 失败: %v", c.Name, err))
						skipped["connections"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					c.Name = c.Name + suffix
				}
				c.ID = store.NewID("conn")
				if err := model.NormalizeConnection(&c); err != nil {
					warnings = append(warnings, fmt.Sprintf("连接 %s 跳过: %v", c.Name, err))
					skipped["connections"]++
					continue
				}
				if saved, err := s.store.CreateConnection(ctx, c); err == nil {
					connIDMap[origID] = saved.ID
					byName[strings.ToLower(saved.Name)] = saved
					results["connections"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建连接 %s 失败: %v", c.Name, err))
					skipped["connections"]++
				}
			}
		}
	}

	// 2. Assets (Parquet data into DuckLake or local storage)
	if importData && allowMod("assets") && len(manifest.Assets) > 0 {
		existing, _ := s.store.ListAssets(ctx, ws.ID)
		byKey := map[string]model.Asset{}
		for _, a := range existing {
			byKey[strings.ToLower(a.Schema+"."+a.Name)] = a
		}
		byZip := map[string]*zip.File{}
		for _, zf := range zr.File {
			byZip[zf.Name] = zf
		}
		for _, entry := range manifest.Assets {
			zf, ok := byZip[entry.File]
			if !ok {
				skipped["assets"]++
				continue
			}
			targetName := entry.Name
			schema := entry.Schema
			if schema == "" {
				schema = "main"
			}
			ex, has := byKey[strings.ToLower(schema+"."+targetName)]
			if has && conflictMode == "skip" {
				skipped["assets"]++
				continue
			}
			if has && conflictMode == "rename" {
				targetName = targetName + suffix
				has = false
			}
			if err := s.importBundleAsset(ctx, ws, entry, zf, schema, targetName, ex, has); err != nil {
				warnings = append(warnings, fmt.Sprintf("导入资产 %s.%s 失败: %v", schema, targetName, err))
				skipped["assets"]++
				continue
			}
			results["assets"]++
		}
	}

	// 3. Models
	if allowMod("models") {
		if models, ok, _ := readZipJSON[[]model.SqlModel](zr, "config/models.json"); ok {
			existing, _ := s.store.ListModels(ctx, ws.ID)
			byName := map[string]model.SqlModel{}
			for _, m := range existing {
				byName[strings.ToLower(m.Name)] = m
			}
			for _, m := range models {
				m.WorkspaceID = ws.ID
				m.Cron = ""
				ex, has := byName[strings.ToLower(m.Name)]
				if has && conflictMode == "skip" {
					skipped["models"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					m.ID = ex.ID
					if _, err := s.store.UpdateModel(ctx, m); err == nil {
						results["models"]++
					} else {
						warnings = append(warnings, fmt.Sprintf("更新模型 %s 失败: %v", m.Name, err))
						skipped["models"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					m.Name = m.Name + suffix
				}
				m.ID = store.NewID("mdl")
				if saved, err := s.store.CreateModel(ctx, m); err == nil {
					byName[strings.ToLower(saved.Name)] = saved
					results["models"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建模型 %s 失败: %v", m.Name, err))
					skipped["models"]++
				}
			}
		}
	}

	// 4. Sync Jobs (always paused on import)
	if allowMod("syncJobs") {
		if jobs, ok, _ := readZipJSON[[]model.SyncJob](zr, "config/sync_jobs.json"); ok {
			existing, _ := s.store.ListSyncJobs(ctx, ws.ID)
			byName := map[string]model.SyncJob{}
			for _, j := range existing {
				byName[strings.ToLower(j.Name)] = j
			}
			for _, j := range jobs {
				j.WorkspaceID = ws.ID
				if mapped, ok := connIDMap[j.ConnectionID]; ok {
					j.ConnectionID = mapped
				}
				j.Status = "paused"
				j.ConfirmedWatermark = ""
				j.LastRunAt = ""
				j.LastError = ""
				ex, has := byName[strings.ToLower(j.Name)]
				if has && conflictMode == "skip" {
					skipped["syncJobs"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					j.ID = ex.ID
					if _, err := s.store.UpdateSyncJob(ctx, j); err == nil {
						results["syncJobs"]++
					} else {
						skipped["syncJobs"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					j.Name = j.Name + suffix
					j.TargetTable = j.TargetTable + suffix
				}
				j.ID = store.NewID("sync")
				if saved, err := s.store.CreateSyncJob(ctx, j); err == nil {
					byName[strings.ToLower(saved.Name)] = saved
					results["syncJobs"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建同步任务 %s 失败: %v", j.Name, err))
					skipped["syncJobs"]++
				}
			}
		}
	}

	// 5. CDC Jobs (always paused on import)
	if allowMod("cdcJobs") {
		if jobs, ok, _ := readZipJSON[[]model.CDCJob](zr, "config/cdc_jobs.json"); ok {
			existing, _ := s.store.ListCDCJobs(ctx, ws.ID)
			byName := map[string]model.CDCJob{}
			for _, j := range existing {
				byName[strings.ToLower(j.Name)] = j
			}
			for _, j := range jobs {
				j.WorkspaceID = ws.ID
				if mapped, ok := connIDMap[j.ConnectionID]; ok {
					j.ConnectionID = mapped
				}
				j.Status = "paused"
				j.SlotName = ""
				j.PublicationName = ""
				j.PublishedPosition = ""
				ex, has := byName[strings.ToLower(j.Name)]
				if has && conflictMode == "skip" {
					skipped["cdcJobs"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					j.ID = ex.ID
					if _, err := s.store.UpdateCDCJobConfig(ctx, j); err == nil {
						results["cdcJobs"]++
					} else {
						skipped["cdcJobs"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					j.Name = j.Name + suffix
					j.TargetTable = j.TargetTable + suffix
				}
				j.ID = store.NewID("cdc")
				if saved, err := s.store.CreateCDCJob(ctx, j); err == nil {
					byName[strings.ToLower(saved.Name)] = saved
					results["cdcJobs"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建 CDC 任务 %s 失败: %v", j.Name, err))
					skipped["cdcJobs"]++
				}
			}
		}
	}

	// 6. Workflows (always disabled on import)
	if allowMod("workflows") {
		if wfs, ok, _ := readZipJSON[[]model.Workflow](zr, "config/workflows.json"); ok {
			existing, _ := s.store.ListWorkflows(ctx, ws.ID)
			byName := map[string]model.Workflow{}
			for _, wf := range existing {
				byName[strings.ToLower(wf.Name)] = wf
			}
			for _, wf := range wfs {
				wf.WorkspaceID = ws.ID
				wf.Enabled = false
				ex, has := byName[strings.ToLower(wf.Name)]
				if has && conflictMode == "skip" {
					skipped["workflows"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					wf.ID = ex.ID
					if _, err := s.store.UpdateWorkflow(ctx, wf); err == nil {
						results["workflows"]++
					} else {
						skipped["workflows"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					wf.Name = wf.Name + suffix
				}
				wf.ID = store.NewID("wf")
				if saved, err := s.store.CreateWorkflow(ctx, wf); err == nil {
					byName[strings.ToLower(saved.Name)] = saved
					results["workflows"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建流程 %s 失败: %v", wf.Name, err))
					skipped["workflows"]++
				}
			}
		}
	}

	// 7. Tools
	if allowMod("tools") {
		if tools, ok, _ := readZipJSON[[]model.Tool](zr, "config/tools.json"); ok {
			existing, _ := s.store.ListTools(ctx, ws.ID)
			byName := map[string]model.Tool{}
			for _, t := range existing {
				byName[strings.ToLower(t.Name)] = t
			}
			for _, t := range tools {
				origID := t.ID
				t.WorkspaceID = ws.ID
				if mapped, ok := connIDMap[t.ConnectionID]; ok {
					t.ConnectionID = mapped
				}
				ex, has := byName[strings.ToLower(t.Name)]
				if has && conflictMode == "skip" {
					toolIDMap[origID] = ex.ID
					skipped["tools"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					t.ID = ex.ID
					if saved, err := s.store.UpdateTool(ctx, t); err == nil {
						toolIDMap[origID] = saved.ID
						results["tools"]++
					} else {
						skipped["tools"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					t.Name = t.Name + suffix
				}
				t.ID = store.NewID("tool")
				if saved, err := s.store.CreateTool(ctx, t); err == nil {
					toolIDMap[origID] = saved.ID
					byName[strings.ToLower(saved.Name)] = saved
					results["tools"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建工具 %s 失败: %v", t.Name, err))
					skipped["tools"]++
				}
			}
		}
	}

	// 8. Endpoints (no tokens imported)
	if allowMod("endpoints") {
		if eps, ok, _ := readZipJSON[[]model.Endpoint](zr, "config/endpoints.json"); ok {
			existing, _ := s.store.ListEndpoints(ctx, ws.ID)
			bySlug := map[string]model.Endpoint{}
			for _, e := range existing {
				bySlug[strings.ToLower(e.Slug)] = e
			}
			for _, e := range eps {
				e.WorkspaceID = ws.ID
				remapped := make([]string, 0, len(e.ToolIDs))
				for _, tid := range e.ToolIDs {
					if m, ok := toolIDMap[tid]; ok {
						remapped = append(remapped, m)
					} else {
						remapped = append(remapped, tid)
					}
				}
				e.ToolIDs = remapped
				ex, has := bySlug[strings.ToLower(e.Slug)]
				if has && conflictMode == "skip" {
					skipped["endpoints"]++
					continue
				}
				if has && conflictMode == "overwrite" {
					e.ID = ex.ID
					if _, err := s.store.UpdateEndpoint(ctx, e); err == nil {
						results["endpoints"]++
					} else {
						skipped["endpoints"]++
					}
					continue
				}
				if has && conflictMode == "rename" {
					e.Name = e.Name + suffix
					e.Slug = e.Slug + strings.ReplaceAll(suffix, "_", "-")
				}
				e.ID = store.NewID("ep")
				if saved, err := s.store.CreateEndpoint(ctx, e); err == nil {
					bySlug[strings.ToLower(saved.Slug)] = saved
					results["endpoints"]++
				} else {
					warnings = append(warnings, fmt.Sprintf("创建端点 %s 失败: %v", e.Name, err))
					skipped["endpoints"]++
				}
			}
		}
	}

	// 9. Saved Queries
	if allowMod("savedQueries") {
		if qs, ok, _ := readZipJSON[[]model.SavedQuery](zr, "config/saved_queries.json"); ok {
			existing, _ := s.store.ListSavedQueries(ctx, ws.ID)
			byName := map[string]model.SavedQuery{}
			for _, q := range existing {
				byName[strings.ToLower(q.Name)] = q
			}
			for _, q := range qs {
				q.WorkspaceID = ws.ID
				if mapped, ok := connIDMap[q.ConnectionID]; ok {
					q.ConnectionID = mapped
				}
				if _, has := byName[strings.ToLower(q.Name)]; has && conflictMode == "skip" {
					skipped["savedQueries"]++
					continue
				} else if has && conflictMode == "rename" {
					q.Name = q.Name + suffix
				}
				if _, err := s.store.UpsertSavedQuery(ctx, q); err == nil {
					results["savedQueries"]++
				} else {
					skipped["savedQueries"]++
				}
			}
		}
	}

	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "bundle_import", manifest.SourceSlug, 0,
		fmt.Sprintf("导入迁移包（mode=%s）：created/updated=%v skipped=%v", conflictMode, results, skipped))
	writeJSON(w, http.StatusOK, map[string]any{
		"conflictMode": conflictMode,
		"imported":     results,
		"skipped":      skipped,
		"warnings":     warnings,
	})
}

func (s *Server) importBundleAsset(ctx context.Context, ws model.Workspace, entry BundleAssetEntry, zf *zip.File, schema, tableName string, existing model.Asset, exists bool) error {
	assetID := store.NewID("asset")
	versionNum := 1
	if exists {
		assetID = existing.ID
		versionNum = existing.CurrentVersion + 1
	}
	versionDir := filepath.Join(s.cfg.DataDir, "workspaces", ws.ID, "assets", assetID, fmt.Sprintf("v%d", versionNum))
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		return err
	}
	stagePath := filepath.Join(versionDir, "data.parquet")
	rc, err := zf.Open()
	if err != nil {
		_ = os.RemoveAll(versionDir)
		return err
	}
	out, err := os.Create(stagePath)
	if err != nil {
		_ = rc.Close()
		_ = os.RemoveAll(versionDir)
		return err
	}
	h := sha256.New()
	sizeBytes, err := io.Copy(io.MultiWriter(out, h), rc)
	_ = rc.Close()
	_ = out.Close()
	if err != nil {
		_ = os.RemoveAll(versionDir)
		return err
	}
	candidateHash := hex.EncodeToString(h.Sum(nil))
	versionID := store.NewID("ver")
	now := model.NowISO()
	folder := entry.Folder
	if folder == "" {
		folder = "未分组"
	}

	if ws.DuckLakeEnabled && s.duckLake != nil && s.duckLakeAvailable() {
		defer os.RemoveAll(versionDir)
		runKey := store.NewID("bimp")
		expectedParent := ""
		mode := "new"
		if exists {
			expectedParent = existing.CurrentVersionID
			mode = "replace"
		}
		entryKey := fmt.Sprintf("import:%s:%s", assetID, runKey)
		payloadSum := sha256.Sum256([]byte(strings.Join([]string{entryKey, "import", schema, tableName, assetID, versionID, candidateHash, mode}, "|")))
		pubEntry := model.DuckLakePublicationEntry{
			EntryKey: entryKey, Kind: "import", Schema: schema, Table: tableName,
			AssetID: assetID, AssetVersionID: versionID, AssetVersionNumber: versionNum,
			AssetName: tableName, Origin: entry.Origin, Folder: folder,
			IsNewAsset: !exists, ExpectedParentVersion: expectedParent,
			CandidateFiles: []string{stagePath}, CandidateHash: candidateHash,
			PayloadHash: hex.EncodeToString(payloadSum[:]), RowCount: entry.RowCount, SizeBytes: sizeBytes,
			RunKey: runKey, RawRowCount: entry.RowCount, PublishedAt: now, Columns: entry.Columns,
		}
		pub := model.DuckLakePublication{
			ID: store.NewID("pub"), WorkspaceID: ws.ID, CatalogID: s.duckLake.CatalogID(ws),
			Kind: "import", OwnerID: assetID, RunKey: runKey, TargetAssetID: assetID,
			Schema: schema, Table: tableName, CandidateHash: candidateHash,
			ExpectedParentVersionID: expectedParent, RawRowCount: entry.RowCount,
			Mode: mode, Folder: folder,
			Entries: []model.DuckLakePublicationEntry{pubEntry}, Status: "pending",
		}
		if _, err := s.store.CreatePublication(ctx, pub); err != nil {
			return err
		}
		_, err := s.duckLake.PublishImportPublication(ctx, ws, pub)
		return err
	}

	asset := model.Asset{
		ID: assetID, WorkspaceID: ws.ID, Name: tableName, Schema: schema,
		Origin: entry.Origin, Folder: folder, RowCount: entry.RowCount,
		CompressedSizeMb: float64(sizeBytes) / (1024 * 1024),
		RawSizeMb:        float64(sizeBytes) / (1024 * 1024),
		Columns: entry.Columns, CurrentVersion: versionNum,
		CurrentVersionID: versionID, UpdatedAt: now,
	}
	if asset.Origin == "" {
		asset.Origin = "file"
	}
	ver := model.AssetVersion{
		ID: versionID, AssetID: assetID, WorkspaceID: ws.ID, Version: versionNum,
		RowCount: entry.RowCount, SizeBytes: sizeBytes, StoragePath: stagePath,
		Columns: entry.Columns, CreatedAt: now, IsCurrent: true,
	}
	if _, err := s.store.CreateAssetWithVersion(ctx, asset, ver); err != nil {
		_ = os.RemoveAll(versionDir)
		return err
	}
	return nil
}

func safeFilePart(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_.")
	if out == "" {
		return "item"
	}
	return out
}

func ensureNotNil(err error) bool {
	return err != nil && !errors.Is(err, store.ErrNotFound)
}
