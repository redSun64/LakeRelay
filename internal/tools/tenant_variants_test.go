package tools

import "testing"

func TestTenantConditionalTables(t *testing.T) {
	q, err := TenantVariants("select * from {{if .region}}a where region=:region{{else}}b{{end}}", testParams())
	if err != nil || len(q) != 2 || q[0] != "select * from b" || q[1] != "select * from a where region=?" {
		t.Fatal(q, err)
	}
}
