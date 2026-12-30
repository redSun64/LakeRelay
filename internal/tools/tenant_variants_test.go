package tools

import (
	"fmt"
	"strings"
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestTenantConditionalTables(t *testing.T) {
	q, err := TenantVariants("select * from {{if .region}}a where region=:region{{else}}b{{end}}", testParams())
	if err != nil || len(q) != 2 || q[0] != "select * from b" || q[1] != "select * from a where region=?" {
		t.Fatal(q, err)
	}
}

func TestTenantVariantsOverEightBlocksChainedViews(t *testing.T) {
	var params []model.ToolParam
	params = append(params, model.ToolParam{Name: "view", Type: "string"})
	for i := 1; i <= 12; i++ {
		params = append(params, model.ToolParam{Name: fmt.Sprintf("f%d", i), Type: "string"})
	}
	sql := `{{if eq .view "alert"}}SELECT * FROM t_alert WHERE 1=1{{if .f1}} AND c1=:f1{{end}}{{if .f2}} AND c2=:f2{{end}}{{if .f3}} AND c3=:f3{{end}}{{if .f4}} AND c4=:f4{{end}}` +
		`{{else}}{{if eq .view "summary"}}SELECT * FROM t_summary WHERE 1=1{{if .f5}} AND c5=:f5{{end}}{{if .f6}} AND c6=:f6{{end}}{{if .f7}} AND c7=:f7{{end}}{{if .f8}} AND c8=:f8{{end}}` +
		`{{else}}SELECT * FROM t_default WHERE 1=1{{if .f9}} AND c9=:f9{{end}}{{if .f10}} AND c10=:f10{{end}}{{if .f11}} AND c11=:f11{{end}}{{if .f12}} AND c12=:f12{{end}}{{end}}{{end}}`

	variants, err := TenantVariants(sql, params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) == 0 || len(variants) > 64 {
		t.Fatalf("expected bounded covering set, got %d variants", len(variants))
	}
	joined := strings.Join(variants, "\n")
	for _, want := range []string{"t_alert", "t_summary", "t_default", "c1=?", "c4=?", "c5=?", "c8=?", "c9=?", "c12=?"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing expected fragment %q in variants", want)
		}
	}
	for _, v := range variants {
		tables := 0
		for _, tbl := range []string{"t_alert", "t_summary", "t_default"} {
			if strings.Contains(v, tbl) {
				tables++
			}
		}
		if tables != 1 {
			t.Errorf("expected exactly 1 table per variant, got %d in %q", tables, v)
		}
	}
}

func TestTenantVariantsOverEightBlocksSiblingEqMutuallyExclusive(t *testing.T) {
	var params []model.ToolParam
	params = append(params, model.ToolParam{Name: "view", Type: "string"})
	for i := 1; i <= 10; i++ {
		params = append(params, model.ToolParam{Name: fmt.Sprintf("p%d", i), Type: "string"})
	}
	sql := `{{if eq .view "a"}}SELECT * FROM ta WHERE 1=1{{end}}{{if eq .view "b"}}SELECT * FROM tb WHERE 1=1{{end}}`
	for i := 1; i <= 10; i++ {
		sql += fmt.Sprintf("{{if .p%d}} AND col%d=:p%d{{end}}", i, i, i)
	}
	variants, err := TenantVariants(sql, params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, v := range variants {
		if strings.Contains(v, "ta") && strings.Contains(v, "tb") {
			t.Fatalf("mutually exclusive eq branches combined in variant: %q", v)
		}
	}
}
