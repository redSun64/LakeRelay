package api

import (
	"context"
	"github.com/alexedwards/scs/v2"
	"github.com/redSun64/agent-data-studio/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestMembershipBoundary(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "ads.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := &identity{SessionManager: scs.New(), bootstrap: "owner"}
	a.Store = sessionDB{db.DB()}
	s := &Server{identity: a, store: db}
	c := context.Background()
	owner, e := s.provision(c, "idp", "owner", "a", "")
	if e != nil {
		t.Fatal(e)
	}
	dev, e := s.provision(c, "idp", "dev", "b", "")
	if e != nil {
		t.Fatal(e)
	}
	router := s.routes()
	check := func(id, method, path string, want int) {
		t.Helper()
		rw := httptest.NewRecorder()
		a.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.Put(r.Context(), "uid", id) })).ServeHTTP(rw, httptest.NewRequest("GET", "/", nil))
		req := httptest.NewRequest(method, "/api/workspaces/"+path, nil)
		req.AddCookie(rw.Result().Cookies()[0])
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, out.Code, want, out.Body.String())
		}
	}
	check(owner, "GET", "default/members", 200)
	check(dev, "GET", "default/members", 403)
	check(dev, "GET", "default/tools", 403)
	if _, e = db.DB().Exec("INSERT INTO workspace_members VALUES('default',?,'developer')", dev); e != nil {
		t.Fatal(e)
	}
	check(dev, "GET", "default/tools", 200)
	check(dev, "GET", "default/members", 403)
	check(dev, "POST", "default/members", 403)
	check(dev, "POST", "default/releases", 403)
	check(dev, "POST", "default/endpoints", 403)
	check(dev, "POST", "default/connections", 403)
	if _, e = db.DB().Exec("DELETE FROM workspace_members WHERE user_id=?", dev); e != nil {
		t.Fatal(e)
	}
	check(dev, "GET", "default/tools", 403)
	if _, e = db.DB().Exec("UPDATE users SET disabled=1 WHERE id=?", dev); e != nil {
		t.Fatal(e)
	}
	check(dev, "GET", "default/tools", 401)
	if _, e = s.provision(c, "idp", "dev", "b", ""); e == nil {
		t.Fatal("disabled identity accepted")
	}
	if _, e = db.DB().Exec("DELETE FROM workspace_members WHERE user_id=?", owner); e != nil {
		t.Fatal(e)
	}
	check(owner, "GET", "default/tools", 403)
}
