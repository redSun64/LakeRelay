package api

import (
	"context"
	"fmt"
	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/tools"
	"net/http"
	"slices"
)

func referencedDatabases(t model.Tool, base string) ([]string, error) {
	queries, err := tools.TenantVariants(t.Content, t.Params)
	if err != nil {
		return nil, err
	}
	refs := []string{}
	for _, q := range queries {
		dbs, e := direct.DatabaseReferences(q)
		if e != nil {
			return nil, e
		}
		for _, db := range dbs {
			if db != base && !slices.Contains(refs, db) {
				refs = append(refs, db)
			}
		}
	}
	return refs, nil
}
func (s *Server) handleDatabaseReferences(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	var p toolPayload
	if decodeJSON(r, &p) != nil {
		writeError(w, 400, "invalid", "SQL 参数无效")
		return
	}
	ws := workspaceFrom(r)
	c, e := s.store.GetConnection(r.Context(), ws.ID, p.ConnectionID)
	if e != nil || c.Family != model.FamilyMySQL || c.Purpose != "direct" {
		writeError(w, 422, "invalid", "请选择 MySQL 直连库")
		return
	}
	refs, e := referencedDatabases(toolFromPayload(p, ws.ID, nil), c.Database)
	if e != nil {
		writeError(w, 422, "invalid", e.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"databases": refs})
}

func (s *Server) resolveToolScope(ctx context.Context, c *model.Connection, grants map[string]string, revisions map[string]int) error {
	// Only older published snapshots use the previous connection-level grants.
	if grants == nil {
		return s.resolveCrossDatabases(ctx, c, revisions)
	}
	c.TenantPolicy.CrossDatabaseConnections = grants
	if len(grants) == 0 {
		return nil
	}
	if c.Family != model.FamilyMySQL || c.Purpose != "direct" {
		return fmt.Errorf("仅 MySQL 直连可授权跨库")
	}
	if c.TenantPolicy.Enabled {
		return s.resolveTargets(ctx, c, revisions, true)
	}
	for db, id := range grants {
		target, err := s.store.GetConnection(ctx, c.WorkspaceID, id)
		if err != nil || target.TenantPolicy.Enabled || target.Family != c.Family || target.Host != c.Host || target.Port != c.Port || target.Database != db || target.Purpose != "direct" || db == c.Database || db == "" || target.ProfileID != c.ProfileID {
			return fmt.Errorf("跨库授权 %s 无效，需在同一连接下使用相同隔离模式", db)
		}
		if revisions != nil {
			if old, ok := revisions[id]; ok && old != target.Revision {
				return fmt.Errorf("目标数据库已更新")
			}
			revisions[id] = target.Revision
		}
	}
	return nil
}
func checkReferences(t model.Tool, c model.Connection) error {
	refs, err := referencedDatabases(t, c.Database)
	if err != nil {
		return err
	}
	for _, db := range refs {
		if t.DatabaseGrants[db] == "" {
			return fmt.Errorf("工具 %s 尚未授权访问数据库 %s", t.Name, db)
		}
	}
	return nil
}

func remapGrants(grants, ids map[string]string) map[string]string {
	out := map[string]string{}
	for db, id := range grants {
		if mapped := ids[id]; mapped != "" {
			out[db] = mapped
		}
	}
	return out
}
