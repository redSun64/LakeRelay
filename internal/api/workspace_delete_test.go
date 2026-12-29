package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redSun64/agent-data-studio/internal/config"
	"github.com/redSun64/agent-data-studio/internal/model"
	"github.com/redSun64/agent-data-studio/internal/store"
)

// Deleting a workspace is reserved for platform super admins: even a workspace
// admin (or a non-member platform admin) must be handled explicitly.
func TestWorkspaceDeleteRequiresPlatformAdmin(t *testing.T) {
	for _, key := range []string{"ADS_OIDC_ISSUER", "ADS_OIDC_CLIENT_ID", "ADS_OIDC_REDIRECT_URL", "ADS_OIDC_CLIENT_SECRET", "ADS_BOOTSTRAP_SUB"} {
		t.Setenv(key, "")
	}
	t.Setenv("ADS_LOCAL_LOGIN", "1")
	t.Setenv("ADS_ADMIN_USERNAME", "root")
	pw := "AdminPass123!"
	t.Setenv("ADS_ADMIN_PASSWORD", pw)
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{store: db, identity: newIdentity(db.DB()), hub: NewHub(), cfg: config.Config{DataDir: t.TempDir()}}
	h := s.routes()
	call := func(method, path string, cookie *http.Cookie, u any, status int) *httptest.ResponseRecorder {
		t.Helper()
		var body string
		if u != nil {
			b, _ := json.Marshal(u)
			body = string(b)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: expected %d got %d %s", method, path, status, w.Code, w.Body.String())
		}
		return w
	}
	admin := call(http.MethodPost, "/auth/password", nil, newAccount{Username: "root", Password: pw}, http.StatusOK).Result().Cookies()[0]
	userPw := "UserPass123!"
	call(http.MethodPost, "/api/users/create", admin, newAccount{Username: "spaceadmin", Password: userPw, WorkspaceID: "default", Role: "admin"}, http.StatusCreated)
	other, err := db.CreateWorkspace(context.Background(), model.Workspace{Slug: "other", Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO workspace_members(workspace_id,user_id,role) SELECT ?, id, 'admin' FROM users WHERE subject='spaceadmin'`, other.ID); err != nil {
		t.Fatal(err)
	}
	spaceAdmin := call(http.MethodPost, "/auth/password", nil, newAccount{Username: "spaceadmin", Password: userPw}, http.StatusOK).Result().Cookies()[0]

	// Workspace admin cannot delete, even their own workspace.
	call(http.MethodDelete, "/api/workspaces/"+other.ID, spaceAdmin, nil, http.StatusForbidden)
	// Built-in default workspace cannot be deleted by anyone.
	call(http.MethodDelete, "/api/workspaces/default", admin, nil, http.StatusConflict)
	// Platform super admin can delete a workspace they are not a member of.
	call(http.MethodDelete, "/api/workspaces/"+other.ID, admin, nil, http.StatusOK)
	if _, err := db.GetWorkspace(context.Background(), other.ID); err == nil {
		t.Fatal("workspace still exists after platform admin deletion")
	}
}
