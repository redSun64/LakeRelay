package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redSun64/LakeRelay/internal/engine"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

func (s *Server) handleAssetExport(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "parquet" {
		writeError(w, 400, "invalid_format", "请选择 CSV 或 Parquet")
		return
	}
	a, err := s.store.GetAsset(r.Context(), ws.ID, chi.URLParam(r, "assetId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, 404, "not_found", "未找到数据表")
		return
	}
	if err != nil {
		writeError(w, 500, "read_error", "无法读取数据表")
		return
	}
	if a.Origin == "direct" || a.CurrentVersionID == "" {
		writeError(w, 422, "no_snapshot", "仅支持已入仓的数据表")
		return
	}
	v, err := s.store.GetAssetVersion(r.Context(), a.CurrentVersionID)
	if err != nil || v.AssetID != a.ID || v.WorkspaceID != ws.ID {
		writeError(w, 404, "not_found", "未找到表版本")
		return
	}

	exportID := store.NewID("exp")
	fileName := fmt.Sprintf("%s_v%d.%s", safeFilePart(a.Name), v.Version, format)
	outPath := filepath.Join(s.bundles.baseDir, exportID+"."+format)
	pin := engine.CurrentPins([]model.Asset{a}, map[string]model.AssetVersion{a.ID: v})[0]
	actor := principalFrom(r).Actor

	ctx, cancel := context.WithCancel(context.Background())
	job := &BundleExportJob{
		ID:             exportID,
		WorkspaceID:    ws.ID,
		Format:         format,
		Status:         "queued",
		Stage:          "queued",
		CurrentItem:    a.Name,
		ItemsTotal:     1,
		EstimatedBytes: v.SizeBytes,
		FileName:       fileName,
		CreatedAt:      model.NowISO(),
		filePath:       outPath,
		cancel:         cancel,
	}
	s.bundles.mu.Lock()
	s.bundles.jobs[exportID] = job
	s.bundles.mu.Unlock()
	s.hub.Publish(ws.ID, "bundle_export", *job)

	go s.runAssetExportJob(ctx, ws.ID, exportID, a.ID, fileName, actor, pin, format, outPath)
	writeJSON(w, http.StatusAccepted, *job)
}

func (s *Server) runAssetExportJob(
	ctx context.Context,
	wsID, exportID, assetID, fileName, actor string,
	pin model.AssetPin,
	format, outPath string,
) {
	defer func() {
		s.bundles.mu.Lock()
		if j, ok := s.bundles.jobs[exportID]; ok {
			j.cancel = nil
		}
		s.bundles.mu.Unlock()
	}()

	select {
	case s.bundles.sem <- struct{}{}:
		defer func() { <-s.bundles.sem }()
	case <-ctx.Done():
		s.updateExportJob(wsID, exportID, func(j *BundleExportJob) {
			j.Status = "canceled"
			j.Stage = "canceled"
			j.FinishedAt = model.NowISO()
		})
		return
	}

	s.updateExportJob(wsID, exportID, func(j *BundleExportJob) {
		j.Status = "running"
		j.Stage = "exporting"
	})

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := s.engine.ExportSnapshot(runCtx, pin, format, outPath); err != nil {
		_ = os.Remove(outPath)
		if ctx.Err() != nil {
			s.updateExportJob(wsID, exportID, func(j *BundleExportJob) {
				j.Status = "canceled"
				j.Stage = "canceled"
				j.FinishedAt = model.NowISO()
			})
			return
		}
		s.updateExportJob(wsID, exportID, func(j *BundleExportJob) {
			j.Status = "failed"
			j.Stage = "failed"
			j.Error = "导出失败，请检查当前版本的存储状态"
			j.FinishedAt = model.NowISO()
		})
		return
	}

	var sizeBytes int64
	if st, err := os.Stat(outPath); err == nil {
		sizeBytes = st.Size()
	}
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	s.updateExportJob(wsID, exportID, func(j *BundleExportJob) {
		j.Status = "completed"
		j.Stage = "completed"
		j.ItemsDone = 1
		j.BytesWritten = sizeBytes
		j.FinishedAt = model.NowISO()
		j.ExpiresAt = expiresAt
	})
	s.audit(wsID, "admin", "info", actor, "export_table", assetID, 0, fileName)
}
