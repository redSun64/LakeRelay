package api

import (
	"context"
	"errors"
	"fmt"
	"mime"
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
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	a, err := s.store.GetAsset(ctx, ws.ID, chi.URLParam(r, "assetId"))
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
	v, err := s.store.GetAssetVersion(ctx, a.CurrentVersionID)
	if err != nil || v.AssetID != a.ID || v.WorkspaceID != ws.ID {
		writeError(w, 404, "not_found", "未找到表版本")
		return
	}
	dir, err := os.MkdirTemp("", "lr-export-")
	if err != nil {
		writeError(w, 500, "storage", "无法创建临时目录")
		return
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "data."+format)
	pin := engine.CurrentPins([]model.Asset{a}, map[string]model.AssetVersion{a.ID: v})[0]
	if err = s.engine.ExportSnapshot(ctx, pin, format, file); err != nil {
		writeError(w, 500, "export_error", "导出失败，请检查当前版本的存储状态")
		return
	}
	f, err := os.Open(file)
	if err != nil {
		writeError(w, 500, "storage", "读取导出文件失败")
		return
	}
	defer f.Close()
	name := fmt.Sprintf("%s_v%d.%s", a.Name, v.Version, format)
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "export_table", a.ID, 0, name)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/vnd.apache.parquet")
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	}
	http.ServeContent(w, r, name, time.Time{}, f)
}
