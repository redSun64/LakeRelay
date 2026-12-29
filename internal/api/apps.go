package api

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
	"net/http"
	"slices"
	"strings"
)

func validChart(c model.Chart) bool {
	if c.Name == "" || len(c.Name) > 256 || len(c.Unit) > 64 || !slices.Contains([]string{"line", "area", "bar", "stack", "row", "combo", "scatter", "pie", "ring", "funnel", "number", "gauge", "table"}, c.Kind) {
		return false
	}
	noX := slices.Contains([]string{"number", "gauge"}, c.Kind)
	if !noX && (c.X == "" || len(c.X) > 512) {
		return false
	}
	if (len(c.Y) == 0 && c.Kind != "table") || len(c.Y) > 64 {
		return false
	}
	if slices.Contains([]string{"number", "gauge", "pie", "ring", "funnel"}, c.Kind) && len(c.Y) != 1 {
		return false
	}
	if c.Kind == "combo" && len(c.Y) < 2 {
		return false
	}
	for i, f := range c.Y {
		if f == "" || len(f) > 512 || slices.Contains(c.Y[:i], f) || (!noX && f == c.X) {
			return false
		}
	}
	if len(c.FieldLabels) > 200 {
		return false
	}
	for k, v := range c.FieldLabels {
		if k == "" || len(k) > 128 || len(v) > 128 {
			return false
		}
	}
	if c.Paging != nil && c.Paging.Enabled {
		field := strings.TrimSpace(c.Paging.CursorField)
		if field == "" || len(field) > 128 {
			return false
		}
	}
	return true
}
func (s *Server) handleSaveChart(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	var c model.Chart
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, 400, "bad_request", "无效配置")
		return
	}
	c.Name = strings.TrimSpace(c.Name)
	if !validChart(c) {
		writeError(w, 422, "validation_error", "请检查名称、图表类型和字段映射")
		return
	}
	c, err := s.store.SaveChart(r.Context(), ws.ID, c)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, 409, "conflict", "工具不存在或应用已更新，请刷新")
		return
	}
	if err != nil {
		writeError(w, 500, "internal_error", err.Error())
		return
	}
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "save_mcp_app", c.ID, 0, c.Name)
	s.hub.Publish(ws.ID, "tool", map[string]any{"action": "save_app", "id": c.ID})
	writeJSON(w, 200, c)
}
func (s *Server) handleDeleteChart(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	id := chi.URLParam(r, "appId")
	err := s.store.DeleteChart(r.Context(), ws.ID, id)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, 409, "conflict", "请先从端点解除绑定")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, 404, "not_found", "应用不存在")
		return
	}
	if err != nil {
		writeError(w, 500, "internal_error", err.Error())
		return
	}
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "delete_mcp_app", id, 0, "删除应用")
	s.hub.Publish(ws.ID, "tool", map[string]any{"action": "delete_app", "id": id})
	writeJSON(w, 200, map[string]bool{"deleted": true})
}
func (s *Server) checkApps(r *http.Request, ws string, ep model.Endpoint) error {
	if len(ep.AppIDs) == 0 {
		return nil
	}
	charts, err := s.store.Charts(r.Context(), ws)
	if err != nil {
		return err
	}
	_, err = store.ChartBindings(charts, ep)
	return err
}
