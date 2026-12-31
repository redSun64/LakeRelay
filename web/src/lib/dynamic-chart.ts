import type { ToolDef } from '@/types/studio';

/** SQL 工具且「动态图表」开关开启，并且未占用保留参数 chart。 */
export function toolHasDynamicChart(tool: ToolDef): boolean {
  if (tool.name === "generate_chart" || tool.kind !== "sql") return false;
  if (tool.outputConfig?.dynamicChart === false) return false;
  return !(tool.params ?? []).some((p) => p.name.trim() === "chart");
}

/** 从工具页带 tool:<id> 聚焦进入 MCP Apps 时，动态图表工具落在「动态图表」，其余落在「固定应用」。 */
export function appsTabForFocusedTool(
  focusedTool: ToolDef | undefined,
): "dynamic" | "apps" {
  return focusedTool && toolHasDynamicChart(focusedTool) ? "dynamic" : "apps";
}
