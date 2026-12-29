package api

import (
	"github.com/redSun64/agent-data-studio/internal/model"
	"strings"
)

// 仅描述发布快照中的展示配置，不包含查询语句、凭据或样例行。
func chartDescription(c model.Chart) string {
	kind := map[string]string{
		"line": "折线图", "area": "面积图", "bar": "柱状图", "stack": "堆叠柱状图", "row": "条形图", "combo": "组合图", "scatter": "散点图", "pie": "饼图", "ring": "环形图", "funnel": "漏斗图", "number": "数值卡", "gauge": "仪表盘", "table": "数据表",
	}[c.Kind]
	if kind == "" {
		kind = "图表"
	}
	label := func(k string) string {
		if v := strings.TrimSpace(c.FieldLabels[k]); v != "" {
			return v
		}
		return k
	}
	parts := []string{c.Name, kind}
	if c.X != "" {
		parts = append(parts, "维度 "+label(c.X))
	}
	if len(c.Y) > 0 {
		ys := make([]string, len(c.Y))
		for i, k := range c.Y {
			ys[i] = label(k)
		}
		parts = append(parts, "指标 "+strings.Join(ys, "、"))
	}
	if c.Unit != "" {
		parts = append(parts, "单位 "+c.Unit)
	}
	return strings.Join(parts, "，")
}
