package direct

import (
	"github.com/redSun64/LakeRelay/internal/model"
	"strings"
	"testing"
)

func TestScopedSQL(t *testing.T) {
	for _, kind := range []string{"postgres", "mysql"} {
		c := model.Connection{Kind: kind, Database: "db", Schema: "business"}
		got, err := ScopedSQL(c, "select name, sum(amount) as total from orders group by name order by total desc limit 20")
		if err != nil || !strings.Contains(got, "orders") {
			t.Fatal(got, err)
		}
		t.Log(got)
		for _, q := range []string{"drop table t", "select * from other.t", "select * from orders where exists(select 1 from other.t)", "select * from t;delete from t", "select * from t for update", "select pg_sleep(1) from t", "select @a from t", "select * from t into outfile 'x'"} {
			if _, err := ScopedSQL(c, q); err == nil {
				t.Fatal(q)
			}
		}
	}
}
