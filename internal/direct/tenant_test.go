package direct

import (
	"github.com/redSun64/agent-data-studio/internal/model"
	"strings"
	"testing"
)

func TestTenantRewrite(t *testing.T) {
	c := model.Connection{Database: "db", TenantPolicy: model.TenantPolicy{DefaultColumn: "tenant_id", PublicTables: []string{"dict"}}}
	tables := []model.TableMeta{}
	for _, name := range []string{"a", "b", "dict", "missing"} {
		tm := model.TableMeta{Name: name, Schema: "db"}
		if name != "missing" {
			tm.Columns = []model.Column{{Name: "tenant_id"}}
		}
		tables = append(tables, tm)
	}
	for sql, want := range map[string]int{"select * from a where x=?": 1, "select a.id from a left join b on a.id=b.id": 2, "with x as (select * from a) select * from x": 1, "select * from a union all select * from b": 2, "select * from a where id in (select id from b)": 2, "select * from dict": 0} {
		got, e := tenantSQL(c, "10086", sql, tables)
		if e != nil || strings.Count(got, "tenant_id") != want || strings.Count(sql, "?") != strings.Count(got, "?") {
			t.Errorf("%s: %s %v", sql, got, e)
		}
		t.Log(got)
	}
	for _, sql := range []string{"select * from missing", "select * from other.a", "select * from a;select * from b", "delete from a", "select * from unknown"} {
		if _, e := tenantSQL(c, "x", sql, tables); e == nil {
			t.Error(sql)
		}
	}
}

func tenantSQL(c model.Connection, tenant, sql string, tables []model.TableMeta) (string, error) {
	return rewriteTenantSQL(c, tenant, sql, func([]string) ([]model.TableMeta, error) { return tables, nil })
}
