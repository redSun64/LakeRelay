package api

import (
	"context"
	"github.com/alexedwards/scs/v2"
	"github.com/redSun64/agent-data-studio/internal/model"
	"github.com/redSun64/agent-data-studio/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestWorkspaceMenuCheck(t *testing.T) {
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
	b, err := db.CreateOwnedWorkspace(c, model.Workspace{Name: "B", Slug: "b"}, dev)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"connections", "assets", "tasks", "instances", "runs", "audit", "tools", "endpoints", "models", "saved-queries", "workflows", "sync-jobs", "cdc-jobs", "releases", "change-requests", "credentials", "api-keys", "members", "dagster/releases", "dagster/executions", "cutovers"}
	for _, path := range paths {
		check(dev, "GET", "default/"+path, 403)
		check(owner, "GET", b.ID+"/"+path, 403)
	}
	t.Log("denied across workspaces", len(paths)*2)
	con, err := db.CreateConnection(c, model.Connection{WorkspaceID: "default", Name: "A-source", Kind: "mysql"})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := db.CreateAssetWithVersion(c, model.Asset{WorkspaceID: "default", Name: "a_table", Schema: "main"}, model.AssetVersion{})
	if err != nil {
		t.Fatal(err)
	}
	task, err := db.CreateScheduledTask(c, model.ScheduledTask{WorkspaceID: "default", Kind: "model", RefID: "model-a", Name: "A-task", OutputName: "a_table", Cron: "0 * * * *", Timezone: "UTC", ScheduleMode: "cron"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"connections/" + con.ID, "assets/" + asset.ID, "tasks/" + task.ID} {
		check(owner, "GET", "default/"+p, 200)
		check(dev, "GET", b.ID+"/"+p, 404)
	}
	t.Log("resource ownership checks passed")
}
