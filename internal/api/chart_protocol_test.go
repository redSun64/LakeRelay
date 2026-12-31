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
		"outputConfig": obj{"dynamicChart": true},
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
		"outputConfig": obj{"dynamicChart": true},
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

	// Only fixed and generator tools expose UI.
	code, listBody := mcpCall(t, e.srv.URL+"/mcp/default/flex", token, "", nil)
	if code != 200 || !strings.Contains(listBody, savedApp["id"].(string)) || !strings.Contains(listBody, "dynamic-generate_chart") {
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

	listRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var toolNames []string
	for _, tool := range listRes.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	if len(toolNames) != 3 || toolNames[0] != "generate_chart" || toolNames[1] != "flex_preset" || toolNames[2] != "flex_unbound" {
		t.Fatalf("expected generate_chart first with remaining tools in original order, got %v", toolNames)
	}

	// 1. Default preset tool call returns preset bar chart.
	res1, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flex_preset", Arguments: obj{}})
	if err != nil || res1.IsError {
		t.Fatalf("preset default call failed: err=%v res=%#v", err, res1)
	}
	b1, _ := json.Marshal(res1.StructuredContent)
	if !strings.Contains(string(b1), `"kind":"bar"`) || !strings.Contains(string(b1), `"fieldLabels":{"dept":"部门","total":"人数"}`) {
		t.Fatalf("expected preset bar + fieldLabels, got %s", b1)
	}

	// Fixed apps cannot become dynamic sources.
	res2, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chart", Arguments: obj{"tool": "flex_preset", "arguments": obj{}, "chart": obj{"kind": "pie", "x": "dept", "y": []string{"total"}}}})
	if err != nil || !res2.IsError {
		t.Fatal("fixed source accepted", err)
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
	if strings.Contains(string(b3), `"y":null`) || !strings.Contains(string(b3), `"y":[]`) {
		t.Fatalf("expected safe table fallback to normalize y as empty array, got %s", b3)
	}

	// 4. Unbound SQL tool returns data only.
	res4, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flex_unbound", Arguments: obj{}})
	if err != nil || res4.IsError {
		t.Fatalf("unbound default call failed: err=%v res=%#v", err, res4)
	}
	b4, _ := json.Marshal(res4.StructuredContent)
	if strings.Contains(string(b4), `"chart":`) {
		t.Fatal("unexpected chart")
	}
	res5, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "generate_chart", Arguments: obj{"tool": "flex_unbound", "arguments": obj{}, "chart": obj{"kind": "ring", "x": "team", "y": []string{"score"}}},
	})
	if err != nil || res5.IsError {
		t.Fatalf("unbound chart override failed: err=%v res=%#v", err, res5)
	}
	b5, _ := json.Marshal(res5.StructuredContent)
	if !strings.Contains(string(b5), `"kind":"ring"`) || strings.Contains(string(b5), `"y":null`) {
		t.Fatalf("expected ring chart without null y, got %s", b5)
	}

	// Older clients may send extra keys. Only the generator requires exact arguments.
	plain, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flex_unbound", Arguments: obj{"extra": "legacy"}})
	if err != nil || plain.IsError {
		t.Fatal("plain query rejected extra metadata", err)
	}
	for _, args := range []obj{
		{"tool": "flex_unbound", "arguments": obj{"extra": "legacy"}, "chart": obj{"kind": "table"}},
		{"tool": "flex_unbound", "arguments": obj{}, "chart": obj{"kind": "table", "unit": "kg"}},
	} {
		denied, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chart", Arguments: args})
		if err != nil || !denied.IsError {
			t.Fatal("unexpected generator input accepted", err)
		}
	}
	// 5. Invalid chart field returns tool error.
	res6, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "generate_chart", Arguments: obj{"tool": "flex_unbound", "arguments": obj{}, "chart": obj{"kind": "bar", "x": "team", "y": []string{"missing_col"}}},
	})
	if err != nil || !res6.IsError {
		t.Fatalf("expected tool error for missing field, got err=%v res=%#v", err, res6)
	}
}

func TestDynamicChartOutputConfigPolicy(t *testing.T) {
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

	// 1. POST create without outputConfig defaults dynamicChart=false.
	unboundDefault := do("POST", "tools", obj{
		"name":         "dc_default_off",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "SELECT '甲' AS team, 30 AS score",
		"params":       []any{},
	}, 201)
	if oc, ok := unboundDefault["outputConfig"].(obj); !ok || oc["dynamicChart"] != false {
		t.Fatalf("expected default dynamicChart=false, got %#v", unboundDefault["outputConfig"])
	}

	// 2. POST create with other outputConfig fields preserves them and defaults dynamicChart=false.
	boundOff := do("POST", "tools", obj{
		"name":         "dc_bound_off",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "SELECT 'A' AS dept, 12 AS total",
		"params":       []any{},
		"outputConfig": obj{"maxRows": 25, "includeStructured": true},
	}, 201)
	if oc, ok := boundOff["outputConfig"].(obj); !ok || oc["dynamicChart"] != false || oc["maxRows"] != float64(25) || oc["includeStructured"] != true {
		t.Fatalf("expected preserved outputConfig with dynamicChart=false, got %#v", boundOff["outputConfig"])
	}
	savedApp := do("POST", "apps", obj{
		"name":   "固定部门图",
		"toolId": boundOff["id"],
		"kind":   "bar",
		"x":      "dept",
		"y":      []string{"total"},
	}, 200)

	// 3. Tool with business param named "chart" keeps it when dynamicChart=false.
	paramChart := do("POST", "tools", obj{
		"name":         "dc_param_chart",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "SELECT :chart AS quarter, 10 AS total",
		"params":       []any{obj{"name": "chart", "type": "string", "required": true}},
	}, 201)

	// 4. POST create with explicit dynamicChart=true preserves it.
	legacyTool := do("POST", "tools", obj{
		"name":         "dc_legacy_missing",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "SELECT 'X' AS label, 7 AS total",
		"params":       []any{},
		"outputConfig": obj{"maxRows": 15, "dynamicChart": true},
	}, 201)
	if oc, ok := legacyTool["outputConfig"].(obj); !ok || oc["dynamicChart"] != true || oc["maxRows"] != float64(15) {
		t.Fatalf("expected explicit dynamicChart=true preserved, got %#v", legacyTool["outputConfig"])
	}

	// 5. Non-boolean dynamicChart is rejected.
	do("POST", "tools", obj{
		"name":         "dc_invalid_type",
		"sourceMode":   "warehouse",
		"kind":         "sql",
		"connectionId": "local-duckdb",
		"dialect":      "duckdb",
		"content":      "SELECT 1 AS n",
		"params":       []any{},
		"outputConfig": obj{"dynamicChart": "yes"},
	}, 422)

	ep := do("POST", "endpoints", obj{
		"slug":        "policy",
		"authMode":    "token",
		"toolIds":     []any{unboundDefault["id"], boundOff["id"], paramChart["id"], legacyTool["id"]},
		"appIds":      []any{savedApp["id"]},
		"chartExport": true,
	}, 201)
	token := do("POST", "endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "test"}, 201)["token"].(string)
	do("POST", "releases", obj{"summary": "Dynamic chart policy release"}, 201)

	// Simulate a legacy tool_version whose output_config_json predates dynamicChart.
	_, snap, err := e.st.GetCurrentRelease(context.Background(), "default")
	if err != nil {
		t.Fatal(err)
	}
	legacyTV := snap.ToolVersions[legacyTool["id"].(string)]
	if _, err := e.st.DB().Exec(`UPDATE tool_versions SET output_config_json = '{"maxRows":15}' WHERE id = ?`, legacyTV); err != nil {
		t.Fatal(err)
	}

	// Verify persisted tool_versions keep dynamicChart=false for new tools.
	tvOff, err := e.st.GetToolVersion(context.Background(), snap.ToolVersions[boundOff["id"].(string)])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tvOff.OutputConfig), `"dynamicChart":false`) || !strings.Contains(string(tvOff.OutputConfig), `"maxRows":25`) {
		t.Fatalf("expected persisted tool_version outputConfig, got %s", tvOff.OutputConfig)
	}

	ctx := context.Background()
	tr := &mcp.StreamableClientTransport{
		Endpoint: e.srv.URL + "/mcp/default/policy",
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

	listRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range listRes.Tools {
		byName[tool.Name] = tool
	}
	hasChartSchema := func(tool *mcp.Tool) (bool, string) {
		raw, _ := json.Marshal(tool.InputSchema)
		var sch struct {
			Properties map[string]struct {
				Type string `json:"type"`
			} `json:"properties"`
		}
		_ = json.Unmarshal(raw, &sch)
		p, ok := sch.Properties["chart"]
		return ok, p.Type
	}
	hasUI := func(tool *mcp.Tool) string {
		if tool.Meta == nil {
			return ""
		}
		ui, _ := tool.Meta["ui"].(map[string]any)
		uri, _ := ui["resourceUri"].(string)
		return uri
	}

	if hasUI(byName["dc_default_off"]) != "" {
		t.Fatalf("expected no dynamic UI for dc_default_off, got %s", hasUI(byName["dc_default_off"]))
	}
	if ok, _ := hasChartSchema(byName["dc_default_off"]); ok {
		t.Fatal("expected no chart schema for dc_default_off")
	}
	if !strings.Contains(hasUI(byName["dc_bound_off"]), savedApp["id"].(string)) {
		t.Fatalf("expected fixed App UI kept for dc_bound_off, got %s", hasUI(byName["dc_bound_off"]))
	}
	if ok, _ := hasChartSchema(byName["dc_bound_off"]); ok {
		t.Fatal("expected no chart override schema for dc_bound_off")
	}
	if hasUI(byName["dc_param_chart"]) != "" {
		t.Fatalf("expected no dynamic UI for dc_param_chart, got %s", hasUI(byName["dc_param_chart"]))
	}
	if ok, typ := hasChartSchema(byName["dc_param_chart"]); !ok || typ != "string" {
		t.Fatalf("expected business param chart (string) kept, got ok=%v type=%q", ok, typ)
	}
	if !strings.Contains(hasUI(byName["generate_chart"]), "dynamic-generate_chart") {
		t.Fatalf("expected legacy missing dynamicChart to keep dynamic UI, got %s", hasUI(byName["dc_legacy_missing"]))
	}
	if ok, typ := hasChartSchema(byName["generate_chart"]); !ok || typ != "object" {
		t.Fatalf("expected legacy missing dynamicChart to keep chart schema, got ok=%v type=%q", ok, typ)
	}

	// Unbound dynamicChart=false: no chart output, rejects chart override.
	r1, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "dc_default_off", Arguments: obj{}})
	if err != nil || r1.IsError {
		t.Fatalf("dc_default_off call failed: err=%v res=%#v", err, r1)
	}
	b1, _ := json.Marshal(r1.StructuredContent)
	if strings.Contains(string(b1), `"chart":`) || r1.Meta["chartExport"] != nil {
		t.Fatalf("expected no chart output/export meta for dc_default_off, got body=%s meta=%#v", b1, r1.Meta)
	}
	r1Override, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "dc_default_off", Arguments: obj{"chart": obj{"kind": "bar", "x": "team", "y": []string{"score"}}}})
	if err != nil || !r1Override.IsError {
		t.Fatalf("expected chart override rejected for dc_default_off, got err=%v res=%#v", err, r1Override)
	}

	// Fixed App bound dynamicChart=false: keeps fixed chart output, rejects chart override.
	r2, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "dc_bound_off", Arguments: obj{}})
	if err != nil || r2.IsError {
		t.Fatalf("dc_bound_off call failed: err=%v res=%#v", err, r2)
	}
	b2, _ := json.Marshal(r2.StructuredContent)
	if !strings.Contains(string(b2), `"kind":"bar"`) {
		t.Fatalf("expected fixed App bar chart output for dc_bound_off, got %s", b2)
	}
	r2Override, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "dc_bound_off", Arguments: obj{"chart": obj{"kind": "pie", "x": "dept", "y": []string{"total"}}}})
	if err != nil || !r2Override.IsError {
		t.Fatalf("expected chart override rejected for dc_bound_off, got err=%v res=%#v", err, r2Override)
	}

	// Business param named "chart" is passed through untouched.
	r3, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "dc_param_chart", Arguments: obj{"chart": "Q1"}})
	if err != nil || r3.IsError {
		t.Fatalf("dc_param_chart call failed: err=%v res=%#v", err, r3)
	}
	b3, _ := json.Marshal(r3.StructuredContent)
	if !strings.Contains(string(b3), `"quarter":"Q1"`) || strings.Contains(string(b3), `"chart":`) {
		t.Fatalf("expected business param chart passed through without dynamic chart output, got %s", b3)
	}

	// Legacy tool_version missing dynamicChart preserves dynamic chart behavior.
	r4, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chart", Arguments: obj{"tool": "dc_legacy_missing", "arguments": obj{}, "chart": obj{"kind": "bar", "x": "label", "y": []string{"total"}}}})
	if err != nil || r4.IsError {
		t.Fatalf("dc_legacy_missing override failed: err=%v res=%#v", err, r4)
	}
	b4, _ := json.Marshal(r4.StructuredContent)
	if !strings.Contains(string(b4), `"kind":"bar"`) {
		t.Fatalf("expected legacy bar chart output, got %s", b4)
	}
}
