package api

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/redSun64/agent-data-studio/internal/model"
)

func chartFieldLabel(c model.Chart, key string) string {
	if c.FieldLabels != nil {
		if label := strings.TrimSpace(c.FieldLabels[key]); label != "" {
			return label
		}
	}
	return key
}

func chartRowString(row model.Row, key string) string {
	v, ok := row[key]
	if !ok || v == nil {
		return "—"
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return strings.Trim(string(b), `"`)
	}
}

func chartNumber(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	var n float64
	var err error
	switch t := v.(type) {
	case float64:
		n = t
	case float32:
		n = float64(t)
	case int:
		n = float64(t)
	case int8:
		n = float64(t)
	case int16:
		n = float64(t)
	case int32:
		n = float64(t)
	case int64:
		n = float64(t)
	case uint:
		n = float64(t)
	case uint8:
		n = float64(t)
	case uint16:
		n = float64(t)
	case uint32:
		n = float64(t)
	case uint64:
		n = float64(t)
	case json.Number:
		n, err = t.Float64()
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0, false
		}
		n, err = strconv.ParseFloat(s, 64)
	default:
		return 0, false
	}
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func chartNullableNumber(row model.Row, key string) any {
	n, ok := chartNumber(row[key])
	if !ok {
		return nil
	}
	return n
}

func chartRowsValidForOption(c model.Chart, rows []model.Row) bool {
	if len(rows) == 0 || len(c.Y) == 0 || c.Kind == "table" {
		return false
	}
	first := rows[0]
	noX := c.Kind == "number" || c.Kind == "gauge"
	if !noX {
		if _, ok := first[c.X]; !ok {
			return false
		}
		for _, y := range c.Y {
			if y == c.X {
				return false
			}
		}
	}
	if c.Kind == "combo" && len(c.Y) < 2 {
		return false
	}
	for _, y := range c.Y {
		hasNum := false
		for _, row := range rows {
			v, exists := row[y]
			if !exists || v == nil {
				continue
			}
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			if _, ok := chartNumber(v); !ok {
				return false
			}
			hasNum = true
		}
		if !hasNum {
			return false
		}
	}
	if c.Kind == "scatter" {
		hasNum := false
		for _, row := range rows {
			v, exists := row[c.X]
			if !exists || v == nil {
				continue
			}
			if _, ok := chartNumber(v); !ok {
				return false
			}
			hasNum = true
		}
		if !hasNum {
			return false
		}
	}
	if c.Kind == "pie" || c.Kind == "ring" || c.Kind == "funnel" {
		hasPos := false
		for _, row := range rows {
			n, ok := chartNumber(row[c.Y[0]])
			if !ok {
				continue
			}
			if n < 0 {
				return false
			}
			if n > 0 {
				hasPos = true
			}
		}
		if !hasPos {
			return false
		}
	}
	return true
}

// buildChartExportOption builds a minimal, theme-free ECharts option containing
// only the chart semantics and query values so downstream systems can pass it
// directly to echarts.setOption() or apply their own dashboard theme.
func buildChartExportOption(c model.Chart, rows []model.Row) map[string]any {
	if !chartRowsValidForOption(c, rows) {
		return nil
	}
	title := map[string]any{"text": c.Name}
	metric := c.Y[0]
	if c.Kind == "number" {
		raw := ""
		if v, ok := rows[0][metric]; ok && v != nil {
			raw = chartRowString(rows[0], metric)
		}
		return map[string]any{
			"title": map[string]any{
				"text":    c.Name,
				"subtext": raw + c.Unit,
			},
		}
	}

	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = chartRowString(r, c.X)
	}

	switch c.Kind {
	case "pie", "ring", "funnel", "gauge":
		name := chartFieldLabel(c, metric)
		sType := c.Kind
		if c.Kind == "ring" {
			sType = "pie"
		}
		seriesItem := map[string]any{
			"name": name,
			"type": sType,
		}
		if c.Kind == "gauge" {
			last, _ := chartNumber(rows[len(rows)-1][metric])
			seriesItem["data"] = []map[string]any{{"name": name, "value": last}}
			if c.Unit != "%" && last > 100 {
				seriesItem["max"] = math.Ceil(last * 1.2)
			}
		} else {
			data := make([]map[string]any, len(rows))
			for i, r := range rows {
				data[i] = map[string]any{
					"name":  labels[i],
					"value": chartNullableNumber(r, metric),
				}
			}
			seriesItem["data"] = data
			if c.Kind == "ring" {
				seriesItem["radius"] = []string{"46%", "72%"}
			}
		}
		return map[string]any{
			"title":  title,
			"series": []map[string]any{seriesItem},
		}
	default:
		horizontal := c.Kind == "row"
		scatter := c.Kind == "scatter"
		combo := c.Kind == "combo"
		stack := c.Kind == "stack"
		area := c.Kind == "area"

		category := map[string]any{"type": "category", "data": labels}
		numeric := map[string]any{"type": "value"}
		if c.Unit != "" {
			numeric["name"] = c.Unit
		}

		var xAxis any = category
		if scatter {
			xAxis = map[string]any{"type": "value", "name": chartFieldLabel(c, c.X)}
		} else if horizontal {
			xAxis = numeric
		}

		var yAxis any = numeric
		if horizontal {
			yAxis = category
		} else if combo {
			yAxis = []map[string]any{
				numeric,
				{"type": "value", "name": chartFieldLabel(c, c.Y[len(c.Y)-1])},
			}
		}

		series := make([]map[string]any, len(c.Y))
		for i, k := range c.Y {
			secondAxis := combo && i == len(c.Y)-1
			sType := "bar"
			if scatter {
				sType = "scatter"
			} else if secondAxis || area || c.Kind == "line" {
				sType = "line"
			}
			data := make([]any, len(rows))
			for rIdx, r := range rows {
				if scatter {
					data[rIdx] = []any{chartNullableNumber(r, c.X), chartNullableNumber(r, k)}
				} else {
					data[rIdx] = chartNullableNumber(r, k)
				}
			}
			item := map[string]any{
				"name": chartFieldLabel(c, k),
				"type": sType,
				"data": data,
			}
			if secondAxis {
				item["yAxisIndex"] = 1
			}
			if stack {
				item["stack"] = "total"
			}
			if area {
				item["areaStyle"] = map[string]any{}
			}
			series[i] = item
		}

		return map[string]any{
			"title":  title,
			"xAxis":  xAxis,
			"yAxis":  yAxis,
			"series": series,
		}
	}
}
