package api

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/redSun64/LakeRelay/internal/model"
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
		n, err = parseJSNumberString(s)
	default:
		return 0, false
	}
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

// parseJSNumberString mirrors JavaScript Number(string) for the numeric forms
// accepted by web/src/mcp/schema.ts numeric(): decimal/scientific plus
// 0x/0b/0o integer literals. Empty strings and non-finite results are rejected.
func parseJSNumberString(s string) (float64, error) {
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "0x") || strings.HasPrefix(lower, "0b") || strings.HasPrefix(lower, "0o") {
		base := 16
		if lower[1] == 'b' {
			base = 2
		} else if lower[1] == 'o' {
			base = 8
		}
		u, err := strconv.ParseUint(s[2:], base, 64)
		if err != nil {
			return 0, err
		}
		n := float64(u)
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, strconv.ErrRange
		}
		return n, nil
	}
	return strconv.ParseFloat(s, 64)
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

// chartFlexibleKinds mirrors FLEXIBLE_KINDS in web/src/mcp/flexible.ts.
// Keep in sync with web/src/mcp/{schema.ts,flexible.ts}; TestChartFlexibleKindsMatchWeb
// guards the kind list against drift.
var chartFlexibleKinds = []string{
	"bar", "row", "line", "area", "pie", "ring", "stack", "combo",
	"scatter", "funnel", "number", "gauge", "table",
}

func chartKindNoX(kind string) bool {
	return kind == "number" || kind == "gauge"
}

func chartKindSingle(kind string) bool {
	switch kind {
	case "number", "gauge", "pie", "ring", "funnel":
		return true
	}
	return false
}

func chartContains(list []string, key string) bool {
	for _, item := range list {
		if item == key {
			return true
		}
	}
	return false
}

// sortRowKeysJS reproduces JavaScript Object.keys() order after JSON.parse:
// array-index keys (canonical uint32) come first in ascending numeric order,
// followed by the remaining string keys in insertion order (Go encoding/json
// emits map keys lexicographically, so non-index keys are already sorted).
func sortRowKeysJS(keys []string) {
	sort.Strings(keys)
	var indices []string
	var others []string
	for _, k := range keys {
		if isJSArrayIndex(k) {
			indices = append(indices, k)
		} else {
			others = append(others, k)
		}
	}
	sort.Slice(indices, func(i, j int) bool {
		a, _ := strconv.ParseUint(indices[i], 10, 64)
		b, _ := strconv.ParseUint(indices[j], 10, 64)
		return a < b
	})
	ordered := append(indices, others...)
	copy(keys, ordered)
}

func isJSArrayIndex(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	u, err := strconv.ParseUint(k, 10, 64)
	return err == nil && u < 4294967295
}

// chartRowFields mirrors fields() in web/src/mcp/schema.ts. Keys are returned in
// the order the web client sees via Object.keys(rows[0]).
func chartRowFields(rows []model.Row) (keys []string, numbers []string) {
	if len(rows) == 0 {
		return nil, nil
	}
	for k := range rows[0] {
		keys = append(keys, k)
	}
	sortRowKeysJS(keys)
	for _, k := range keys {
		hasNum := false
		allNumeric := true
		for _, row := range rows {
			v, ok := row[k]
			if !ok || v == nil {
				continue
			}
			if _, ok := chartNumber(v); !ok {
				allNumeric = false
				break
			}
			hasNum = true
		}
		if hasNum && allNumeric {
			numbers = append(numbers, k)
		}
	}
	return keys, numbers
}

// chartIssue mirrors issue() in web/src/mcp/schema.ts. It returns an empty string
// when the chart configuration is compatible with the rows.
func chartIssue(c model.Chart, rows []model.Row) string {
	if len(rows) == 0 {
		return "查询未返回数据，请调整参数后重新运行"
	}
	keys, numbers := chartRowFields(rows)
	y := c.Y
	if !chartKindNoX(c.Kind) && !chartContains(keys, c.X) {
		return "请选择有效的维度字段"
	}
	if c.Kind == "scatter" && !chartContains(numbers, c.X) {
		return "散点图的 X 轴需要数值字段"
	}
	allowed := numbers
	if c.Kind == "table" {
		allowed = keys
	}
	if (len(y) == 0 && c.Kind != "table") || func() bool {
		for _, k := range y {
			if !chartContains(allowed, k) {
				return true
			}
		}
		return false
	}() {
		if c.Kind == "table" {
			return "请选择展示字段"
		}
		return "请选取有效的数值字段"
	}
	if c.Kind == "combo" && len(y) < 2 {
		return "双轴图至少需要两个数值指标字段"
	}
	if !chartKindNoX(c.Kind) && chartContains(y, c.X) {
		return "维度与指标不能相同"
	}
	if c.Kind == "pie" || c.Kind == "ring" || c.Kind == "funnel" {
		hasNegative := false
		hasPositive := false
		for _, row := range rows {
			if len(y) == 0 {
				break
			}
			n, ok := chartNumber(row[y[0]])
			if !ok {
				continue
			}
			if n < 0 {
				hasNegative = true
			}
			if n > 0 {
				hasPositive = true
			}
		}
		if hasNegative || !hasPositive {
			return "该图表需要非负数值且总和大于零"
		}
	}
	return ""
}

// buildChartCandidate mirrors buildCandidate() in web/src/mcp/flexible.ts with an
// empty metric override, so the exported kinds match the web switcher.
func buildChartCandidate(base model.Chart, rows []model.Row, kind string) (model.Chart, bool) {
	if kind == "table" {
		base.Kind = "table"
		return base, true
	}
	keys, numbers := chartRowFields(rows)
	if len(numbers) == 0 {
		return model.Chart{}, false
	}
	var nonNumbers []string
	for _, k := range keys {
		if !chartContains(numbers, k) {
			nonNumbers = append(nonNumbers, k)
		}
	}
	var defaultX string
	if kind == "scatter" {
		if chartContains(numbers, base.X) {
			defaultX = base.X
		} else {
			defaultX = numbers[0]
		}
	} else if base.X != "" && chartContains(keys, base.X) && !chartContains(numbers, base.X) {
		defaultX = base.X
	} else if len(nonNumbers) > 0 {
		defaultX = nonNumbers[0]
	} else if base.X != "" && chartContains(keys, base.X) {
		defaultX = base.X
	}

	if kind == base.Kind && chartIssue(base, rows) == "" {
		return base, true
	}

	var validYPool []string
	for _, k := range numbers {
		if chartKindNoX(kind) || k != defaultX {
			validYPool = append(validYPool, k)
		}
	}
	var baseY []string
	for _, k := range base.Y {
		if chartContains(validYPool, k) {
			baseY = append(baseY, k)
		}
	}
	var y []string
	if chartKindSingle(kind) {
		if len(baseY) > 0 {
			y = []string{baseY[0]}
		} else if len(validYPool) > 0 {
			y = []string{validYPool[0]}
		}
	} else if len(baseY) > 0 {
		y = baseY
	} else {
		y = validYPool
	}

	candidate := base
	candidate.Kind = kind
	if chartKindNoX(kind) {
		candidate.X = ""
	} else {
		candidate.X = defaultX
	}
	candidate.Y = y
	if chartIssue(candidate, rows) != "" {
		return model.Chart{}, false
	}
	return candidate, true
}

// buildChartExportKinds returns the candidate kinds compatible with the chart
// and rows, matching compatibleCharts(config, rows, "") in the web runtime.
func buildChartExportKinds(c model.Chart, rows []model.Row) []string {
	if len(rows) == 0 {
		return nil
	}
	kinds := make([]string, 0, len(chartFlexibleKinds))
	for _, kind := range chartFlexibleKinds {
		if _, ok := buildChartCandidate(c, rows, kind); ok {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// buildChartExportOptions builds ECharts options for every compatible kind that
// can be rendered (table and any kind whose option is invalid are omitted).
func buildChartExportOptions(c model.Chart, rows []model.Row) ([]string, map[string]any) {
	kinds := buildChartExportKinds(c, rows)
	options := make(map[string]any, len(kinds))
	for _, kind := range kinds {
		candidate, ok := buildChartCandidate(c, rows, kind)
		if !ok {
			continue
		}
		if opt := buildChartExportOption(candidate, rows); opt != nil {
			options[kind] = opt
		}
	}
	return kinds, options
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
