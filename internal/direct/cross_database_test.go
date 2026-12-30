package direct

import (
	"context"
	"fmt"
	"github.com/redSun64/LakeRelay/internal/model"
	"os"
	"strings"
	"testing"
	"time"
)

func crossFixture() model.Connection {
	return model.Connection{Family: model.FamilyMySQL, Database: "fixture", TenantPolicy: model.TenantPolicy{Enabled: true, DefaultColumn: "tenant_id", CrossDatabaseConnections: map[string]string{"other": "conn2"}}, CrossDatabasePolicies: map[string]model.TenantPolicy{"other": {Enabled: true, DefaultColumn: "org_id"}}}
}

const crossQuery = "SELECT a.id FROM items a JOIN other.items b ON a.id=b.id WHERE EXISTS (SELECT 1 FROM other.risks r WHERE r.id=b.id)"

func TestCrossDatabaseTenant(t *testing.T) {
	c := crossFixture()
	tables := []model.TableMeta{
		{Schema: "fixture", Name: "items", Columns: []model.Column{{Name: "tenant_id", Type: "int"}}},
		{Schema: "other", Name: "items", Columns: []model.Column{{Name: "org_id", Type: "int"}}},
		{Schema: "other", Name: "risks", Columns: []model.Column{{Name: "org_id", Type: "int"}}},
	}
	if err := CheckTenantSQL(c, crossQuery, tables); err != nil {
		t.Fatal(err)
	}
	q, err := tenantSQL(c, "1000", crossQuery, tables)
	if err != nil || strings.Count(q, "org_id") != 2 || strings.Count(q, "tenant_id") != 1 {
		t.Fatal(q, err)
	}
	for _, sql := range []string{"select * from third.items", "select * from other.unknown", "select * from other.items union all select * from third.items"} {
		if err := CheckTenantSQL(c, sql, tables); err == nil {
			t.Fatal(sql)
		}
	}
	c.TenantPolicy.PublicTables = []string{"items"}
	if err := CheckTenantSQL(c, crossQuery, tables[:1]); err == nil {
		t.Fatal("missing foreign metadata")
	}
	q, err = tenantSQL(c, "1000", crossQuery, tables)
	if err != nil || strings.Count(q, "org_id") != 2 || strings.Contains(q, "tenant_id") {
		t.Fatal(q, err)
	}
	c.TenantPolicy.CrossDatabaseConnections = nil
	if err := CheckTenantSQL(c, crossQuery, tables); err == nil {
		t.Fatal("missing grant")
	}
}

func TestCrossDatabaseMariaDB(t *testing.T) {
	host := os.Getenv("ADS_TEST_MARIADB_HOST")
	if host == "" {
		t.Skip("requires disposable MariaDB")
	}
	c := crossFixture()
	c.Host, c.Port, c.Username = host, 3306, "root"
	ctx := context.Background()
	db, _, err := openDB(ctx, c, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range []string{"CREATE DATABASE other", "CREATE TABLE items(id INT, tenant_id INT)", "CREATE TABLE other.items(id INT, org_id INT)", "CREATE TABLE other.risks(id INT, org_id INT)", "INSERT INTO items VALUES(1,1),(2,2),(3,1),(4,1)", "INSERT INTO other.items VALUES(1,1),(2,2),(3,2),(4,1)", "INSERT INTO other.risks VALUES(1,1),(2,2),(3,1),(4,2)"} {
		if _, err = db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	defer db.Exec("DROP DATABASE other")
	defer db.Exec("DROP TABLE items")
	var pools Pools
	defer pools.Close()
	for _, tenant := range []string{"1", "2", "1"} {
		r, err := pools.executeReadOnly(WithMCPTenant(ctx, tenant), c, "fixture", crossQuery, nil, 10, 6*time.Second)
		if err != nil || len(r.Rows) != 1 || fmt.Sprint(r.Rows[0]["id"]) != tenant {
			t.Fatal(tenant, r.Rows, err)
		}
	}
}
