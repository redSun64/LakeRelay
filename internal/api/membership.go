package api

import (
	"github.com/casbin/casbin/v2"
	casmodel "github.com/casbin/casbin/v2/model"
	"github.com/go-chi/chi/v5"
	"github.com/redSun64/agent-data-studio/internal/model"
	"net/http"
	"os"
	"strings"
)

func rolePolicy() *casbin.Enforcer {
	m, e := casmodel.NewModelFromString(`[request_definition]
r = role, action
[policy_definition]
p = role, action
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = r.role == p.role && (p.action == "*" || r.action == p.action)`)
	if e != nil {
		panic(e)
	}
	en, e := casbin.NewEnforcer(m)
	if e != nil {
		panic(e)
	}
	if _, e = en.AddPolicies([][]string{{"admin", "*"}, {"developer", "develop"}}); e != nil {
		panic(e)
	}
	return en
}

var accessPolicy = rolePolicy()

func canAccess(role, method, path string) bool {
	action := "manage"
	resource, _, _ := strings.Cut(strings.Trim(path, "/"), "/")
	if method == "GET" && resource != "members" && resource != "bundle" {
		action = "develop"
	}
	if method != "GET" {
		switch resource {
		case "query", "saved-queries", "tools", "models", "folders", "assets", "change-requests", "yaml", "workflows", "tasks", "sync-jobs", "cdc-jobs":
			action = "develop"
			for _, suffix := range []string{"/approve", "/reject", "/apply", "/publish", "/batch-publish", "/schedule", "/cutover", "/pause", "/resume", "/run", "/batch-run", "/backfill", "/start", "/stop", "/reset", "/reset-state"} {
				if strings.HasSuffix(strings.TrimRight(path, "/"), suffix) {
					action = "manage"
				}
			}
		}
	}
	ok, e := accessPolicy.Enforce(role, action)
	return e == nil && ok
}
func (s *Server) accounts(w http.ResponseWriter, r *http.Request) {
	u := s.current(r)
	ws := workspaceFrom(r).ID
	if u.ID == "" || (ws == "" && u.Platform != 1) || (ws != "" && s.role(r, ws, u.ID) != "admin") {
		denied(w)
		return
	}
	db := s.store.DB()
	c := r.Context()
	if r.Method == "GET" {
		q := "SELECT u.id,u.name,u.email,u.platform,u.disabled,coalesce(m.role,'') FROM users u LEFT JOIN workspace_members m ON m.user_id=u.id AND m.workspace_id=?"
		if ws != "" {
			q += " WHERE m.role IS NOT NULL"
		}
		rows, e := db.QueryContext(c, q, ws)
		if e != nil {
			http.Error(w, "读取失败", 500)
			return
		}
		defer rows.Close()
		list := []account{}
		for rows.Next() {
			var a account
			if rows.Scan(&a.ID, &a.Name, &a.Email, &a.Platform, &a.Disabled, &a.Role) != nil {
				http.Error(w, "读取失败", 500)
				return
			}
			list = append(list, a)
		}
		if rows.Err() != nil {
			http.Error(w, "读取失败", 500)
			return
		}
		writeJSON(w, 200, list)
		return
	}
	var req account
	if decodeJSON(r, &req) != nil || req.ID == "" || req.ID == u.ID {
		denied(w)
		return
	}
	var e error
	if ws == "" {
		if req.Disabled != 0 && req.Disabled != 1 {
			denied(w)
			return
		}
		_, e = db.ExecContext(c, "UPDATE users SET disabled=? WHERE id=? AND platform=0", req.Disabled, req.ID)
	} else if r.Method == "DELETE" {
		_, e = db.ExecContext(c, "DELETE FROM workspace_members WHERE workspace_id=? AND user_id=?", ws, req.ID)
	} else if req.Role == "admin" || req.Role == "developer" {
		_, e = db.ExecContext(c, "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES(?,?,?) ON CONFLICT(workspace_id,user_id) DO UPDATE SET role=excluded.role", ws, req.ID, req.Role)
	} else {
		denied(w)
		return
	}
	if e != nil {
		writeError(w, 400, "invalid", "请检查用户 ID")
		return
	}
	if ws != "" {
		_, _ = s.store.AddAudit(c, model.AuditEvent{WorkspaceID: ws, Category: "access", Level: "info", Actor: u.ID, Action: "members." + r.Method, Target: req.ID, Detail: req.Role})
	}
	writeJSON(w, 200, true)
}
func (s *Server) identityRoutes(r chi.Router) {
	r.Get("/auth/me", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		user := s.current(r)
		roles := map[string]string{}
		if user.ID != "" {
			rows, err := s.store.DB().QueryContext(r.Context(), "SELECT workspace_id,role FROM workspace_members WHERE user_id=?", user.ID)
			if err != nil {
				http.Error(w, "读取空间失败", 500)
				return
			}
			defer rows.Close()
			for rows.Next() {
				var id, role string
				if rows.Scan(&id, &role) != nil {
					http.Error(w, "读取空间失败", 500)
					return
				}
				roles[id] = role
			}
			if rows.Err() != nil {
				http.Error(w, "读取空间失败", 500)
				return
			}
		}
		writeJSON(w, 200, map[string]any{"enabled": s.identity != nil, "password": s.identity != nil && s.identity.password != nil, "oidc": s.identity != nil && s.identity.verify != nil, "demo": os.Getenv("ADS_DEMO_LOGIN") == "1", "user": user, "roles": roles})
	})
	if s.identity == nil {
		return
	}
	if s.identity.password != nil {
		r.Post("/auth/password", s.passwordLogin)
	}
	if s.identity.verify != nil {
		r.Get("/auth/login", s.login)
		r.Get("/auth/callback", s.callback)
	}
	r.Post("/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if s.identity.Destroy(r.Context()) != nil {
			http.Error(w, "退出失败", 500)
			return
		}
		http.Redirect(w, r, "/", 303)
	})
}
