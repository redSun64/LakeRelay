package direct

import (
	"context"
	"github.com/redSun64/LakeRelay/internal/model"
	"os"
	"testing"
	"time"
)

func TestTenantMariaDB(t *testing.T) {
	host := os.Getenv("ADS_TEST_MARIADB_HOST")
	if host == "" {
		t.Skip("requires disposable MariaDB")
	}
	ctx := context.Background()
	c := model.Connection{Family: model.FamilyMySQL, Host: host, Port: 3306, Database: "fixture", Username: "root", TenantPolicy: model.TenantPolicy{Enabled: true, DefaultColumn: "tenant_id"}}
	db, _, err := openDB(ctx, c, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE tenant_fixture (tenant_id BIGINT COMMENT '租户编号', amount INT)"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP TABLE tenant_fixture")
	if _, err = db.Exec("INSERT INTO tenant_fixture VALUES (1,10),(2,20),(1,30)"); err != nil {
		t.Fatal(err)
	}
	var pools Pools
	defer pools.Close()
	run := func(ctx context.Context) (int, error) {
		r, e := pools.executeReadOnly(ctx, c, "fixture", "WITH x AS (SELECT * FROM tenant_fixture WHERE amount > ?) SELECT a.amount FROM x a LEFT JOIN tenant_fixture b ON a.amount=b.amount", []any{0}, 10, time.Second*6)
		return len(r.Rows), e
	}
	if n, e := run(ctx); n != 3 || e != nil {
		t.Fatal(n, e)
	}
	if _, e := run(WithMCPTenant(ctx, "")); e == nil {
		t.Fatal("missing identity")
	}
	done := make(chan bool)
	for i := 0; i < 8; i++ {
		go func(i int) {
			id := "1"
			want := 2
			if i%2 == 1 {
				id = "2"
				want = 1
			}
			if n, e := run(WithMCPTenant(ctx, id)); n != want || e != nil {
				t.Errorf("tenant %s: %d %v", id, n, e)
			}
			done <- true
		}(i)
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
