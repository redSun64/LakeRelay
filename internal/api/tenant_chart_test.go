package api_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redSun64/LakeRelay/internal/model"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type tenantTransport struct{ token, tenant string }

func (tr tenantTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+tr.token)
	now := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(os.Getenv("ADS_MCP_IDENTITY_SECRET")))
	fmt.Fprintf(mac, "%d\nuser-1\n%s\n%s", now, tr.tenant, r.URL.EscapedPath())
	r.Header.Set("X-Tenant-Id", tr.tenant)
	r.Header.Set("X-Identity-Assertion", fmt.Sprintf("%d.user-1.%x", now, mac.Sum(nil)))
	return http.DefaultTransport.RoundTrip(r)
}
func TestTenantMCPChart(t *testing.T) {
	host := os.Getenv("ADS_TEST_MARIADB_HOST")
	if host == "" {
		t.Skip("requires disposable MariaDB")
	}
	t.Setenv("ADS_LOCAL_LOGIN", "0")
	t.Setenv("ADS_MCP_IDENTITY_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("ADS_FIXTURE_PASSWORD", "fixture")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", "root:fixture@tcp("+host+":3306)/fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.ExecContext(ctx, "CREATE TABLE chart_fixture (tenant_id INT, amount INT)"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP TABLE chart_fixture")
	if _, err = db.ExecContext(ctx, "INSERT INTO chart_fixture VALUES(1,12),(2,25)"); err != nil {
		t.Fatal(err)
	}
	e := newTestEnv(t)
	conn, err := e.st.CreateConnection(ctx, model.Connection{WorkspaceID: "default", Name: "fixture", Database: "fixture", Kind: "mysql", Purpose: "direct", Host: host, Port: 3306, Username: "root", SecretRef: "env:ADS_FIXTURE_PASSWORD", TenantPolicy: model.TenantPolicy{Enabled: true, DefaultColumn: "tenant_id"}})
	if err != nil {
		t.Fatal(err)
	}
	type obj = map[string]any
	post := func(path string, p obj) obj {
		code, b := e.do("POST", "/api/workspaces/default/"+path, p, "")
		if code >= 300 {
			t.Fatalf("%s %d %s", path, code, b)
		}
		return decodeMap(t, b)
	}
	query := "SELECT 'demo' AS label, amount FROM chart_fixture"
	tool := post("tools", obj{"name": "demo_chart", "sourceMode": "direct", "kind": "sql", "connectionId": conn.ID, "dialect": "mysql", "content": query, "params": []any{}})
	app := post("apps", obj{"name": "Totals", "toolId": tool["id"], "kind": "bar", "x": "label", "y": []string{"amount"}})
	source := post("tools", obj{"name": "metrics_source", "sourceMode": "direct", "kind": "sql", "connectionId": conn.ID, "dialect": "mysql", "content": query, "params": []any{}, "outputConfig": obj{"dynamicChart": true}})
	ep := post("endpoints", obj{"slug": "metrics", "prebuiltToolKeys": []string{conn.ID + "::mysql:list_tables", conn.ID + "::mysql:execute_sql"}, "authMode": "token", "toolIds": []any{tool["id"], source["id"]}, "appIds": []any{app["id"]}, "chartExport": true})
	token := post("endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "demo"})["token"].(string)
	secret := os.Getenv("ADS_MCP_IDENTITY_SECRET")
	t.Setenv("ADS_MCP_IDENTITY_SECRET", "")
	if status, _ := e.do("POST", "/api/workspaces/default/releases", obj{}, ""); status != 422 {
		t.Fatal("missing key", status)
	}
	t.Setenv("ADS_MCP_IDENTITY_SECRET", secret)
	post("releases", obj{"summary": "tenant test"})
	path := "/api/workspaces/default/endpoints/" + ep["id"].(string)
	if status, _ := e.do("PATCH", path, obj{"tenantMapping": obj{"mode": "fixed", "fixedTenant": "2"}}, ""); status != 200 {
		t.Fatal("patch", status)
	}
	// Draft change must not affect the active signed endpoint.
	for _, id := range []string{"1", "2", ""} {
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: e.srv.URL + "/mcp/default/metrics", HTTPClient: &http.Client{Transport: tenantTransport{token, id}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "demo_chart", Arguments: obj{}})
		dynamic, e2 := session.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chart", Arguments: obj{"tool": "metrics_source", "arguments": obj{}, "chart": obj{"kind": "bar", "x": "label", "y": []string{"amount"}}}})
		if e2 != nil || dynamic.IsError != (id == "") {
			t.Fatalf("dynamic %s %v %+v", id, e2, dynamic)
		}
		if id != "" {
			data, _ := json.Marshal(dynamic.StructuredContent)
			if !strings.Contains(string(data), `"rowCount":1`) || !strings.Contains(string(data), `"kind":"bar"`) || !strings.Contains(string(data), `"amount":`+map[string]string{"1": "12", "2": "25"}[id]) {
				t.Fatal(string(data))
			}
			for _, args := range []obj{
				{"database": "unknown", "sql": query},
				{"sql": "select * from outside.chart_fixture"},
				{"sql": query, "chart": obj{"kind": "bar", "x": "label", "y": []string{"absent"}}},
			} {
				denied, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "mysql_execute_sql", Arguments: args})
				if err == nil && !denied.IsError {
					t.Fatal("invalid query accepted", args)
				}
			}
			listed, e3 := session.CallTool(ctx, &mcp.CallToolParams{Name: "mysql_list_tables", Arguments: obj{}})
			if e3 != nil || listed.IsError {
				t.Fatal(e3, listed)
			}
		}
		session.Close()
		if err != nil {
			t.Fatal(err)
		}
		if id == "" {
			if !res.IsError {
				t.Fatal("missing tenant")
			}
			continue
		}
		data, _ := json.Marshal(res.StructuredContent)
		meta, _ := json.Marshal(res.Meta)
		want := map[string]string{"1": "12", "2": "25"}[id]
		if res.IsError || !strings.Contains(string(data), "\"amount\":"+want) || !strings.Contains(string(data), "\"rowCount\":1") || !strings.Contains(string(meta), query) || !strings.Contains(string(meta), "\"database\":\"fixture\"") || !strings.Contains(string(meta), "\"option\":") || !strings.Contains(string(meta), "\"type\":\"bar\"") {
			t.Fatalf("%s %s %+v", data, meta, res.Content)
		}
	}

	post("releases", obj{"summary": "fixed"})
	body := callMCPTool(t, e.srv.URL+"/mcp/default/metrics", token, "demo_chart", obj{})
	if !strings.Contains(body, "25") || strings.Contains(body, "amount\":12") {
		t.Fatal(body)
	}
	if _, err = db.ExecContext(ctx, "ALTER TABLE chart_fixture DROP COLUMN tenant_id"); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.do("POST", "/api/workspaces/default/releases", obj{}, ""); status != 422 {
		t.Fatal("missing column", status)
	}
}
