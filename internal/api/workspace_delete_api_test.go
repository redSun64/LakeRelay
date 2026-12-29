package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/redSun64/agent-data-studio/internal/model"
	"github.com/redSun64/agent-data-studio/internal/store"
)

func TestDeleteWorkspaceAPI(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	code, body := env.do(http.MethodPost, "/api/workspaces", map[string]any{"slug": "gone", "name": "Gone"}, "")
	if code != http.StatusCreated {
		t.Fatalf("create workspace expected 201, got %d: %s", code, string(body))
	}
	var ws model.Workspace
	if err := json.Unmarshal(body, &ws); err != nil {
		t.Fatal(err)
	}
	conn, err := env.st.CreateConnection(ctx, model.Connection{
		WorkspaceID: ws.ID, Name: "src", Kind: "postgres", Dialect: "postgres", Purpose: "direct",
		Host: "127.0.0.1", Port: 5432, Database: "erp", Schema: "public", Username: "ads",
	})
	if err != nil {
		t.Fatal(err)
	}
	tool, err := env.st.CreateTool(ctx, model.Tool{WorkspaceID: ws.ID, Name: "t1", Kind: "sql", ConnectionID: conn.ID, Content: "SELECT 1", SourceMode: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	chart, err := env.st.SaveChart(ctx, ws.ID, model.Chart{ToolID: tool.ID, Name: "c1", Kind: "bar", X: "a", Y: []string{"b"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.CreateEndpoint(ctx, model.Endpoint{WorkspaceID: ws.ID, Slug: "ep1", Name: "ep1", ToolIDs: []string{tool.ID}, AppIDs: []string{chart.ID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.CreateRelease(ctx, store.ReleaseInput{WorkspaceID: ws.ID, Summary: "r1", Author: "tester"}); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(env.dir, "workspaces", ws.ID, "assets")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "x.parquet"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, _ := env.do(http.MethodDelete, "/api/workspaces/default", nil, ""); code != http.StatusConflict {
		t.Fatalf("default workspace delete expected 409, got %d", code)
	}
	if code, b := env.do(http.MethodDelete, "/api/workspaces/"+ws.ID, nil, ""); code != http.StatusOK {
		t.Fatalf("delete workspace expected 200, got %d: %s", code, string(b))
	}
	if code, _ := env.do(http.MethodGet, "/api/workspaces/"+ws.ID, nil, ""); code != http.StatusNotFound {
		t.Fatalf("deleted workspace GET expected 404, got %d", code)
	}
	if _, err := os.Stat(filepath.Join(env.dir, "workspaces", ws.ID)); !os.IsNotExist(err) {
		t.Fatalf("workspace data dir still exists: %v", err)
	}
	if code, _ := env.do(http.MethodDelete, "/api/workspaces/"+ws.ID, nil, ""); code != http.StatusNotFound {
		t.Fatalf("deleting missing workspace expected 404, got %d", code)
	}
	if code, _ := env.do(http.MethodGet, "/api/workspaces/default", nil, ""); code != http.StatusOK {
		t.Fatalf("default workspace should remain, got %d", code)
	}
}
