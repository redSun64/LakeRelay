package api

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redSun64/LakeRelay/internal/model"
)

const generator = "generate_chart"

func displayName(tv model.ToolVersion) string {
	var config struct {
		DisplayName string `json:"displayName"`
	}
	_ = json.Unmarshal(tv.OutputConfig, &config)
	return strings.TrimSpace(config.DisplayName)
}

// Only consider versions already authorized for this request. Keep legacy
// endpoints with a conflicting tool callable until their owner renames it.
func chartSources(mc *mcpReqCtx) map[string]model.ToolVersion {
	sources := map[string]model.ToolVersion{}
	if _, exists := mc.prebuilt[generator]; exists {
		return nil
	}
	for _, tv := range mc.toolVersions {
		if tv.Name == generator {
			return nil
		}
		if _, fixed := mc.endpoint.Apps[tv.ToolID]; fixed || !toolVersionAllowsDynamicChart(tv.Kind, tv.OutputConfig) || hasToolParam(tv.Params, "chart") {
			continue
		}
		sources[tv.Name] = tv
	}
	return sources
}

func (s *Server) addGenerator(server *mcp.Server, mc *mcpReqCtx, sources map[string]model.ToolVersion) {
	if len(sources) == 0 {
		return
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	schema := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"tool", "arguments", "chart"}, "properties": map[string]any{
		"tool":      map[string]any{"type": "string", "enum": names, "description": "已授权的来源查询技术名"},
		"arguments": map[string]any{"type": "object", "description": "按来源工具 schema 传原业务参数，无参数传 {}"},
		"chart":     chartSchemaProperty(),
	}}
	tool := &mcp.Tool{Name: generator, Title: "生成图表", Description: "图表生成：按来源工具和原筛选参数重新查询生成交互式图表。先查来源确认列名，chart.x 为维度，chart.y 为数值列名数组，title 为标题。不要提交结果行或 SQL。", InputSchema: schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
	s.attachChart(server, tool, model.Chart{ID: "dynamic-generate_chart", Kind: "table", Name: tool.Title, Y: []string{}}, mc.release.ID)
	server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in map[string]any
		dec := json.NewDecoder(strings.NewReader(string(req.Params.Arguments)))
		dec.UseNumber()
		if dec.Decode(&in) != nil || len(in) != 3 {
			return toolError("仅接受 tool、arguments 和 chart"), nil
		}
		name, _ := in["tool"].(string)
		tv, ok := sources[name]
		if !ok {
			return toolError("来源工具未授权或未启用出图"), nil
		}
		args, ok := in["arguments"].(map[string]any)
		if !ok {
			return toolError("arguments 应为来源参数对象"), nil
		}
		for k := range args {
			if !hasToolParam(tv.Params, k) {
				return toolError("来源工具未声明该参数"), nil
			}
			switch strings.ToLower(strings.ReplaceAll(k, "_", "")) {
			case "rows", "sql", "database", "connection", "connectionid", "tenant", "tenantid", "chart":
				return toolError("禁止传入数据、SQL、连接或租户覆盖"), nil
			}
		}
		ch, ok := in["chart"].(map[string]any)
		if !ok {
			return toolError("chart 应为图表配置对象"), nil
		}
		for k, v := range ch {
			if v == nil || (k != "kind" && k != "x" && k != "y" && k != "title") {
				return toolError("不支持的图表参数"), nil
			}
		}
		if title, ok := ch["title"]; ok {
			ch["name"] = title
			delete(ch, "title")
		}
		override, err := parseChartInput(ch)
		if err != nil || override.Kind == "" {
			return toolError("请检查图型、标题和字段"), nil
		}
		return s.runQuery(ctx, mc, tv, args, override)
	})
}
