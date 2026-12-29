package api

import (
	"context"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/redSun64/agent-data-studio/internal/direct"
	"github.com/redSun64/agent-data-studio/internal/model"
	"github.com/redSun64/agent-data-studio/internal/store"
	"github.com/redSun64/agent-data-studio/internal/tools"
	"net/http"
	"os"
	"time"
)

func (s *Server) checkTenantEndpoints(ctx context.Context, ws string, eps []model.Endpoint) (*store.TenantCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	check := &store.TenantCheck{Endpoints: eps, Tools: map[string]int{}, Connections: map[string]int{}}
	schemas := map[string][]model.TableMeta{}
	checked := map[string]bool{}
	for _, ep := range eps {
		for _, id := range ep.ToolIDs {
			t, err := s.store.GetTool(ctx, ws, id)
			if err != nil {
				return nil, fmt.Errorf("端点 %s 无法读取工具 %s", ep.Slug, id)
			}
			if prev, ok := check.Tools[id]; ok && prev != t.Revision {
				return nil, fmt.Errorf("工具已更新，请重新检查")
			}
			check.Tools[id] = t.Revision
			if t.SourceMode != "direct" {
				continue
			}
			c, err := s.store.GetConnection(ctx, ws, t.ConnectionID)
			if err != nil {
				return nil, fmt.Errorf("端点 %s 的工具 %s 缺少直连数据源", ep.Slug, t.Name)
			}
			if prev, ok := check.Connections[c.ID]; ok && prev != c.Revision {
				return nil, fmt.Errorf("数据源已更新，请重新检查")
			}
			check.Connections[c.ID] = c.Revision
			if !c.TenantPolicy.Enabled {
				continue
			}
			m, err := ep.TenantMapping.Normalize(ep.AuthMode)
			if err != nil {
				return nil, fmt.Errorf("端点 %s：%w", ep.Slug, err)
			}
			if m.Mode == "header" && len(os.Getenv("ADS_MCP_IDENTITY_SECRET")) < 32 {
				return nil, fmt.Errorf("端点 %s 缺少有效的 ADS_MCP_IDENTITY_SECRET（至少 32 字节）", ep.Slug)
			}
			if checked[id] {
				continue
			}
			if _, ok := schemas[c.ID]; !ok {
				c.Schema = c.Database
				schemas[c.ID], err = direct.TestConnection(ctx, c, "", s.cfg.DataDir, true)
				if err != nil {
					return nil, fmt.Errorf("端点 %s 无法检查 %s 的表结构：%w", ep.Slug, c.Name, err)
				}
			}
			variants, err := tools.TenantVariants(t.Content, t.Params)
			if err != nil {
				return nil, fmt.Errorf("工具 %s：%w", t.Name, err)
			}
			for _, q := range variants {
				if err := direct.CheckTenantSQL(c, q, schemas[c.ID]); err != nil {
					return nil, fmt.Errorf("端点 %s / %s / %s：%w", ep.Slug, c.Name, t.Name, err)
				}
			}
			checked[id] = true
		}
	}
	return check, nil
}

func (s *Server) handleTestMapping(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	ws := workspaceFrom(r)
	ep, err := s.store.GetEndpoint(r.Context(), ws.ID, chi.URLParam(r, "endpointId"))
	if err != nil {
		writeError(w, 404, "not_found", "端点不存在")
		return
	}
	var m model.TenantMapping
	if err := decodeJSON(r, &m); err != nil {
		writeError(w, 400, "validation_error", "映射格式无效")
		return
	}
	ep.TenantMapping, err = m.Normalize(ep.AuthMode)
	if err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	if _, err = s.checkTenantEndpoints(r.Context(), ws.ID, []model.Endpoint{ep}); err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
