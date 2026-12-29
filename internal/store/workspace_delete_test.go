package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/redSun64/agent-data-studio/internal/model"
)

func TestDeleteWorkspaceRemovesAllData(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ws, err := st.CreateWorkspace(ctx, model.Workspace{Slug: "to-delete", Name: "To Delete"})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.CreateConnection(ctx, model.Connection{
		WorkspaceID: ws.ID, Name: "src", Kind: "postgres", Dialect: "postgres", Purpose: "direct",
		Host: "127.0.0.1", Port: 5432, Database: "erp", Schema: "public", Username: "ads",
	})
	if err != nil {
		t.Fatal(err)
	}
	tool, err := st.CreateTool(ctx, model.Tool{
		WorkspaceID: ws.ID, Name: "t1", Kind: "sql", ConnectionID: conn.ID,
		Content: "SELECT 1", SourceMode: "direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	chart, err := st.SaveChart(ctx, ws.ID, model.Chart{ToolID: tool.ID, Name: "chart1", Kind: "bar", X: "a", Y: []string{"b"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateEndpoint(ctx, model.Endpoint{
		WorkspaceID: ws.ID, Slug: "ep1", Name: "ep1", ToolIDs: []string{tool.ID}, AppIDs: []string{chart.ID},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateRelease(ctx, ReleaseInput{WorkspaceID: ws.ID, Summary: "r1", Author: "tester"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAudit(ctx, model.AuditEvent{WorkspaceID: ws.ID, Category: "admin", Actor: "tester", Action: "seed"}); err != nil {
		t.Fatal(err)
	}

	if err := st.DeleteWorkspace(ctx, "default"); !errors.Is(err, ErrConflict) {
		t.Fatalf("default workspace delete should conflict, got %v", err)
	}
	if err := st.DeleteWorkspace(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing workspace delete should be not found, got %v", err)
	}
	if err := st.DeleteWorkspace(ctx, ws.ID); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}
	if _, err := st.GetWorkspace(ctx, ws.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted workspace still readable: %v", err)
	}
	if _, err := st.GetWorkspace(ctx, "default"); err != nil {
		t.Fatalf("default workspace must remain: %v", err)
	}
	for _, table := range workspaceDeleteOrder {
		var n int
		if err := st.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE workspace_id = ?", ws.ID).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("table %s still has %d rows for deleted workspace", table, n)
		}
	}
}

func TestDeleteWorkspaceRejectsBusy(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ws, err := st.CreateWorkspace(ctx, model.Workspace{Slug: "busy", Name: "Busy"})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.CreateConnection(ctx, model.Connection{
		WorkspaceID: ws.ID, Name: "src", Kind: "postgres", Dialect: "postgres", Purpose: "sync",
		Host: "127.0.0.1", Port: 5432, Database: "erp", Schema: "public", Username: "ads",
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := st.CreateSyncJob(ctx, model.SyncJob{
		WorkspaceID: ws.ID, ConnectionID: conn.ID, Name: "job", SourceSchema: "public",
		SourceTable: "orders", TargetTable: "raw_orders", PrimaryKey: "id", CursorField: "updated_at",
		Mode: "incremental", StorageMode: "local",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSyncJobRuntime(ctx, ws.ID, job.ID, "running", model.NowISO(), "", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteWorkspace(ctx, ws.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy while sync job is running, got %v", err)
	}
	if _, err := st.GetWorkspace(ctx, ws.ID); err != nil {
		t.Fatalf("busy workspace should remain: %v", err)
	}
	if err := st.UpdateSyncJobRuntime(ctx, ws.ID, job.ID, "success", model.NowISO(), "", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteWorkspace(ctx, ws.ID); err != nil {
		t.Fatalf("delete after job stopped: %v", err)
	}
}

func TestRestoreReleaseCreatesCurrentSnapshot(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src, err := st.CreateWorkspace(ctx, model.Workspace{Slug: "src", Name: "Source"})
	if err != nil {
		t.Fatal(err)
	}
	dst, err := st.CreateWorkspace(ctx, model.Workspace{Slug: "dst", Name: "Dest"})
	if err != nil {
		t.Fatal(err)
	}
	tool, err := st.CreateTool(ctx, model.Tool{WorkspaceID: src.ID, Name: "t1", Kind: "sql", Content: "SELECT 1", SourceMode: "warehouse"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateEndpoint(ctx, model.Endpoint{WorkspaceID: src.ID, Slug: "ep1", Name: "ep1", ToolIDs: []string{tool.ID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateRelease(ctx, ReleaseInput{WorkspaceID: src.ID, Summary: "r1", Author: "tester"}); err != nil {
		t.Fatal(err)
	}
	rel, snap, err := st.GetCurrentRelease(ctx, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.RestoreRelease(ctx, dst.ID, model.Release{Version: rel.Version, Summary: "imported", Author: "importer"}, snap); err != nil {
		t.Fatalf("restore release: %v", err)
	}
	got, gotSnap, err := st.GetCurrentRelease(ctx, dst.ID)
	if err != nil {
		t.Fatalf("get restored release: %v", err)
	}
	if got.Version != rel.Version || got.Summary != "imported" || len(gotSnap.Endpoints) != 1 {
		t.Fatalf("unexpected restored release: %+v %+v", got, gotSnap)
	}
	// Same version in the same workspace must roll to a new version number.
	second, err := st.RestoreRelease(ctx, dst.ID, model.Release{Version: rel.Version, Summary: "again", Author: "importer"}, snap)
	if err != nil {
		t.Fatalf("restore duplicate version: %v", err)
	}
	if second.Version == rel.Version {
		t.Fatalf("duplicate version should be bumped, got %s", second.Version)
	}
}
