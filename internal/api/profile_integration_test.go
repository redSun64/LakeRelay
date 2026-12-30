package api_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

func TestProfileAndToolScope(t *testing.T) {
	host := os.Getenv("ADS_TEST_MARIADB_HOST")
	if host == "" {
		t.Skip("requires disposable MariaDB")
	}
	t.Setenv("ADS_LOCAL_LOGIN", "0")
	ctx := context.Background()
	db, err := sql.Open("mysql", "root:fixture@tcp("+host+":3306)/fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE DATABASE profile_peer"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP DATABASE profile_peer")
	if _, err = db.Exec("CREATE TABLE profile_peer.metrics (tenant_id INT, amount INT)"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO profile_peer.metrics VALUES(1,12),(2,25)"); err != nil {
		t.Fatal(err)
	}
	e := newTestEnv(t)
	type obj = map[string]any
	path := "/api/workspaces/default/"
	post := func(route string, p obj) obj {
		code, b := e.do("POST", path+route, p, "")
		if code >= 300 {
			t.Fatalf("%s %d %s", route, code, b)
		}
		return decodeMap(t, b)
	}
	c, err := e.st.CreateConnection(ctx, model.Connection{WorkspaceID: "default", Name: "original", Host: host, Port: 3306, Database: "fixture", Kind: "mysql", Purpose: "direct", Username: "root", TenantPolicy: model.TenantPolicy{Enabled: true, DefaultColumn: "tenant_id"}})
	if err != nil {
		t.Fatal(err)
	}
	req := obj{"connection": obj{"id": c.ID, "name": "shared", "host": host, "username": "root", "password": "fixture", "port": 3306}, "members": obj{c.ID: c.Revision}, "databases": []string{"profile_peer"}}
	post("connection-profiles/discover", req)
	post("connection-profiles/save", req)
	rows, err := e.st.ListConnections(ctx, "default")
	if err != nil || len(rows) != 2 {
		t.Fatal(err, len(rows))
	}
	var peer model.Connection
	for _, x := range rows {
		if x.ID != c.ID {
			peer = x
		}
	}
	main, err := e.st.GetConnection(ctx, "default", c.ID)
	if err != nil || main.ProfileID == "" || main.ProfileID != peer.ProfileID || !main.HasPassword || !peer.HasPassword || !main.TenantPolicy.Enabled || len(peer.Tables) != 1 {
		t.Fatal("lost existing ID, policy, credentials or table metadata", err)
	}
	if code, _ := e.do("POST", path+"connection-profiles/save", req, ""); code < 400 {
		t.Fatal("stale profile overwrite")
	}
	if _, err = e.st.UpdateConnection(ctx, peer); err != nil {
		t.Fatal(err)
	}
	fresh, err := e.st.GetConnection(ctx, "default", peer.ID)
	if err != nil || !fresh.HasPassword || fresh.ProfileID != main.ProfileID {
		t.Fatal("shared password lost after database edit")
	}
	query := obj{"name": "summary", "kind": "sql", "sourceMode": "direct", "connectionId": main.ID, "content": "SELECT amount FROM profile_peer.metrics", "params": []any{}}
	if code, _ := e.do("POST", path+"tools", query, ""); code != 422 {
		t.Fatal("missing grant", code)
	}
	query["databaseGrants"] = obj{"profile_peer": peer.ID}
	tool := post("tools", query)
	ep := post("endpoints", obj{"slug": "profile", "toolIds": []any{tool["id"]}, "authMode": "token", "tenantMapping": obj{"mode": "fixed", "fixedTenant": "2"}})
	token := post("endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "test"})["token"].(string)
	post("releases", obj{})
	result := callMCPTool(t, e.srv.URL+"/mcp/default/profile", token, "summary", obj{})
	if !strings.Contains(result, "25") || strings.Contains(result, "amount\":12") {
		t.Fatal(result)
	}
}
func TestPGPrebuilt(t *testing.T) {
	dsn := os.Getenv("ADS_TEST_PROFILE_PG")
	if dsn == "" {
		t.Skip("requires disposable postgres")
	}
	pgCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.OpenConfigured("postgres", "", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE SCHEMA metrics; CREATE TABLE metrics.points (label TEXT, amount INTEGER); INSERT INTO metrics.points VALUES ('demo',99)"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADS_LOCAL_LOGIN", "0")
	t.Setenv("ADS_FIXTURE_PASSWORD", "fixture")
	e := newTestEnv(t)
	conn := model.Connection{WorkspaceID: "default", Name: "PG", Database: "fixture", Kind: "postgres", Schema: "metrics", Purpose: "direct", Host: pgCfg.Host, Port: int(pgCfg.Port), Username: pgCfg.User, SSLMode: "disable", SecretRef: "env:ADS_FIXTURE_PASSWORD"}
	if _, err = st.CreateConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if _, err = st.ListConnections(ctx, "default"); err != nil {
		t.Fatal(err)
	}
	c, err := e.st.CreateConnection(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	type obj = map[string]any
	post := func(route string, p obj) obj {
		code, b := e.do("POST", "/api/workspaces/default/"+route, p, "")
		if code >= 300 {
			t.Fatal(code, string(b))
		}
		return decodeMap(t, b)
	}
	ep := post("endpoints", obj{"slug": "pg", "authMode": "token", "prebuiltToolKeys": []string{c.ID + "::postgres:execute_sql", c.ID + "::postgres:list_tables"}})
	token := post("endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "pg"})["token"].(string)
	post("releases", obj{})
	for name, args := range map[string]obj{"postgres_list_tables": {}, "postgres_execute_sql": {"sql": "select label,sum(amount) as total from points group by label", "chart": obj{"kind": "line", "x": "label", "y": []string{"total"}}}} {
		result := callMCPTool(t, e.srv.URL+"/mcp/default/pg", token, name, args)
		if name == "postgres_list_tables" && !strings.Contains(result, "points") || name == "postgres_execute_sql" && (!strings.Contains(result, "99") || !strings.Contains(result, "line")) {
			t.Fatal(result)
		}
	}
}

func TestPGProfileMultiDBAndManualFallback(t *testing.T) {
	dsn := os.Getenv("ADS_TEST_PROFILE_PG")
	if dsn == "" {
		t.Skip("requires disposable postgres")
	}
	pgCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE DATABASE pg_alpha"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP DATABASE pg_alpha")
	if _, err = db.Exec("CREATE DATABASE pg_beta"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP DATABASE pg_beta")

	dbAlpha, err := sql.Open("pgx", strings.Replace(dsn, "/fixture", "/pg_alpha", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer dbAlpha.Close()
	if _, err = dbAlpha.Exec("CREATE TABLE orders (region TEXT, amount INT); INSERT INTO orders VALUES ('north', 42)"); err != nil {
		t.Fatal(err)
	}

	dbBeta, err := sql.Open("pgx", strings.Replace(dsn, "/fixture", "/pg_beta", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer dbBeta.Close()
	if _, err = dbBeta.Exec("CREATE SCHEMA analytics; CREATE TABLE analytics.events (kind TEXT, hits INT); INSERT INTO analytics.events VALUES ('click', 7)"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ADS_LOCAL_LOGIN", "0")
	t.Setenv("ADS_FIXTURE_PASSWORD", "fixture")
	e := newTestEnv(t)
	ctx := context.Background()
	type obj = map[string]any
	path := "/api/workspaces/default/"
	post := func(route string, p obj) obj {
		code, b := e.do("POST", path+route, p, "")
		if code >= 300 {
			t.Fatalf("%s %d %s", route, code, b)
		}
		return decodeMap(t, b)
	}

	disc := post("connection-profiles/discover", obj{
		"connection": obj{"name": "pg-inst", "kind": "postgres", "host": pgCfg.Host, "port": pgCfg.Port, "username": pgCfg.User, "secretRef": "env:ADS_FIXTURE_PASSWORD", "sslMode": "disable"},
	})
	discJSON := strings.Join(func() []string {
		raw, _ := disc["databases"].([]any)
		out := make([]string, 0, len(raw))
		for _, v := range raw {
			out = append(out, v.(string))
		}
		return out
	}(), ",")
	if !strings.Contains(discJSON, "pg_alpha") || !strings.Contains(discJSON, "pg_beta") {
		t.Fatalf("expected pg_alpha & pg_beta in discovered databases: %s", discJSON)
	}

	post("connection-profiles/save", obj{
		"connection": obj{"name": "pg-inst", "kind": "postgres", "host": pgCfg.Host, "port": pgCfg.Port, "username": pgCfg.User, "secretRef": "env:ADS_FIXTURE_PASSWORD", "sslMode": "disable"},
		"members":    obj{},
		"databases":  []string{"pg_alpha"},
		"manualDatabases": []string{
			"pg_beta",
		},
		"schemas": obj{"pg_beta": "analytics"},
	})
	conns, err := e.st.ListConnections(ctx, "default")
	if err != nil || len(conns) != 2 {
		t.Fatalf("expected 2 connections in pg profile, got %d (%v)", len(conns), err)
	}
	var alphaConn, betaConn model.Connection
	for _, c := range conns {
		if c.Database == "pg_alpha" {
			alphaConn = c
		} else if c.Database == "pg_beta" {
			betaConn = c
		}
	}
	if alphaConn.ProfileID == "" || alphaConn.ProfileID != betaConn.ProfileID || betaConn.Schema != "analytics" || len(betaConn.Tables) != 1 || alphaConn.TenantPolicy.Enabled {
		t.Fatalf("unexpected pg profile state: alpha=%+v beta=%+v", alphaConn, betaConn)
	}

	ep := post("endpoints", obj{
		"slug":     "pg-multi",
		"authMode": "token",
		"prebuiltToolKeys": []string{
			alphaConn.ID + "::postgres:execute_sql",
			betaConn.ID + "::postgres:execute_sql",
			alphaConn.ID + "::postgres:list_tables",
			betaConn.ID + "::postgres:list_tables",
		},
	})
	token := post("endpoints/"+ep["id"].(string)+"/tokens", obj{"label": "pg"})["token"].(string)
	post("releases", obj{})
	resA := callMCPTool(t, e.srv.URL+"/mcp/default/pg-multi", token, "postgres_execute_sql", obj{"database": "pg_alpha", "sql": "SELECT region, amount FROM orders"})
	resB := callMCPTool(t, e.srv.URL+"/mcp/default/pg-multi", token, "postgres_execute_sql", obj{"database": "pg_beta", "sql": "SELECT kind, hits FROM events"})
	if !strings.Contains(resA, "north") || !strings.Contains(resB, "click") {
		t.Fatalf("unexpected multi-db pg results: A=%s B=%s", resA, resB)
	}
}
