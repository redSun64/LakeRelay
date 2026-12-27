package api_test

import (
	"context"
	"strings"
	"testing"
)

func TestPublishedApp(t *testing.T) {
	e := newTestEnv(t)
	type obj = map[string]any
	do := func(method, path string, p obj, want int) obj {
		t.Helper()
		code, b := e.do(method, "/api/workspaces/default/"+path, p, "")
		if code != want {
			t.Fatalf("%s %d %s", path, code, b)
		}
		return decodeMap(t, b)
	}
	tool := do("POST", "tools", obj{"name": "app_test", "sourceMode": "warehouse", "kind": "sql", "connectionId": "local-duckdb", "dialect": "duckdb", "content": "SELECT 'A' as month, 2 as total", "params": []any{}}, 201)
	app := obj{"name": "Trend", "toolId": tool["id"], "kind": "line", "x": "month", "y": []string{"total"}}
	saved := do("POST", "apps", app, 200)
	id := saved["id"].(string)
	other, err := e.st.Charts(context.Background(), "other")
	if err != nil || len(other) > 0 {
		t.Fatal(other, err)
	}
	ep := obj{"slug": "metrics", "authMode": "none", "toolIds": []any{tool["id"]}, "appIds": []string{id, id}}
	do("POST", "endpoints", ep, 422)
	ep["appIds"] = []string{id}
	do("POST", "endpoints", ep, 201)
	do("POST", "releases", obj{"summary": "Chart"}, 201)
	saved["name"] = "Edited"
	do("POST", "apps", saved, 200)
	do("POST", "apps", saved, 409)
	do("DELETE", "apps/"+id, nil, 409)
	code, body := mcpCall(t, e.srv.URL+"/mcp/default/metrics", "", "", nil)
	if code != 200 || !strings.Contains(body, "resourceUri") || !strings.Contains(body, id) {
		t.Fatalf("metadata %d %s", code, body)
	}
	_, snapshot, err := e.st.GetCurrentRelease(context.Background(), "default")
	if err != nil || snapshot.Endpoints[0].Apps[tool["id"].(string)].Name != "Trend" {
		t.Fatal("draft affected snapshot", err)
	}
}
