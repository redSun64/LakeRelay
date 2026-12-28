package api

import (
	"encoding/json"
	"github.com/redSun64/LakeRelay/internal/dagster"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPasswordAccess(t *testing.T) {
	for _, key := range []string{"ADS_OIDC_ISSUER", "ADS_OIDC_CLIENT_ID", "ADS_OIDC_REDIRECT_URL", "ADS_OIDC_CLIENT_SECRET", "ADS_BOOTSTRAP_SUB"} {
		t.Setenv(key, "")
	}
	t.Setenv("ADS_LOCAL_LOGIN", "1")
	t.Setenv("ADS_ADMIN_USERNAME", "root")
	pw := randomToken("", 18)
	t.Setenv("ADS_ADMIN_PASSWORD", pw)
	driver := "sqlite"
	if os.Getenv("ADS_TEST_POSTGRES") != "" {
		driver = "postgres"
	}
	db, err := store.OpenConfigured(driver, filepath.Join(t.TempDir(), "test.db"), os.Getenv("ADS_TEST_POSTGRES"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{store: db, identity: newIdentity(db.DB()), hub: NewHub()}
	h := s.routes()
	call := func(path string, cookie *http.Cookie, u any, status int) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(u)
		req := httptest.NewRequest("POST", path, strings.NewReader(string(body)))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: expected %d got %d %s", path, status, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), pw) {
			t.Fatal("password returned")
		}
		return w
	}
	const login = "/auth/password"
	const create = "/api/users/create"
	admin := call(login, nil, newAccount{Username: "root", Password: pw}, 200).Result().Cookies()[0]
	dev := newAccount{Username: "Tester", Password: randomToken("", 16), WorkspaceID: "default", Role: "developer"}
	call(create, admin, dev, 201)
	dev.Username = "tester"
	call(create, admin, dev, 409)
	call(login, nil, newAccount{Username: "tester", Password: pw}, 401)
	session := call(login, nil, dev, 200).Result().Cookies()[0]
	call(create, session, dev, 403)
	var role, id string
	err = db.DB().QueryRow("SELECT role,user_id FROM workspace_members JOIN users ON users.id=user_id WHERE subject='tester'").Scan(&role, &id)
	if err != nil || role != "developer" {
		t.Fatal(err, role)
	}
	other, err := db.CreateWorkspace(t.Context(), model.Workspace{Slug: "other", Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	member := map[string]string{"ID": id, "WorkspaceID": other.ID, "Role": "developer"}
	call("/api/users/assign", session, member, 403)
	call("/api/users/assign", admin, member, 200)
	member["Role"] = "admin"
	call("/api/users/assign", admin, member, 409)
	var got string
	if db.DB().QueryRow("SELECT role FROM workspace_members WHERE user_id=? AND workspace_id=?", id, other.ID).Scan(&got) != nil || got != "developer" {
		t.Fatal("duplicate assignment changed role")
	}
	call(create, admin, newAccount{Username: "another", Password: randomToken("", 18), WorkspaceID: other.ID, Role: "developer"}, 201)
	const change = "/api/users/password"
	next := randomToken("", 16)
	call(change, session, map[string]string{"CurrentPassword": "wrong", "Password": next}, 400)
	call(change, session, map[string]string{"ID": "other", "Password": next}, 403)
	second := call(login, nil, dev, 200).Result().Cookies()[0]
	call(change, session, map[string]string{"CurrentPassword": dev.Password, "Password": next}, 200)
	call(create, second, dev, 401)
	call(login, nil, dev, 401)
	dev.Password = next
	session = call(login, nil, dev, 200).Result().Cookies()[0]
	replacement := randomToken("", 16)
	call(change, admin, map[string]string{"ID": id, "Password": replacement}, 200)
	call(create, session, dev, 401)
	call(login, nil, dev, 401)
	dev.Password = replacement
	session = call(login, nil, dev, 200).Result().Cookies()[0]
	if _, err = db.DB().Exec("UPDATE users SET disabled=1 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	call(login, nil, dev, 401)
	call(create, session, dev, 401)
}
func TestLocalPasswordEnabledByDefault(t *testing.T) {
	for _, key := range []string{"ADS_OIDC_ISSUER", "ADS_OIDC_CLIENT_ID", "ADS_OIDC_REDIRECT_URL", "ADS_OIDC_CLIENT_SECRET", "ADS_BOOTSTRAP_SUB", "ADS_LOCAL_LOGIN", "ADS_ADMIN_USERNAME", "ADS_ADMIN_PASSWORD"} {
		t.Setenv(key, "")
	}
	db, err := store.OpenConfigured("sqlite", filepath.Join(t.TempDir(), "test.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{store: db, identity: newIdentity(db.DB())}
	if s.identity == nil || s.identity.password == nil {
		t.Fatal("local password login should be enabled by default")
	}
	var subject string
	if err := db.DB().QueryRow("SELECT subject FROM users WHERE issuer=? AND platform=1", localIssuer).Scan(&subject); err != nil || subject != "admin" {
		t.Fatalf("default administrator: %q %v", subject, err)
	}
}

func TestWorkspaceMetadata(t *testing.T) {
	m := dagster.RepoMetadata{ReleaseIDs: map[string]string{"a": "ra", "b": "rb"}, ReleaseID: "rb", Error: "private", TaskCount: 20}
	view := workspaceMetadata(m, "a", "ra")
	if view.ReleaseID != "ra" || len(view.ReleaseIDs) != 1 || view.Error != "" || view.TaskCount != 0 {
		t.Fatalf("unexpected metadata: %+v", view)
	}
	if workspaceMetadata(m, "c", "").ReleaseID != "" {
		t.Fatal("foreign release")
	}
}
