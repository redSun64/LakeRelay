package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
)

func profileProbeDatabase(kind, requested string) string {
	if db := strings.TrimSpace(requested); db != "" {
		return db
	}
	if kind == "kingbase" {
		return "test"
	}
	switch model.FamilyOfKind(kind) {
	case model.FamilyMySQL:
		return "information_schema"
	case model.FamilyPostgreSQL:
		return "postgres"
	case model.FamilySQLServer:
		return "master"
	default:
		return ""
	}
}

// A saved password or secret reference is only reused under its original driver, address, account, and TLS settings.
func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	ws := workspaceFrom(r)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var req struct {
		Connection      connectionPayload `json:"connection"`
		Members         map[string]int    `json:"members"`
		Databases       []string          `json:"databases"`
		ManualDatabases []string          `json:"manualDatabases"`
		Schemas         map[string]string `json:"schemas"`
	}
	fail := func(msg string) { writeError(w, 422, "invalid_profile", msg) }
	if decodeJSON(r, &req) != nil {
		fail("连接参数格式无效")
		return
	}
	existing, err := s.store.ListConnections(ctx, ws.ID)
	if err != nil {
		fail("无法读取已有连接")
		return
	}
	p := req.Connection
	probeDB := strings.TrimSpace(p.Database)
	var src *model.Connection
	if p.ID != "" {
		i := slices.IndexFunc(existing, func(x model.Connection) bool { return x.ID == p.ID })
		if i < 0 || existing[i].Purpose != "direct" || !model.FamilySupportsDirect(model.FamilyOfKind(existing[i].Kind)) {
			fail("原连接不存在或不支持共享实例")
			return
		}
		src = &existing[i]
		if strings.TrimSpace(p.Kind) == "" {
			p.Kind = src.Kind
		}
	} else if strings.TrimSpace(p.Kind) == "" {
		p.Kind = "mysql"
	}
	p.Kind = model.NormalizeKind(p.Kind)
	if !model.IsSupportedKind(p.Kind) || !model.FamilySupportsDirect(model.FamilyOfKind(p.Kind)) {
		fail("仅支持 MySQL、OceanBase、PostgreSQL、Kingbase 与 SQL Server 直连实例")
		return
	}
	if src != nil && p.Kind != src.Kind {
		fail("共享实例不支持更换数据库类型")
		return
	}
	p.Purpose = "direct"
	p.Database = profileProbeDatabase(p.Kind, probeDB)
	c := p.toModel(ws.ID, nil)
	c.ProfileName = c.Name
	hasNewSecret := p.SecretRef != nil && strings.TrimSpace(*p.SecretRef) != ""
	if src != nil {
		c.ProfileID = src.ProfileID
		if p.Password == "" && !hasNewSecret {
			if src.Kind != c.Kind || src.Host != c.Host || src.Port != c.Port || src.Username != c.Username || src.SSLMode != c.SSLMode {
				fail("更改类型、地址、账号或 TLS 请重新填写凭据")
				return
			}
			c.SecretRef, c.EncryptedPassword = src.SecretRef, src.EncryptedPassword
		} else if p.Password != "" {
			c.SecretRef = ""
		}
	} else if p.Password != "" {
		c.SecretRef = ""
	}
	if err := validateConnection(&c); err != nil {
		fail(err.Error())
		return
	}
	pw, err := direct.ResolveConnectionPassword(c, s.cfg.DataDir, p.Password)
	if err != nil {
		fail("无法读取连接凭据")
		return
	}

	isDiscover := strings.HasSuffix(r.URL.Path, "/discover")
	var discovered []string
	if isDiscover || len(req.Databases) > 0 {
		c.Database = probeDB
		discovered, err = direct.DiscoverDatabases(ctx, c, pw)
		if err != nil {
			fail("无法发现数据库，请检查连接和权限")
			return
		}
		if isDiscover {
			writeJSON(w, 200, map[string]any{"databases": discovered})
			return
		}
	}

	if p.Password != "" {
		c.EncryptedPassword, err = direct.EncryptPassword(p.Password, s.cfg.DataDir)
		if err != nil {
			fail("凭据加密失败")
			return
		}
	}

	var members []model.Connection
	used := map[string]bool{}
	if p.ID != "" && req.Members[p.ID] == 0 {
		fail("必须保留原连接")
		return
	}
	for _, x := range existing {
		rev, link := req.Members[x.ID]
		if !link && c.ProfileID != "" && x.ProfileID == c.ProfileID {
			fail("不能移除已有数据库")
			return
		}
		if !link {
			continue
		}
		if x.Revision != rev || x.Kind != c.Kind || x.Purpose != "direct" || (x.ProfileID != "" && x.ProfileID != c.ProfileID) || used[x.Database] {
			fail("已有连接发生变化或数据库不可用")
			return
		}
		if discovered != nil && !slices.Contains(discovered, x.Database) {
			fail("已有数据库不在实例可访问列表内")
			return
		}
		if x.ProfileID == "" && x.ID != p.ID && (x.Host != c.Host || x.Port != c.Port || x.Username != c.Username || x.SSLMode != c.SSLMode) {
			fail("仅可合并同实例同账号同 TLS 的独立连接")
			return
		}
		if discovered == nil {
			probeMember := c
			probeMember.Database = x.Database
			probeMember.Schema = x.Schema
			if _, err := direct.TestConnection(ctx, probeMember, pw, s.cfg.DataDir, false); err != nil {
				fail("无法连接数据库 " + x.Database)
				return
			}
		}
		members = append(members, x)
		used[x.Database] = true
	}
	if len(members) != len(req.Members) {
		fail("连接不存在")
		return
	}

	appendDatabases := func(list []string, requireDiscovered bool) bool {
		family := model.FamilyOfKind(c.Kind)
		for _, rawDB := range list {
			db := strings.TrimSpace(rawDB)
			if db == "" || used[db] || (requireDiscovered && !slices.Contains(discovered, db)) {
				fail("数据库重复或未授权")
				return false
			}
			used[db] = true
			m := c
			m.ID = ""
			m.ProfileID = ""
			m.Database = db
			m.Name = c.ProfileName + " / " + db
			m.Revision = 1
			if family == model.FamilyMySQL {
				m.Schema = db
			} else if sch := strings.TrimSpace(req.Schemas[db]); sch != "" {
				m.Schema = sch
			} else {
				m.Schema = model.DefaultSchemaFor(m)
			}
			m.TenantPolicy = model.TenantPolicy{
				Enabled:        family == model.FamilyMySQL,
				DefaultColumn:  "tenant_id",
				ColumnAliases:  []string{},
				PublicTables:   []string{},
				TableOverrides: map[string]string{},
			}
			if err = validateConnection(&m); err != nil {
				fail(err.Error())
				return false
			}
			m.Tables, err = direct.TestConnection(ctx, m, pw, s.cfg.DataDir, true)
			if err != nil {
				fail("无法读取数据库 " + db + " 的表结构")
				return false
			}
			m.Status = "connected"
			m.LastCheckedAt = model.NowISO()
			members = append(members, m)
		}
		return true
	}
	if !appendDatabases(req.Databases, true) || !appendDatabases(req.ManualDatabases, false) {
		return
	}
	if len(members) == 0 {
		fail("至少选择一个数据库")
		return
	}
	if err = s.store.SaveProfile(ctx, c, members); err != nil {
		writeError(w, 409, "profile_conflict", "连接名称、数据库重复或版本冲突，请刷新后重试")
		return
	}
	for _, m := range members {
		if m.ID != "" {
			s.pools.Invalidate(ws.ID, m.ID)
		}
	}
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "save_profile", c.ProfileName, 0, "更新共享连接与数据库绑定")
	writeJSON(w, 200, map[string]any{"ok": true})
}
