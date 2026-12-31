package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestBuildMCPInstructionsCapabilities(t *testing.T) {
	if got := buildMCPInstructions(nil); got != "" {
		t.Fatalf("nil ctx should return empty instructions, got %q", got)
	}
	if got := buildMCPInstructions(&mcpReqCtx{}); got != "" {
		t.Fatalf("empty ctx should return empty instructions, got %q", got)
	}

	prebuiltExec := &mcpReqCtx{prebuilt: prebuiltGroups{"mysql_execute_sql": {"sales": model.Connection{}}}}
	got := buildMCPInstructions(prebuiltExec)
	if strings.Contains(got, "chart") {
		t.Fatal("预置查询不可出图")
	}
	if strings.Contains(got, "mysql_execute_sql") {
		t.Fatalf("instructions should not enumerate tool names: %s", got)
	}

	prebuiltList := &mcpReqCtx{prebuilt: prebuiltGroups{"postgres_list_tables": {"sales": model.Connection{}}}}
	got = buildMCPInstructions(prebuiltList)
	if strings.Contains(got, "chart") {
		t.Fatalf("list_tables only endpoint must not advertise chart: %s", got)
	}
	if !strings.Contains(got, "核对真实库表") {
		t.Fatalf("list_tables only endpoint should guide schema verification: %s", got)
	}

	dynamic := &mcpReqCtx{toolVersions: []model.ToolVersion{{
		Name:         "custom_dynamic_query",
		Kind:         "sql",
		OutputConfig: json.RawMessage(`{"dynamicChart":true}`),
	}}}
	got = buildMCPInstructions(dynamic)
	if !strings.Contains(got, "chart") || strings.Contains(got, "custom_dynamic_query") {
		t.Fatalf("dynamic chart tool instructions mismatch: %s", got)
	}
	for _, want := range []string{"必须优先调用 generate_chart", "```chart", "view=stats", "降级", "search_tools"} {
		if !strings.Contains(got, want) {
			t.Fatalf("dynamic chart instructions missing %q: %s", want, got)
		}
	}

	off := &mcpReqCtx{toolVersions: []model.ToolVersion{{
		Name:         "plain_query",
		Kind:         "sql",
		OutputConfig: json.RawMessage(`{"dynamicChart":false}`),
	}}}
	if got := buildMCPInstructions(off); strings.Contains(got, "chart") {
		t.Fatalf("dynamicChart=false endpoint must not advertise chart: %s", got)
	}

	businessChartParam := &mcpReqCtx{toolVersions: []model.ToolVersion{{
		Name:         "chart_param_query",
		Kind:         "sql",
		Params:       []model.ToolParam{{Name: "chart"}},
		OutputConfig: json.RawMessage(`{"dynamicChart":true}`),
	}}}
	if got := buildMCPInstructions(businessChartParam); strings.Contains(got, "chart") {
		t.Fatalf("business param named chart must not advertise chart override: %s", got)
	}

	nonSQL := &mcpReqCtx{toolVersions: []model.ToolVersion{{
		Name:         "http_query",
		Kind:         "http",
		OutputConfig: json.RawMessage(`{"dynamicChart":true}`),
	}}}
	if got := buildMCPInstructions(nonSQL); strings.Contains(got, "chart") {
		t.Fatalf("non-sql tool must not advertise chart override: %s", got)
	}

	combined := &mcpReqCtx{
		prebuilt: prebuiltGroups{
			"mysql_list_tables":    {"sales": model.Connection{}},
			"mysql_execute_sql":    {"sales": model.Connection{}},
			"postgres_execute_sql": {"warehouse": model.Connection{}},
		},
		toolVersions: []model.ToolVersion{
			{Name: "dynamic_query", Kind: "sql", OutputConfig: json.RawMessage(`{"dynamicChart":true}`)},
			{Name: "plain_query", Kind: "sql", OutputConfig: json.RawMessage(`{"dynamicChart":false}`)},
		},
	}
	first := buildMCPInstructions(combined)
	if !strings.Contains(first, "chart") || !strings.Contains(first, "核对真实库表") {
		t.Fatalf("combined prebuilt+curated instructions mismatch: %s", first)
	}
	for i := 0; i < 50; i++ {
		if got := buildMCPInstructions(combined); got != first {
			t.Fatalf("instructions should be deterministic: %q != %q", got, first)
		}
	}
}
