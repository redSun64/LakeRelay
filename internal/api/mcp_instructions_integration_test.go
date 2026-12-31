package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func mcpRawInitialize(t *testing.T, url, token string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-11-25",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "ads-test-client", "version": "1.0.0"},
		},
	})
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize %s: %d %s", url, resp.StatusCode, data)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode initialize: %v %s", err, data)
	}
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("initialize missing result: %s", data)
	}
	return result
}

func connectTestMCP(t *testing.T, endpoint, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "ads-test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: &http.Client{Transport: &bearerHTTP{token: token}},
	}, nil)
	if err != nil {
		t.Fatalf("mcp connect %s: %v", endpoint, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func toolStructured(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode structured content: %v %s", err, raw)
	}
	return out
}

func toolTextContent(res *mcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func newAdminEnv(t *testing.T) (*testEnv, func(method, path string, p map[string]any, want int) map[string]any) {
	t.Helper()
	t.Setenv("ADS_LOCAL_LOGIN", "1")
	t.Setenv("ADS_ADMIN_USERNAME", "admin")
	t.Setenv("ADS_ADMIN_PASSWORD", "TestPass1234!")
	e := newTestEnv(t)
	cookie := loginTestAdmin(t, e, "admin", "TestPass1234!")
	do := func(method, path string, p map[string]any, want int) map[string]any {
		t.Helper()
		code, b := doWithCookie(t, e.client, method, e.srv.URL+"/api/workspaces/default/"+path, cookie, p)
		if code != want {
			t.Fatalf("%s %d %s", path, code, b)
		}
		return decodeMap(t, b)
	}
	return e, do
}

func TestMCPInitializeInstructionsByCapability(t *testing.T) {
	e, do := newAdminEnv(t)
	type obj = map[string]any

	chartTool := do("POST", "tools", obj{
		"name": "chart_query", "sourceMode": "warehouse", "kind": "sql", "connectionId": "local-duckdb", "dialect": "duckdb",
		"content": "SELECT 'high' AS level, 2 AS cnt", "params": []any{}, "outputConfig": obj{"dynamicChart": true, "displayName": "统计查询"},
	}, 201)
	plainTool := do("POST", "tools", obj{
		"name": "plain_query", "sourceMode": "warehouse", "kind": "sql", "connectionId": "local-duckdb", "dialect": "duckdb",
		"content": "SELECT 'ok' AS status", "params": []any{}, "outputConfig": obj{"dynamicChart": false},
	}, 201)
	secretTool := do("POST", "tools", obj{
		"name": "secret_other_endpoint_query", "sourceMode": "warehouse", "kind": "sql", "connectionId": "local-duckdb", "dialect": "duckdb",
		"content": "SELECT 'secret' AS value", "params": []any{}, "outputConfig": obj{"dynamicChart": true, "displayName": "统计查询"},
	}, 201)

	chartEp := do("POST", "endpoints", obj{"slug": "chart-ep", "authMode": "token", "toolIds": []any{chartTool["id"]}}, 201)
	plainEp := do("POST", "endpoints", obj{"slug": "plain-ep", "authMode": "token", "toolIds": []any{plainTool["id"]}}, 201)
	do("POST", "endpoints", obj{"slug": "secret-ep", "authMode": "token", "toolIds": []any{secretTool["id"]}}, 201)
	emptyEp := do("POST", "endpoints", obj{"slug": "empty-ep", "authMode": "token"}, 201)
	chartToken := do("POST", "endpoints/"+chartEp["id"].(string)+"/tokens", obj{"label": "chart"}, 201)["token"].(string)
	plainToken := do("POST", "endpoints/"+plainEp["id"].(string)+"/tokens", obj{"label": "plain"}, 201)["token"].(string)
	emptyToken := do("POST", "endpoints/"+emptyEp["id"].(string)+"/tokens", obj{"label": "empty"}, 201)["token"].(string)
	controlKey := do("POST", "api-keys", obj{"label": "control", "scopes": []any{"catalog:read"}}, 201)["token"].(string)
	do("POST", "releases", obj{"summary": "instructions"}, 201)

	chartInit := mcpRawInitialize(t, e.srv.URL+"/mcp/default/chart-ep", chartToken)
	chartInstr, ok := chartInit["instructions"].(string)
	if !ok || chartInstr == "" {
		t.Fatalf("chart endpoint missing instructions: %v", chartInit)
	}
	for _, want := range []string{"chart", "Markdown", "降级", "筛选条件", "统计口径", "必须优先调用 generate_chart", "```chart", "view=stats", "search_tools"} {
		if !strings.Contains(chartInstr, want) {
			t.Fatalf("chart endpoint instructions missing %q: %s", want, chartInstr)
		}
	}
	// Instructions describe capabilities only; no tool names (authorized or not) may leak.
	for _, forbidden := range []string{"chart_query", "plain_query", "secret_other_endpoint_query", "mysql_execute_sql", "postgres_execute_sql", "get_guide"} {
		if strings.Contains(chartInstr, forbidden) {
			t.Fatalf("chart endpoint instructions leaked %q: %s", forbidden, chartInstr)
		}
	}
	chartInitAgain := mcpRawInitialize(t, e.srv.URL+"/mcp/default/chart-ep", chartToken)
	if got, _ := chartInitAgain["instructions"].(string); got != chartInstr {
		t.Fatalf("initialize instructions should be deterministic: %q != %q", got, chartInstr)
	}

	plainInit := mcpRawInitialize(t, e.srv.URL+"/mcp/default/plain-ep", plainToken)
	plainInstr, ok := plainInit["instructions"].(string)
	if !ok || plainInstr == "" {
		t.Fatalf("plain endpoint missing instructions: %v", plainInit)
	}
	if strings.Contains(strings.ToLower(plainInstr), "chart") {
		t.Fatalf("plain endpoint must not advertise chart: %s", plainInstr)
	}
	for _, forbidden := range []string{"chart_query", "plain_query", "secret_other_endpoint_query", "get_guide"} {
		if strings.Contains(plainInstr, forbidden) {
			t.Fatalf("plain endpoint instructions leaked %q: %s", forbidden, plainInstr)
		}
	}

	emptyInit := mcpRawInitialize(t, e.srv.URL+"/mcp/default/empty-ep", emptyToken)
	if v, ok := emptyInit["instructions"]; ok {
		t.Fatalf("endpoint without tools must not emit instructions key: %v", v)
	}

	ctx := context.Background()
	chartSession := connectTestMCP(t, e.srv.URL+"/mcp/default/chart-ep", chartToken)
	if initRes := chartSession.InitializeResult(); initRes == nil || initRes.Instructions != chartInstr {
		t.Fatalf("SDK initialize instructions mismatch: %#v", initRes)
	}
	list, err := chartSession.ListTools(ctx, nil)
	if err == nil {
		for _, tool := range list.Tools {
			if tool.Name == "chart_query" && (tool.Meta["ui"] != nil || tool.Title != "统计查询") {
				t.Fatal("unexpected plain tool metadata")
			}
		}
	}
	for _, name := range []string{"secret_other_endpoint_query", "plain_query", "generate_chart"} {
		denied, e := chartSession.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chart", Arguments: obj{"tool": name, "arguments": obj{}, "chart": obj{"kind": "table"}}})
		if e != nil || !denied.IsError {
			t.Fatal("source not rejected", e)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tl := range list.Tools {
		names[tl.Name] = true
	}
	if !names["generate_chart"] || !names["chart_query"] || names["plain_query"] || names["secret_other_endpoint_query"] || names["get_guide"] {
		t.Fatalf("chart endpoint tool exposure mismatch: %v", names)
	}

	if code, _ := mcpCall(t, e.srv.URL+"/mcp/default/chart-ep", plainToken, "", nil); code != http.StatusForbidden {
		t.Fatalf("cross-endpoint token should be forbidden, got %d", code)
	}
	if code, _ := mcpCall(t, e.srv.URL+"/mcp/default/plain-ep", chartToken, "", nil); code != http.StatusForbidden {
		t.Fatalf("cross-endpoint token should be forbidden, got %d", code)
	}

	// Publishing a narrower ACL must invalidate discovery even on a connected client.
	do("PATCH", "endpoints/"+chartEp["id"].(string), obj{"slug": "chart-ep", "authMode": "token", "toolIds": []any{plainTool["id"]}}, 200)
	do("POST", "releases", obj{"summary": "revoke source"}, 201)
	after, e2 := chartSession.ListTools(ctx, nil)
	if e2 != nil || len(after.Tools) != 1 || after.Tools[0].Name != "plain_query" || after.Tools[0].Meta["ui"] != nil {
		t.Fatal("stale chart after revocation", e2)
	}
	revoked, e3 := chartSession.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chart", Arguments: obj{"tool": "chart_query", "arguments": obj{}, "chart": obj{"kind": "table"}}})
	if e3 == nil && !revoked.IsError {
		t.Fatal("revoked chart still callable")
	}
	ctrlInit := mcpRawInitialize(t, e.srv.URL+"/control-mcp/default", controlKey)
	if v, ok := ctrlInit["instructions"]; ok {
		t.Fatalf("control MCP must not emit instructions key: %v", v)
	}
	ctrlSession := connectTestMCP(t, e.srv.URL+"/control-mcp/default", controlKey)
	if initRes := ctrlSession.InitializeResult(); initRes == nil || initRes.Instructions != "" {
		t.Fatalf("control MCP initialize instructions should be empty: %#v", initRes)
	}
	ctrlTools, err := ctrlSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	foundGuide := false
	for _, tl := range ctrlTools.Tools {
		if tl.Name == "get_guide" {
			foundGuide = true
		}
	}
	if !foundGuide {
		t.Fatal("control MCP get_guide should remain unchanged")
	}
}

func TestMCPChartTwoRoundSyntheticRiskFlow(t *testing.T) {
	e, do := newAdminEnv(t)
	type obj = map[string]any

	const synthetic = `SELECT 1 AS id, 'high' AS level, 120 AS amount, 'open' AS status
UNION ALL SELECT 2, 'medium', 80, 'open'
UNION ALL SELECT 3, 'high', 60, 'closed'
UNION ALL SELECT 4, 'low', 20, 'open'
UNION ALL SELECT 5, 'medium', 40, 'open'`
	statusParam := []any{obj{"name": "status", "type": "string", "required": true, "description": "风险状态"}}
	riskQuery := do("POST", "tools", obj{
		"name": "risk_query", "sourceMode": "warehouse", "kind": "sql", "connectionId": "local-duckdb", "dialect": "duckdb",
		"content":      "SELECT id, level, amount FROM (" + synthetic + ") AS t WHERE status = :status ORDER BY id",
		"params":       statusParam,
		"outputConfig": obj{"dynamicChart": false},
	}, 201)
	riskByLevel := do("POST", "tools", obj{
		"name": "risk_by_level", "sourceMode": "warehouse", "kind": "sql", "connectionId": "local-duckdb", "dialect": "duckdb",
		"content":      "SELECT level, COUNT(*) AS cnt, SUM(amount) AS total FROM (" + synthetic + ") AS t WHERE status = :status GROUP BY level ORDER BY level",
		"params":       statusParam,
		"outputConfig": obj{"dynamicChart": true, "displayName": "统计查询"},
	}, 201)

	ep := do("POST", "endpoints", obj{
		"slug": "risk-ep", "authMode": "token", "toolIds": []any{riskQuery["id"], riskByLevel["id"]}, "chartExport": true,
	}, 201)
	token := do("POST", "endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "risk"}, 201)["token"].(string)
	do("POST", "releases", obj{"summary": "synthetic risk flow"}, 201)

	session := connectTestMCP(t, e.srv.URL+"/mcp/default/risk-ep", token)
	ctx := context.Background()
	if initRes := session.InitializeResult(); initRes == nil || !strings.Contains(initRes.Instructions, "chart") {
		t.Fatalf("risk endpoint should advertise chart capability: %#v", initRes)
	}

	// Round 1: risk query preserves the caller's status filter.
	res1, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "risk_query", Arguments: obj{"status": "open"}})
	if err != nil || res1.IsError {
		t.Fatalf("round 1 risk_query failed: err=%v res=%#v", err, res1)
	}
	body1 := toolStructured(t, res1)
	if body1["rowCount"] != float64(4) {
		t.Fatalf("round 1 rowCount mismatch: %v", body1)
	}
	rows1, _ := body1["rows"].([]any)
	if len(rows1) != 4 {
		t.Fatalf("round 1 rows mismatch: %v", rows1)
	}
	for _, row := range rows1 {
		m, _ := row.(map[string]any)
		if m["status"] == "closed" || (m["level"] == "high" && m["amount"] == float64(60)) {
			t.Fatalf("round 1 did not preserve status filter: %v", m)
		}
	}

	// Round 2: follow-up asks for a pie chart by level and keeps the same filter.
	res2, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "generate_chart",
		Arguments: obj{"tool": "risk_by_level", "arguments": obj{"status": "open"},
			"chart": obj{"kind": "pie", "title": "各等级风险数量", "x": "level", "y": []string{"cnt"}},
		},
	})
	if err != nil || res2.IsError {
		t.Fatalf("round 2 risk_by_level failed: err=%v res=%#v", err, res2)
	}
	body2 := toolStructured(t, res2)
	chart, _ := body2["chart"].(map[string]any)
	if chart["kind"] != "pie" || chart["x"] != "level" || chart["name"] != "各等级风险数量" {
		t.Fatalf("round 2 chart mismatch: %v", chart)
	}
	y, _ := chart["y"].([]any)
	if len(y) != 1 || y[0] != "cnt" {
		t.Fatalf("round 2 chart y mismatch: %v", chart)
	}
	if !strings.Contains(toolTextContent(res2), `"kind":"pie"`) {
		t.Fatalf("round 2 text content missing chart: %s", toolTextContent(res2))
	}
	rows2, _ := body2["rows"].([]any)
	got := map[string][2]float64{}
	for _, row := range rows2 {
		m, _ := row.(map[string]any)
		level, _ := m["level"].(string)
		cnt, _ := m["cnt"].(float64)
		total, _ := m["total"].(float64)
		got[level] = [2]float64{cnt, total}
	}
	want := map[string][2]float64{"high": {1, 120}, "medium": {2, 120}, "low": {1, 20}}
	for level, w := range want {
		if got[level] != w {
			t.Fatalf("round 2 aggregate mismatch for %s: got %v want %v (all=%v)", level, got[level], w, got)
		}
	}

	// Plain queries carry no chart or export.
	res3, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "risk_by_level", Arguments: obj{"status": "open"}})
	if err != nil || res3.IsError {
		t.Fatalf("fallback query failed: err=%v res=%#v", err, res3)
	}
	chart3, _ := toolStructured(t, res3)["chart"].(map[string]any)
	if chart3 != nil || res3.Meta["chartExport"] != nil {
		t.Fatalf("unexpected chart, got %v", chart3)
	}

	// Invalid chart field must be rejected instead of silently rendering.
	res4, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "generate_chart",
		Arguments: obj{"tool": "risk_by_level", "arguments": obj{"status": "open"}, "chart": obj{"kind": "pie", "x": "level", "y": []string{"missing_col"}}},
	})
	if err != nil || !res4.IsError {
		t.Fatalf("expected tool error for invalid chart field, err=%v res=%#v", err, res4)
	}
}
