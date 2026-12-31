package api

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"regexp"
	"sort"
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestBuildChartExportOption(t *testing.T) {
	t.Run("bar chart with field labels and string decimals", func(t *testing.T) {
		c := model.Chart{
			Name:        "企业隐患统计",
			Kind:        "bar",
			X:           "enterprise",
			Y:           []string{"total"},
			Unit:        "条",
			FieldLabels: map[string]string{"total": "隐患数"},
		}
		rows := []model.Row{
			{"enterprise": "Alpha", "total": json.Number("12")},
			{"enterprise": "Beta", "total": "8.5"},
		}
		got := buildChartExportOption(c, rows)
		want := map[string]any{
			"title": map[string]any{"text": "企业隐患统计"},
			"xAxis": map[string]any{"type": "category", "data": []string{"Alpha", "Beta"}},
			"yAxis": map[string]any{"type": "value", "name": "条"},
			"series": []map[string]any{
				{"name": "隐患数", "type": "bar", "data": []any{float64(12), float64(8.5)}},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, want %#v", got, want)
		}
	})

	t.Run("ring chart", func(t *testing.T) {
		c := model.Chart{Name: "占比", Kind: "ring", X: "name", Y: []string{"cnt"}}
		rows := []model.Row{{"name": "A", "cnt": 3}, {"name": "B", "cnt": 7}}
		got := buildChartExportOption(c, rows)
		series := got["series"].([]map[string]any)
		if series[0]["type"] != "pie" || !reflect.DeepEqual(series[0]["radius"], []string{"46%", "72%"}) {
			t.Fatalf("unexpected ring series: %#v", series[0])
		}
	})

	t.Run("combo chart", func(t *testing.T) {
		c := model.Chart{Name: "双轴", Kind: "combo", X: "month", Y: []string{"cnt", "rate"}}
		rows := []model.Row{{"month": "1月", "cnt": 10, "rate": 0.5}}
		got := buildChartExportOption(c, rows)
		yAxes := got["yAxis"].([]map[string]any)
		series := got["series"].([]map[string]any)
		if len(yAxes) != 2 || series[0]["type"] != "bar" || series[1]["type"] != "line" || series[1]["yAxisIndex"] != 1 {
			t.Fatalf("unexpected combo option: %#v", got)
		}
	})

	t.Run("gauge chart auto max", func(t *testing.T) {
		c := model.Chart{Name: "销量", Kind: "gauge", Y: []string{"val"}}
		rows := []model.Row{{"val": 120}}
		got := buildChartExportOption(c, rows)
		series := got["series"].([]map[string]any)
		if series[0]["max"] != float64(144) {
			t.Fatalf("expected max 144, got %#v", series[0])
		}
	})

	t.Run("table and empty rows return nil", func(t *testing.T) {
		if buildChartExportOption(model.Chart{Kind: "table", X: "a", Y: []string{"b"}}, []model.Row{{"a": "x", "b": 1}}) != nil {
			t.Fatal("table should not emit ECharts option")
		}
		if buildChartExportOption(model.Chart{Kind: "bar", X: "a", Y: []string{"b"}}, nil) != nil {
			t.Fatal("empty rows should return nil")
		}
	})

	t.Run("number chart", func(t *testing.T) {
		c := model.Chart{Name: "总数", Kind: "number", Y: []string{"total"}, Unit: "项"}
		rows := []model.Row{{"total": 42}}
		got := buildChartExportOption(c, rows)
		want := map[string]any{"title": map[string]any{"text": "总数", "subtext": "42项"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, want %#v", got, want)
		}
	})

	t.Run("scatter chart", func(t *testing.T) {
		c := model.Chart{Name: "散点", Kind: "scatter", X: "x", Y: []string{"y"}}
		rows := []model.Row{{"x": 1, "y": 2}, {"x": 3, "y": nil}}
		got := buildChartExportOption(c, rows)
		series := got["series"].([]map[string]any)
		if series[0]["type"] != "scatter" || !reflect.DeepEqual(series[0]["data"], []any{[]any{float64(1), float64(2)}, []any{float64(3), nil}}) {
			t.Fatalf("unexpected scatter option: %#v", got)
		}
	})

	t.Run("pie rejects negative values", func(t *testing.T) {
		c := model.Chart{Name: "饼图", Kind: "pie", X: "k", Y: []string{"v"}}
		if buildChartExportOption(c, []model.Row{{"k": "a", "v": -1}, {"k": "b", "v": 2}}) != nil {
			t.Fatal("negative pie values should return nil")
		}
	})
}

func TestBuildChartExportKindsAndOptions(t *testing.T) {
	t.Run("EHS risk level pie exposes same kinds as web compatibleCharts", func(t *testing.T) {
		c := model.Chart{
			Name: "风险等级分布",
			Kind: "pie",
			X:    "risk_level",
			Y:    []string{"cnt"},
		}
		rows := []model.Row{
			{"risk_level": "重大", "cnt": 1},
			{"risk_level": "较大", "cnt": 2},
			{"risk_level": "一般", "cnt": 5},
			{"risk_level": "低", "cnt": 10},
		}
		kinds, options := buildChartExportOptions(c, rows)
		wantKinds := []string{"bar", "row", "line", "area", "pie", "ring", "stack", "funnel", "number", "gauge", "table"}
		if !reflect.DeepEqual(kinds, wantKinds) {
			t.Fatalf("kinds = %v, want %v", kinds, wantKinds)
		}
		if _, ok := options["table"]; ok {
			t.Fatal("table must not produce an ECharts option")
		}
		if len(options) != len(wantKinds)-1 {
			t.Fatalf("options count = %d, want %d (%v)", len(options), len(wantKinds)-1, options)
		}
		for _, kind := range wantKinds {
			if kind == "table" {
				continue
			}
			opt, ok := options[kind].(map[string]any)
			if !ok || opt == nil {
				t.Fatalf("missing option for %s", kind)
			}
			if opt["title"] == nil || (kind != "number" && opt["series"] == nil) {
				t.Fatalf("option for %s missing title/series: %#v", kind, opt)
			}
		}
		pieOpt := options["pie"].(map[string]any)
		pieSeries := pieOpt["series"].([]map[string]any)
		if pieSeries[0]["type"] != "pie" || pieSeries[0]["name"] != "cnt" {
			t.Fatalf("unexpected pie option: %#v", pieOpt)
		}
		data := pieSeries[0]["data"].([]map[string]any)
		if len(data) != 4 || data[0]["name"] != "重大" || data[0]["value"] != float64(1) {
			t.Fatalf("unexpected pie data: %#v", data)
		}
		ringSeries := options["ring"].(map[string]any)["series"].([]map[string]any)
		if ringSeries[0]["type"] != "pie" || !reflect.DeepEqual(ringSeries[0]["radius"], []string{"46%", "72%"}) {
			t.Fatalf("unexpected ring option: %#v", options["ring"])
		}
		// The original single-kind option stays unchanged and matches the pie entry.
		original := buildChartExportOption(c, rows)
		if original == nil || !reflect.DeepEqual(original, options["pie"]) {
			t.Fatalf("original option changed: original=%#v pie=%#v", original, options["pie"])
		}
		if _, ok := options["combo"]; ok {
			t.Fatal("combo requires two metrics and should be omitted")
		}
		if _, ok := options["scatter"]; ok {
			t.Fatal("scatter requires two numeric fields and should be omitted")
		}
	})

	t.Run("multi-metric bar includes combo with adjusted y", func(t *testing.T) {
		c := model.Chart{Name: "趋势", Kind: "bar", X: "month", Y: []string{"cnt", "rate"}}
		rows := []model.Row{
			{"month": "1月", "cnt": 10, "rate": 0.5},
			{"month": "2月", "cnt": 12, "rate": 0.6},
		}
		kinds, options := buildChartExportOptions(c, rows)
		if !containsString(kinds, "combo") {
			t.Fatalf("expected combo in kinds: %v", kinds)
		}
		combo, ok := options["combo"].(map[string]any)
		if !ok {
			t.Fatalf("missing combo option: %v", options)
		}
		series := combo["series"].([]map[string]any)
		if len(series) != 2 || series[0]["type"] != "bar" || series[1]["type"] != "line" || series[1]["yAxisIndex"] != 1 {
			t.Fatalf("unexpected combo option: %#v", combo)
		}
	})

	t.Run("invalid pie values only drop pie-family options", func(t *testing.T) {
		c := model.Chart{Name: "饼图", Kind: "pie", X: "k", Y: []string{"v"}}
		rows := []model.Row{{"k": "a", "v": -1}, {"k": "b", "v": 2}}
		if buildChartExportOption(c, rows) != nil {
			t.Fatal("original option should be nil for negative pie values")
		}
		kinds, options := buildChartExportOptions(c, rows)
		for _, dropped := range []string{"pie", "ring", "funnel"} {
			if containsString(kinds, dropped) {
				t.Fatalf("%s should be omitted for negative values: %v", dropped, kinds)
			}
			if _, ok := options[dropped]; ok {
				t.Fatalf("%s option should be omitted for negative values", dropped)
			}
		}
		if !containsString(kinds, "bar") {
			t.Fatalf("bar should remain compatible: %v", kinds)
		}
		if _, ok := options["bar"].(map[string]any); !ok {
			t.Fatalf("bar option missing: %v", options)
		}
	})
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// TestChartFlexibleKindsMatchWeb guards the Go mirror against drift from the web
// runtime kind list and type map.
func TestChartFlexibleKindsMatchWeb(t *testing.T) {
	flexible, err := os.ReadFile("../../web/src/mcp/flexible.ts")
	if err != nil {
		t.Fatalf("read flexible.ts: %v", err)
	}
	block := regexp.MustCompile(`(?s)export const FLEXIBLE_KINDS[^=]*=\s*\[(.*?)\]`).FindSubmatch(flexible)
	if block == nil {
		t.Fatal("FLEXIBLE_KINDS not found in flexible.ts")
	}
	var webKinds []string
	for _, m := range regexp.MustCompile(`"([a-z]+)"`).FindAllSubmatch(block[1], -1) {
		webKinds = append(webKinds, string(m[1]))
	}
	if !reflect.DeepEqual(webKinds, chartFlexibleKinds) {
		t.Fatalf("Go chartFlexibleKinds = %v, web FLEXIBLE_KINDS = %v", chartFlexibleKinds, webKinds)
	}

	schema, err := os.ReadFile("../../web/src/mcp/schema.ts")
	if err != nil {
		t.Fatalf("read schema.ts: %v", err)
	}
	typesBlock := regexp.MustCompile(`(?s)export const types = \{(.*?)\};`).FindSubmatch(schema)
	if typesBlock == nil {
		t.Fatal("types not found in schema.ts")
	}
	var webTypes []string
	for _, m := range regexp.MustCompile(`(?m)^\s*([a-z]+):`).FindAllSubmatch(typesBlock[1], -1) {
		webTypes = append(webTypes, string(m[1]))
	}
	sort.Strings(webTypes)
	goTypes := append([]string(nil), chartFlexibleKinds...)
	sort.Strings(goTypes)
	if !reflect.DeepEqual(webTypes, goTypes) {
		t.Fatalf("Go kinds = %v, web types = %v", goTypes, webTypes)
	}
}

func TestChartRowFieldsMatchesJSKeyOrderAndNumberParsing(t *testing.T) {
	rows := []model.Row{{"10": "a", "2": "b", "alpha": "0x10"}}
	keys, numbers := chartRowFields(rows)
	if !reflect.DeepEqual(keys, []string{"2", "10", "alpha"}) {
		t.Fatalf("keys = %v, want JS Object.keys order [2 10 alpha]", keys)
	}
	if !reflect.DeepEqual(numbers, []string{"alpha"}) {
		t.Fatalf("numbers = %v, want [alpha]", numbers)
	}
	cases := map[string]float64{"0x10": 16, "0b101": 5, "0o17": 15, "1e2": 100, "-2.5": -2.5}
	for in, want := range cases {
		got, err := parseJSNumberString(in)
		if err != nil || got != want {
			t.Fatalf("parseJSNumberString(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"abc", "0x", "Infinity"} {
		got, err := parseJSNumberString(bad)
		if err == nil && !math.IsInf(got, 0) && !math.IsNaN(got) {
			t.Fatalf("parseJSNumberString(%q) should be invalid, got %v", bad, got)
		}
	}
}
