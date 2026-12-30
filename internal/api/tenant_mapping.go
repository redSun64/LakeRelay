package api

import (
	"context"
	"fmt"
	"github.com/go-chi/chi/v5"
	"maps"

	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
	"github.com/redSun64/LakeRelay/internal/tools"
	"net/http"
	"os"
	"slices"
	"time"
)

func (s *Server) resolveIdentitySecret(ep model.Endpoint) (secret, source string, err error) {
	if ep.IdentitySecretEnc != "" {
		plain, derr := direct.DecryptPassword(ep.IdentitySecretEnc, s.cfg.DataDir)
		if derr != nil {
			return "", "endpoint", fmt.Errorf("解密端点签名密钥失败: %w", derr)
		}
		if len(plain) < 32 {
			return "", "endpoint", fmt.Errorf("端点签名密钥长度不足 32 字节")
		}
		return plain, "endpoint", nil
	}
	if env := os.Getenv("ADS_MCP_IDENTITY_SECRET"); len(env) >= 32 {
		return env, "env", nil
	}
	return "", "", nil
}

func (s *Server) populateEndpointSecretMeta(ep *model.Endpoint) {
	if ep.IdentitySecretEnc != "" {
		ep.HasIdentitySecret = true
		ep.IdentitySecretSource = "endpoint"
	} else if len(os.Getenv("ADS_MCP_IDENTITY_SECRET")) >= 32 {
		ep.HasIdentitySecret = false
		ep.IdentitySecretSource = "env"
	} else {
		ep.HasIdentitySecret = false
		ep.IdentitySecretSource = ""
	}
}

// Resolve one hop only. All SQL runs under the original connection's credentials.
func (s *Server) resolveCrossDatabases(ctx context.Context, c *model.Connection, revisions map[string]int) error {
	return s.resolveTargets(ctx, c, revisions, false)
}

func (s *Server) resolveTargets(ctx context.Context, c *model.Connection, revisions map[string]int, checkProfile bool) error {
	if !c.TenantPolicy.Enabled || len(c.TenantPolicy.CrossDatabaseConnections) == 0 {
		return nil
	}
	c.CrossDatabasePolicies = map[string]model.TenantPolicy{}
	for db, id := range c.TenantPolicy.CrossDatabaseConnections {
		target, err := s.store.GetConnection(ctx, c.WorkspaceID, id)
		if err != nil || !canShareTenantPolicy(*c, target, db) || (checkProfile && c.ProfileID != target.ProfileID) {
			return fmt.Errorf("跨库授权 %s 无效，请选择本工作空间同实例、已启用租户隔离的 MySQL 直连", db)
		}
		if revisions != nil {
			if prev, ok := revisions[id]; ok && prev != target.Revision {
				return fmt.Errorf("数据源已更新，请重新检查")
			}
			revisions[id] = target.Revision
		}
		c.CrossDatabasePolicies[db] = target.TenantPolicy
	}
	return nil
}

func canShareTenantPolicy(c, target model.Connection, db string) bool {
	return db != "" && db != c.Database && db == target.Database && c.WorkspaceID == target.WorkspaceID &&
		c.Purpose == "direct" && target.Purpose == "direct" && c.Family == model.FamilyMySQL && target.Family == model.FamilyMySQL &&
		c.Host != "" && c.Host == target.Host && c.Port == target.Port && target.TenantPolicy.Enabled
}

func (s *Server) checkTenantEndpoints(ctx context.Context, ws string, eps []model.Endpoint) (*store.TenantCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	check := &store.TenantCheck{PrebuiltBindings: map[string]string{}, Endpoints: eps, Tools: map[string]int{}, Connections: map[string]int{}}
	schemas := map[string][]model.TableMeta{}
	checked := map[string]bool{}
	for _, ep := range eps {
		groups, e := s.prebuiltGroups(ctx, ws, ep.AuthMode, ep.PrebuiltToolKeys)
		if e != nil {
			return nil, e
		}
		for _, group := range groups {
			for _, conn := range group {
				if rev, ok := check.Connections[conn.ID]; ok && rev != conn.Revision {
					return nil, fmt.Errorf("请重新检查连接")
				}
				check.Connections[conn.ID] = conn.Revision
				check.PrebuiltBindings[conn.ID] = prebuiltBinding(conn)
				if conn.TenantPolicy.Enabled {
					if err := s.checkMapping(ep); err != nil {
						return nil, err
					}
				}
			}
		}
		for _, id := range ep.ToolIDs {
			t, err := s.store.GetTool(ctx, ws, id)
			if err != nil {
				return nil, fmt.Errorf("端点 %s 无法读取工具 %s", ep.Slug, id)
			}
			if prev, ok := check.Tools[id]; ok && prev != t.Revision {
				return nil, fmt.Errorf("工具已更新，请重新检查")
			}
			check.Tools[id] = t.Revision
			if _, reserved := groups[t.Name]; reserved {
				return nil, fmt.Errorf("工具名称 %s 与预置工具重复", t.Name)
			}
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
			if t.DatabaseGrants == nil {
				t.DatabaseGrants = map[string]string{}
			}
			if err := s.resolveToolScope(ctx, &c, t.DatabaseGrants, check.Connections); err != nil {
				return nil, err
			}
			if !c.TenantPolicy.Enabled {
				if c.Family == model.FamilyMySQL {
					if err := checkReferences(t, c); err != nil {
						return nil, err
					}
				}
				continue
			}
			if err := s.checkMapping(ep); err != nil {
				return nil, err
			}
			if checked[id] {
				continue
			}
			var metadata []model.TableMeta
			for _, db := range append([]string{c.Database}, slices.Sorted(maps.Keys(c.CrossDatabasePolicies))...) {
				key := c.ID + "\x00" + db
				if _, ok := schemas[key]; !ok {
					c.Schema = db
					schemas[key], err = direct.TestConnection(ctx, c, "", s.cfg.DataDir, true)
					if err != nil {
						return nil, fmt.Errorf("无法检查 %s 的表结构: %w", db, err)
					}
				}
				metadata = append(metadata, schemas[key]...)
			}
			variants, err := tools.TenantVariants(t.Content, t.Params)
			if err != nil {
				return nil, fmt.Errorf("工具 %s：%w", t.Name, err)
			}
			for _, q := range variants {
				if err := direct.CheckTenantSQL(c, q, metadata); err != nil {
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
func (s *Server) checkMapping(ep model.Endpoint) error {
	m, err := ep.TenantMapping.Normalize(ep.AuthMode)
	if err != nil {
		return fmt.Errorf("端点 %s：%w", ep.Slug, err)
	}
	if m.Mode == "header" {
		secret, _, serr := s.resolveIdentitySecret(ep)
		if serr != nil {
			return fmt.Errorf("端点 %s：%w", ep.Slug, serr)
		}
		if len(secret) < 32 {
			return fmt.Errorf("端点 %s 缺少有效的签名密钥（请在「接入与鉴权」中生成或填写至少 32 字节密钥，或设置环境变量 ADS_MCP_IDENTITY_SECRET）", ep.Slug)
		}
	}
	return nil
}
