package store

import (
	"context"
	"github.com/redSun64/agent-data-studio/internal/model"
	"os"
	"testing"
)

func TestPostgresControl(t *testing.T) {
	dsn := os.Getenv("ADS_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires disposable database")
	}
	st, e := OpenConfigured("postgres", "", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	c := context.Background()
	if _, e = st.GetWorkspace(c, "default"); e != nil {
		t.Fatal(e)
	}
	w, e := st.CreateWorkspace(c, model.Workspace{Slug: NewID("customer"), Name: "customer"})
	if e != nil {
		t.Fatal(e)
	}
	trial, e := st.OpenTrial(c, t.TempDir()+"/trial.db", w.ID)
	if e != nil {
		t.Fatal(e)
	}
	defer trial.Close()
	if _, e = trial.GetWorkspace(c, w.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = st.ListReleases(c, w.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = st.DB().Exec("INSERT INTO users(id,issuer,subject,name,email) VALUES(?,?,?,?,?)", w.ID, "idp", w.ID, "dev", ""); e != nil {
		t.Fatal(e)
	}
	if _, e = st.DB().Exec("INSERT INTO workspace_members VALUES(?,?,'developer')", w.ID, w.ID); e != nil {
		t.Fatal(e)
	}
}
