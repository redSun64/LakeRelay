package api

import "strings"

// buildMCPInstructions derives concise InitializeResult.instructions from the
// tools actually authorized for the current business endpoint. It intentionally
// describes capabilities instead of listing authorized business tool names, so
// unauthorized tools can never leak through the initialize response. The output depends only on
// capability booleans (not map iteration order) and is therefore deterministic.
func buildMCPInstructions(mc *mcpReqCtx) string {
	if mc == nil || (len(mc.prebuilt) == 0 && len(mc.toolVersions) == 0) {
		return ""
	}
	hasChart := len(chartSources(mc)) > 0
	hasSchemaTool := false
	for name := range mc.prebuilt {
		if strings.HasSuffix(name, "_list_tables") {
			hasSchemaTool = true
		}
	}
	var b strings.Builder
	b.WriteString("仅使用本端点已授权的工具回答数据问题。")
	if hasSchemaTool {
		b.WriteString("查询前先核对真实库表、字段与类型；")
	}
	b.WriteString("遵循真实 schema 和统计口径，保留用户原始筛选条件与统计口径，不要臆造表名、字段或指标。")
	if hasChart {
		b.WriteString("工具 generate_chart 可用时，用户要求图表必须优先调用 generate_chart 返回交互式图表。首问和追问适合图表展示时，查看 generate_chart 的 tool.enum，先调用来源查询确认列名，再调用 generate_chart，用 tool 指定来源技术名、arguments 原样传入业务参数重查，禁止传入结果行或 SQL，chart 的 x、y 使用实际返回的列名或别名；追问切换图表时保留首问的筛选条件与统计口径。")
		b.WriteString("聚合类图表优先选择来源工具的统计视图（如 view=stats）以取得聚合数值列。")
		b.WriteString("generate_chart 成功返回后直接展示交互式图表，不要输出 Markdown 图表语法（如 ```chart ...）或重复表格；仅当 generate_chart 不可用、调用报错或无法满足图表要求时，才降级为 Markdown 或表格。")
		// search_tools 是消费端宿主（MCP host）提供的工具发现能力，不是本端点注册的工具；仅在客户端提供该能力时用于加载 generate_chart。
		b.WriteString("若客户端提供 search_tools 且工具目录中未直接看到 generate_chart，先用 search_tools 搜索 generate_chart 或 图表 加载后再调用。")
	}
	return b.String()
}
