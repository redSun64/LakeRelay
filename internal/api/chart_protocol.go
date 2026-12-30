package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/redSun64/LakeRelay/internal/model"
)

type chartOverride struct {
	Kind string   `json:"kind"`
	Name string   `json:"name"`
	X    string   `json:"x"`
	Y    []string `json:"y"`
	Unit string   `json:"unit"`
}

func chartSchemaProperty() map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          "可选图表配置：指定 kind、维度列 x 和数值列数组 y；省略时使用默认视图或表格。",
		"additionalProperties": false,
		"required":             []string{"kind"},
		"properties": map[string]any{
			"kind": map[string]any{"type": "string", "enum": []string{"table", "line", "bar", "pie", "area", "row", "ring", "stack", "scatter", "combo", "number", "gauge", "funnel"}},
			"x":    map[string]any{"type": "string"},
			"y":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 16},
			"name": map[string]any{"type": "string", "maxLength": 80},
			"unit": map[string]any{"type": "string", "maxLength": 24},
		},
	}
}

func hasToolParam(params []model.ToolParam, name string) bool {
	return slices.ContainsFunc(params, func(p model.ToolParam) bool { return p.Name == name })
}

func toolVersionAllowsDynamicChart(kind string, outputConfig json.RawMessage) bool {
	if kind != "sql" {
		return false
	}
	trimmed := bytes.TrimSpace(outputConfig)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var cfg struct {
		DynamicChart *bool `json:"dynamicChart"`
	}
	if err := json.Unmarshal(trimmed, &cfg); err != nil || cfg.DynamicChart == nil {
		return true
	}
	return *cfg.DynamicChart
}

func parseToolOutputConfigMap(raw json.RawMessage) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]json.RawMessage{}, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("outputConfig 必须为 JSON 对象")
	}
	if dc, ok := obj["dynamicChart"]; ok {
		dcTrim := bytes.TrimSpace(dc)
		if len(dcTrim) > 0 && !bytes.Equal(dcTrim, []byte("null")) {
			var b bool
			if err := json.Unmarshal(dcTrim, &b); err != nil {
				return nil, fmt.Errorf("outputConfig.dynamicChart 必须为布尔值")
			}
		}
	}
	return obj, nil
}

func validateToolOutputConfig(raw json.RawMessage) error {
	_, err := parseToolOutputConfigMap(raw)
	return err
}

func ensureToolOutputConfigDynamicChart(raw json.RawMessage, defaultVal bool) (json.RawMessage, error) {
	obj, err := parseToolOutputConfigMap(raw)
	if err != nil {
		return nil, err
	}
	dc, ok := obj["dynamicChart"]
	if !ok || len(bytes.TrimSpace(dc)) == 0 || bytes.Equal(bytes.TrimSpace(dc), []byte("null")) {
		if defaultVal {
			obj["dynamicChart"] = json.RawMessage("true")
		} else {
			obj["dynamicChart"] = json.RawMessage("false")
		}
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

func parseChartInput(raw any) (*chartOverride, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("图表参数格式错误")
	}
	var ch chartOverride
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ch); err != nil {
		return nil, fmt.Errorf("图表参数格式错误")
	}
	if err := validateChartOverride(&ch); err != nil {
		return nil, err
	}
	return &ch, nil
}

func validateChartOverride(ch *chartOverride) error {
	if ch == nil {
		return nil
	}
	if len(ch.Y) > 16 || len([]rune(ch.Name)) > 80 || len([]rune(ch.Unit)) > 24 {
		return fmt.Errorf("图表参数过长")
	}
	return nil
}

func chartColumnsExist(c model.Chart, cols []model.Column) bool {
	if len(cols) == 0 || c.Kind == "table" {
		return true
	}
	hasCol := func(name string) bool {
		return slices.ContainsFunc(cols, func(col model.Column) bool { return col.Name == name })
	}
	if !slices.Contains([]string{"number", "gauge"}, c.Kind) {
		if c.X == "" || !hasCol(c.X) {
			return false
		}
	}
	for _, y := range c.Y {
		if !hasCol(y) {
			return false
		}
	}
	return true
}

func resolveEffectiveChart(base *model.Chart, req *chartOverride, cols []model.Column, fallbackName string) (model.Chart, error) {
	chart := model.Chart{Kind: "table", Name: fallbackName}
	if base != nil {
		chart = *base
		if chart.Name == "" {
			chart.Name = fallbackName
		}
	}
	if req != nil {
		name := req.Name
		if name == "" {
			name = chart.Name
		}
		if name == "" {
			name = "动态查询结果"
		}
		unit := req.Unit
		if unit == "" && base != nil {
			unit = base.Unit
		}
		if req.Kind == "table" {
			chart.Kind, chart.Name, chart.Unit = "table", name, unit
			chart.X, chart.Y = req.X, req.Y
			for _, field := range append([]string{chart.X}, chart.Y...) {
				if field != "" && !slices.ContainsFunc(cols, func(col model.Column) bool { return col.Name == field }) {
					return model.Chart{}, fmt.Errorf("图表字段 %s 不在结果列中", field)
				}
			}
			return chart, nil
		}
		chart.Kind, chart.Name, chart.X, chart.Y, chart.Unit = req.Kind, name, req.X, req.Y, unit
		if !validChart(chart) {
			return model.Chart{}, fmt.Errorf("图表类型或字段配置无效")
		}
		for _, field := range append([]string{chart.X}, chart.Y...) {
			if field != "" && !slices.ContainsFunc(cols, func(col model.Column) bool { return col.Name == field }) {
				return model.Chart{}, fmt.Errorf("图表字段 %s 不在结果列中", field)
			}
		}
		return chart, nil
	}
	if base != nil && !chartColumnsExist(*base, cols) {
		chart.Kind = "table"
		chart.X = ""
		chart.Y = nil
	}
	return chart, nil
}
