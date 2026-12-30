package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCuratedToolFlexibleChartProtocol(t *testing.T) {
	t.Setenv("ADS_LOCAL_LOGIN", "1")
	t.Setenv("ADS_ADMIN_USERNAME", "admin")
	t.Setenv("ADS_ADMIN_PASSWORD", "TestPass1234!")
	e := newTestEnv(t)
	cookie := loginTestAdmin(t, e, "admin", "TestPass1234!")
	type obj = map[string]any
	do := func(method, path string, p obj, want int) obj {
		t.Helper()
		code, b := doWithCookie(t, e.client, method, e.srv.URL+"/api/workspaces/default/"+path, cookie, p)
		if code != want {
			t.Fatalf("%s %d %s", path, code, b)
		}
		return decodeMap(t, b)
	}

	// Tool 1: preset-bound curated SQL tool supporting multiple branches.
	presetTool := do("POST", "tools", obj{
		"name":         "flex_preset",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "{{if .alt}}SELECT 'X' AS label, 9 AS hits{{else}}SELECT 'A' AS dept, 12 AS total UNION ALL SELECT 'B' AS dept, 8 AS total{{end}}",
		"params":       []any{obj{"name": "alt", "type": "boolean", "required": false}},
	}, 201)
	savedApp := do("POST", "apps", obj{
		"name":        "部门人数",
		"toolId":      presetTool["id"],
		"kind":        "bar",
		"x":           "dept",
		"y":           []string{"total"},
		"unit":        "人",
		"fieldLabels": map[string]string{"dept": "部门", "total": "人数"},
	}, 200)

	// Tool 2: unbound curated SQL tool (no mcp_apps preset created).
	unboundTool := do("POST", "tools", obj{
		"name":         "flex_unbound",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "SELECT '甲' AS team, 30 AS score UNION ALL SELECT '乙' AS team, 20 AS score",
		"params":       []any{},
	}, 201)

	ep := do("POST", "endpoints", obj{
		"slug":        "flex",
		"authMode":    "token",
		"toolIds":     []any{presetTool["id"], unboundTool["id"]},
		"appIds":      []any{savedApp["id"]},
		"chartExport": true,
	}, 201)
	token := do("POST", "endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "test"}, 201)["token"].(string)
	do("POST", "releases", obj{"summary": "Flexible chart release"}, 201)

	// Verify both preset-bound and unbound SQL tools expose resourceUri + chart schema.
	code, listBody := mcpCall(t, e.srv.URL+"/mcp/default/flex", token, "", nil)
	if code != 200 || !strings.Contains(listBody, savedApp["id"].(string)) || !strings.Contains(listBody, "dynamic-"+unboundTool["id"].(string)) {
		t.Fatalf("unexpected tools/list: %d %s", code, listBody)
	}

	// Connect with MCP SDK client to inspect structuredContent cleanly.
	ctx := context.Background()
	tr := &mcp.StreamableClientTransport{
		Endpoint: e.srv.URL + "/mcp/default/flex",
		HTTPClient: &http.Client{
			Transport: &bearerHTTP{token: token},
		},
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	// 1. Default preset tool call returns preset bar chart.
	res1, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flex_preset", Arguments: obj{}})
	if err != nil || res1.IsError {
		t.Fatalf("preset default call failed: err=%v res=%#v", err, res1)
	}
	b1, _ := json.Marshal(res1.StructuredContent)
	if !strings.Contains(string(b1), `"kind":"bar"`) || !strings.Contains(string(b1), `"fieldLabels":{"dept":"部门","total":"人数"}`) {
		t.Fatalf("expected preset bar + fieldLabels, got %s", b1)
	}

	// 2. Preset tool with chart override switches to pie and keeps preset fieldLabels + unit.
	res2, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flex_preset",
		Arguments: obj{"chart": obj{"kind": "pie", "x": "dept", "y": []string{"total"}}},
	})
	if err != nil || res2.IsError {
		t.Fatalf("preset override call failed: err=%v res=%#v", err, res2)
	}
	b2, _ := json.Marshal(res2.StructuredContent)
	if !strings.Contains(string(b2), `"kind":"pie"`) || !strings.Contains(string(b2), `"unit":"人"`) {
		t.Fatalf("expected overridden pie + preset unit, got %s", b2)
	}

	// 3. Preset tool with mismatched branch columns falls back to table safely.
	res3, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flex_preset",
		Arguments: obj{"alt": true},
	})
	if err != nil || res3.IsError {
		t.Fatalf("mismatched branch failed: err=%v res=%#v", err, res3)
	}
	b3, _ := json.Marshal(res3.StructuredContent)
	if !strings.Contains(string(b3), `"kind":"table"`) || !strings.Contains(string(b3), `"hits":9`) {
		t.Fatalf("expected safe table fallback, got %s", b3)
	}

	// 4. Unbound SQL tool defaults to table and supports explicit chart override.
	res4, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flex_unbound", Arguments: obj{}})
	if err != nil || res4.IsError {
		t.Fatalf("unbound default call failed: err=%v res=%#v", err, res4)
	}
	b4, _ := json.Marshal(res4.StructuredContent)
	if !strings.Contains(string(b4), `"kind":"table"`) {
		t.Fatalf("expected table for unbound default, got %s", b4)
	}

	res5, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flex_unbound",
		Arguments: obj{"chart": obj{"kind": "ring", "x": "team", "y": []string{"score"}}},
	})
	if err != nil || res5.IsError {
		t.Fatalf("unbound chart override failed: err=%v res=%#v", err, res5)
	}
	b5, _ := json.Marshal(res5.StructuredContent)
	if !strings.Contains(string(b5), `"kind":"ring"`) {
		t.Fatalf("expected ring chart, got %s", b5)
	}

	// 5. Invalid chart field returns tool error.
	res6, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "flex_unbound",
		Arguments: obj{"chart": obj{"kind": "bar", "x": "team", "y": []string{"missing_col"}}},
	})
	if err != nil || !res6.IsError {
		t.Fatalf("expected tool error for missing field, got err=%v res=%#v", err, res6)
	}
}
