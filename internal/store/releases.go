package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/redSun64/LakeRelay/internal/model"
)

type TenantCheck struct {
	PrebuiltBindings   map[string]string
	Endpoints          []model.Endpoint
	Tools, Connections map[string]int
}
type ReleaseInput struct {
	TenantCheck *TenantCheck
	WorkspaceID string
	Summary     string
	Author      string
}

// CreateRelease snapshots every endpoint referenced tool into immutable
// tool_versions, pins the current asset version of every workspace asset and
// atomically switches the current release pointer.
func (s *Store) CreateRelease(ctx context.Context, in ReleaseInput) (model.Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Release{}, err
	}
	defer tx.Rollback()

	var maxNum int
	rows, err := tx.QueryContext(ctx, `SELECT version FROM releases WHERE workspace_id = ?`, in.WorkspaceID)
	if err != nil {
		return model.Release{}, err
	}
	for rows.Next() {
		var v string
		_ = rows.Scan(&v)
		var major, minor int
		if _, err := fmt.Sscanf(v, "v%d.%d.0", &major, &minor); err == nil && minor > maxNum {
			maxNum = minor
		}
	}
	rows.Close()
	version := fmt.Sprintf("v1.%d.0", maxNum+1)

	endpoints, err := s.listEndpointsTx(ctx, tx, in.WorkspaceID)
	if err != nil {
		return model.Release{}, err
	}
	if check := in.TenantCheck; check != nil {
		changed := fmt.Errorf("端点、工具或数据源已更新，请重新发布")
		if len(endpoints) != len(check.Endpoints) {
			return model.Release{}, changed
		}
		for i, ep := range endpoints {
			before := check.Endpoints[i]
			if ep.ID != before.ID || ep.AuthMode != before.AuthMode || ep.TenantMapping != before.TenantMapping || !slices.Equal(ep.ToolIDs, before.ToolIDs) || !slices.Equal(ep.PrebuiltToolKeys, before.PrebuiltToolKeys) {
				return model.Release{}, changed
			}
		}
		for id, revision := range check.Connections {
			var current int
			if err := tx.QueryRowContext(ctx, "SELECT revision FROM connections WHERE workspace_id=? AND id=?", in.WorkspaceID, id).Scan(&current); err != nil || revision != current {
				return model.Release{}, changed
			}
		}
	}
	assets, err := s.listAssetsTx(ctx, tx, in.WorkspaceID)
	if err != nil {
		return model.Release{}, err
	}
	pins := make([]model.AssetPin, 0, len(assets))
	for _, a := range assets {
		ver, err := s.getVersionByIDTx(ctx, tx, a.CurrentVersionID)
		if err != nil {
			return model.Release{}, fmt.Errorf("asset %s: %w", a.Name, err)
		}
		pins = append(pins, model.AssetPin{AssetID: a.ID, Name: a.Name, Schema: a.Schema, Version: ver.Version, VersionID: ver.ID, Path: ver.StoragePath, Files: ver.Files, Columns: ver.Columns, DuckLake: ver.DuckLake})
	}

	snapshot := model.ReleaseSnapshot{Version: version, Endpoints: []model.ReleaseEndpoint{}, ToolVersions: map[string]string{}, CreatedAt: model.NowISO()}
	toolVersions := map[string]string{}
	toolCount := 0
	now := model.NowISO()
	charts, err := readCharts(ctx, tx, in.WorkspaceID)
	if err != nil {
		return model.Release{}, err
	}
	for _, ep := range endpoints {
		re := model.ReleaseEndpoint{TenantMapping: ep.TenantMapping, ChartExport: ep.ChartExport, ID: ep.ID, Slug: ep.Slug, Name: ep.Name, AuthMode: ep.AuthMode, ToolIDs: append([]string{}, ep.ToolIDs...), PrebuiltToolKeys: append([]string{}, ep.PrebuiltToolKeys...)}
		if len(ep.PrebuiltToolKeys) > 0 {
			if in.TenantCheck == nil {
				return model.Release{}, fmt.Errorf("请先检查预置工具")
			}
			re.PrebuiltBindings = map[string]string{}
			for _, key := range ep.PrebuiltToolKeys {
				id, _, _ := strings.Cut(key, "::")
				re.PrebuiltBindings[id] = in.TenantCheck.PrebuiltBindings[id]
			}
		}
		re.Apps, err = ChartBindings(charts, ep)
		if err != nil {
			return model.Release{}, err
		}
		snapshot.Endpoints = append(snapshot.Endpoints, re)
		for _, toolID := range ep.ToolIDs {
			if _, ok := toolVersions[toolID]; ok {
				continue
			}
			var t model.Tool
			var grants, params, outCfg, uiCfg string
			var hasApp, guard int
			err := tx.QueryRowContext(ctx, `SELECT `+toolCols+` FROM tools WHERE workspace_id = ? AND id = ?`, in.WorkspaceID, toolID).Scan(
				&t.ID, &t.WorkspaceID, &t.Name, &t.Description, &t.SourceMode, &t.ConnectionID, &t.Dialect, &t.Kind, &t.Content, &grants, &params, &hasApp, &t.AppURI, &outCfg, &uiCfg, &guard, &t.Status, &t.Revision, &t.CallsToday, &t.AvgLatencyMs, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt)
			if errors.Is(err, sql.ErrNoRows) {
				return model.Release{}, fmt.Errorf("endpoint %s references missing tool %s", ep.Slug, toolID)
			}
			if err != nil {
				return model.Release{}, err
			}
			if in.TenantCheck != nil && in.TenantCheck.Tools[t.ID] != t.Revision {
				return model.Release{}, fmt.Errorf("工具已更新，请重新发布")
			}
			_ = json.Unmarshal([]byte(params), &t.Params)
			var maxVer int
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM tool_versions WHERE tool_id = ?`, toolID).Scan(&maxVer); err != nil {
				return model.Release{}, err
			}
			tv := model.ToolVersion{
				ID: NewID("tv"), ToolID: toolID, WorkspaceID: in.WorkspaceID, Version: maxVer + 1, Name: t.Name, Description: t.Description,
				SourceMode: t.SourceMode, ConnectionID: t.ConnectionID, Dialect: t.Dialect, Kind: t.Kind, Content: t.Content, Params: t.Params,
				OutputConfig: json.RawMessage(outCfg), Assets: pins, CreatedAt: now, CreatedBy: t.CreatedBy,
			}
			if tv.CreatedBy == "" {
				tv.CreatedBy = "human"
			}
			tvParams, _ := json.Marshal(tv.Params)
			tvAssets, _ := json.Marshal(tv.Assets)
			if _, err := tx.ExecContext(ctx, `INSERT INTO tool_versions (id, tool_id, workspace_id, version, name, description, source_mode, connection_id, dialect, kind, content, database_grants, params_json, output_config_json, assets_json, created_at, created_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				tv.ID, tv.ToolID, tv.WorkspaceID, tv.Version, tv.Name, tv.Description, tv.SourceMode, tv.ConnectionID, tv.Dialect, tv.Kind, tv.Content, grants, string(tvParams), outCfg, string(tvAssets), tv.CreatedAt, tv.CreatedBy); err != nil {
				return model.Release{}, err
			}
			toolVersions[toolID] = tv.ID
			snapshot.ToolVersions[toolID] = tv.ID
			if _, err := tx.ExecContext(ctx, `UPDATE tools SET status='published', updated_at=? WHERE id=?`, now, toolID); err != nil {
				return model.Release{}, err
			}
			toolCount++
		}
	}
	snapJSON, _ := json.Marshal(snapshot)
	relID := NewID("rel")
	_, err = tx.ExecContext(ctx, `UPDATE releases SET is_current = 0 WHERE workspace_id = ?`, in.WorkspaceID)
	if err != nil {
		return model.Release{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO releases (id, workspace_id, version, summary, author, snapshot_json, created_at, is_current) VALUES (?, ?, ?, ?, ?, ?, ?, 1)`,
		relID, in.WorkspaceID, version, in.Summary, in.Author, string(snapJSON), now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return model.Release{}, ErrConflict
		}
		return model.Release{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Release{}, err
	}
	return model.Release{ID: relID, WorkspaceID: in.WorkspaceID, Version: version, Summary: in.Summary, Author: in.Author, CreatedAt: now, ToolCount: toolCount, EndpointCount: len(endpoints), IsCurrent: true, Snapshot: snapJSON}, nil
}

func (s *Store) listEndpointsTx(ctx context.Context, tx *sql.Tx, wsID string) ([]model.Endpoint, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+endpointCols+` FROM endpoints e WHERE e.workspace_id = ? ORDER BY e.created_at ASC`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Endpoint{}
	for rows.Next() {
		e, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) listAssetsTx(ctx context.Context, tx *sql.Tx, wsID string) ([]model.Asset, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+assetCols+` FROM assets a LEFT JOIN asset_versions v ON v.id = a.current_version_id WHERE a.workspace_id = ? ORDER BY a.created_at ASC`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Asset{}
	for rows.Next() {
		var a model.Asset
		var cols, samples string
		var size int64
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.ModelID, &a.SourceJobID, &a.Name, &a.Schema, &a.ConnectionID, &a.StorageEngine, &a.Dialect, &a.Origin, &a.Description, &a.Folder, &a.CurrentVersionID,
			&a.CurrentVersion, &a.RowCount, &size, &cols, &samples, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) getVersionByIDTx(ctx context.Context, tx *sql.Tx, id string) (model.AssetVersion, error) {
	var v model.AssetVersion
	var cols, samples, files, manifest, inputVersions, definition, lakeRef string
	err := tx.QueryRowContext(ctx, `SELECT id, asset_id, workspace_id, version, storage_path, row_count, size_bytes, columns_json, sample_rows_json, created_at, published_at, files_json, manifest_json, model_id, input_versions_json, storage_kind, definition_json, lake_ref_json FROM asset_versions WHERE id = ?`, id).Scan(
		&v.ID, &v.AssetID, &v.WorkspaceID, &v.Version, &v.StoragePath, &v.RowCount, &v.SizeBytes, &cols, &samples, &v.CreatedAt, &v.PublishedAt, &files, &manifest, &v.ModelID, &inputVersions, &v.StorageKind, &definition, &lakeRef)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	_ = json.Unmarshal([]byte(cols), &v.Columns)
	_ = json.Unmarshal([]byte(samples), &v.SampleRows)
	_ = json.Unmarshal([]byte(files), &v.Files)
	_ = json.Unmarshal([]byte(inputVersions), &v.InputVersions)
	if manifest != "" {
		v.Manifest = json.RawMessage(manifest)
	}
	if definition != "" {
		v.Definition = json.RawMessage(definition)
	}
	v.DuckLake = decodeLakeRef(lakeRef, v.WorkspaceID)
	if lakeRef != "" {
		if err := json.Unmarshal([]byte(lakeRef), &v.DuckLake); err != nil {
			return v, fmt.Errorf("decode DuckLake reference: %w", err)
		}
	}
	return v, nil
}

func (s *Store) ListReleases(ctx context.Context, wsID string) ([]model.Release, error) {
	counts := `(SELECT COUNT(*) FROM json_each(json_extract(r.snapshot_json, '$.toolVersions'))), json_array_length(r.snapshot_json, '$.endpoints')`
	if s.postgres {
		counts = `(SELECT COUNT(*) FROM jsonb_object_keys(NULLIF(r.snapshot_json::jsonb->'toolVersions','null'::jsonb))), COALESCE(jsonb_array_length(NULLIF(r.snapshot_json::jsonb->'endpoints','null'::jsonb)),0)`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.workspace_id, r.version, r.summary, r.author, r.created_at, r.is_current,
		`+counts+`
		FROM releases r WHERE r.workspace_id = ? ORDER BY r.created_at DESC`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Release{}
	for rows.Next() {
		var r model.Release
		var isCur int
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.Version, &r.Summary, &r.Author, &r.CreatedAt, &isCur, &r.ToolCount, &r.EndpointCount); err != nil {
			return nil, err
		}
		r.IsCurrent = isCur != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetCurrentRelease(ctx context.Context, wsID string) (model.Release, model.ReleaseSnapshot, error) {
	var r model.Release
	var isCur int
	var snap string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, version, summary, author, created_at, is_current, snapshot_json FROM releases WHERE workspace_id = ? AND is_current = 1 LIMIT 1`, wsID).Scan(
		&r.ID, &r.WorkspaceID, &r.Version, &r.Summary, &r.Author, &r.CreatedAt, &isCur, &snap)
	var rs model.ReleaseSnapshot
	if errors.Is(err, sql.ErrNoRows) {
		return r, rs, ErrNotFound
	}
	if err != nil {
		return r, rs, err
	}
	r.IsCurrent = isCur != 0
	r.Snapshot = json.RawMessage(snap)
	_ = json.Unmarshal([]byte(snap), &rs)
	return r, rs, nil
}

func (s *Store) GetReleaseSnapshot(ctx context.Context, wsID, releaseID string) (model.Release, model.ReleaseSnapshot, error) {
	var r model.Release
	var snap string
	var isCur int
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, version, summary, author, created_at, is_current, snapshot_json FROM releases WHERE workspace_id = ? AND id = ?`, wsID, releaseID).Scan(
		&r.ID, &r.WorkspaceID, &r.Version, &r.Summary, &r.Author, &r.CreatedAt, &isCur, &snap)
	var rs model.ReleaseSnapshot
	if errors.Is(err, sql.ErrNoRows) {
		return r, rs, ErrNotFound
	}
	if err != nil {
		return r, rs, err
	}
	r.IsCurrent = isCur != 0
	_ = json.Unmarshal([]byte(snap), &rs)
	return r, rs, nil
}

// RestoreRelease inserts an imported release snapshot and makes it current.
// When the source version already exists in the workspace a fresh v1.N.0
// version number is assigned.
func (s *Store) RestoreRelease(ctx context.Context, wsID string, rel model.Release, snap model.ReleaseSnapshot) (model.Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Release{}, err
	}
	defer tx.Rollback()
	version := strings.TrimSpace(rel.Version)
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM releases WHERE workspace_id = ? AND version = ?`, wsID, version).Scan(&n); err != nil {
		return model.Release{}, err
	}
	if version == "" || n > 0 {
		maxNum := 0
		rows, err := tx.QueryContext(ctx, `SELECT version FROM releases WHERE workspace_id = ?`, wsID)
		if err != nil {
			return model.Release{}, err
		}
		for rows.Next() {
			var v string
			_ = rows.Scan(&v)
			var major, minor int
			if _, err := fmt.Sscanf(v, "v%d.%d.0", &major, &minor); err == nil && minor > maxNum {
				maxNum = minor
			}
		}
		rows.Close()
		version = fmt.Sprintf("v1.%d.0", maxNum+1)
	}
	snap.Version = version
	if snap.CreatedAt == "" {
		snap.CreatedAt = model.NowISO()
	}
	snapJSON, _ := json.Marshal(snap)
	now := model.NowISO()
	relID := NewID("rel")
	if _, err := tx.ExecContext(ctx, `UPDATE releases SET is_current = 0 WHERE workspace_id = ?`, wsID); err != nil {
		return model.Release{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO releases (id, workspace_id, version, summary, author, snapshot_json, created_at, is_current) VALUES (?, ?, ?, ?, ?, ?, ?, 1)`,
		relID, wsID, version, rel.Summary, rel.Author, string(snapJSON), now); err != nil {
		return model.Release{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Release{}, err
	}
	return model.Release{ID: relID, WorkspaceID: wsID, Version: version, Summary: rel.Summary, Author: rel.Author, CreatedAt: now, IsCurrent: true, Snapshot: snapJSON}, nil
}

func (s *Store) RollbackRelease(ctx context.Context, wsID, releaseID string) (model.Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Release{}, err
	}
	defer tx.Rollback()
	var version string
	err = tx.QueryRowContext(ctx, `SELECT version FROM releases WHERE workspace_id = ? AND id = ?`, wsID, releaseID).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Release{}, ErrNotFound
	}
	if err != nil {
		return model.Release{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE releases SET is_current = CASE WHEN id = ? THEN 1 ELSE 0 END WHERE workspace_id = ?`, releaseID, wsID); err != nil {
		return model.Release{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Release{}, err
	}
	return model.Release{ID: releaseID, WorkspaceID: wsID, Version: version, IsCurrent: true}, nil
}
