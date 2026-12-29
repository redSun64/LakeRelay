package api

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/redSun64/agent-data-studio/internal/model"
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
