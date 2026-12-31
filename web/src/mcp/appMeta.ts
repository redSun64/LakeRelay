import type { ToolDef } from "@/types/studio";
import type { Chart, Kind } from "./schema";

export const KIND_COLOR: Record<Kind, string> = {
  line: "#2563eb",
  area: "#0d9488",
  stack: "#475569",
  scatter: "#7c3aed",
  bar: "#2563eb",
  row: "#0d9488",
  combo: "#d97706",
  funnel: "#e11d48",
  pie: "#2563eb",
  ring: "#0d9488",
  number: "#7c3aed",
  gauge: "#d97706",
  table: "#64748b",
};

export const KIND_DESC: Record<Kind, { summary: string; bestFor: string }> = {
  line: {
    summary: "呈现连续时序指标波动，支持平滑曲线与多序列对比。",
    bestFor: "月度趋势 · 报警曲线",
  },
  area: {
    summary: "在折线下方填充半透明渐变面积，强调体量随时间变化。",
    bestFor: "累计趋势 · 负荷区间",
  },
  stack: {
    summary: "在同一类目柱体中叠合多个子指标，同时看总量与结构。",
    bestFor: "构成堆叠 · 分项统计",
  },
  scatter: {
    summary: "用双数值轴映射样本分布，识别离群点与相关性。",
    bestFor: "相关性分析 · 异常排查",
  },
  bar: {
    summary: "垂直柱体搭配虚线网格，自动识别风险等级红橙黄蓝语义色。",
    bestFor: "类目对比 · 等级分布",
  },
  row: {
    summary: "横向条形适合长中文标签（部门/相关方/考试名）的 Top N 排行。",
    bestFor: "排行榜 · 达成率对比",
  },
  combo: {
    summary: "左轴柱状展示规模、右轴折线展示比率，双指标同屏对齐。",
    bestFor: "数量 + 比率双轴",
  },
  funnel: {
    summary: "居中阶梯渐变条展示各阶段转化与流失，支持自定义单位。",
    bestFor: "流程转化 · 审批漏斗",
  },
  pie: {
    summary: "直观展示各类目占总量的比重，适合 2–6 个离散维度。",
    bestFor: "构成占比 · 结构分析",
  },
  ring: {
    summary: "中空环形占比图，视觉轻盈，适合放在窄宽对话气泡中。",
    bestFor: "占比对比 · 分类分布",
  },
  number: {
    summary: "突出单行汇总大数，并自动透出最多 4 个关联辅助统计指标。",
    bestFor: "核心 KPI · 概览卡片",
  },
  gauge: {
    summary: "圆弧仪表盘自动按百分比阈值着色（≥80% 青绿 / ≥60% 琥珀）。",
    bestFor: "目标达成 · 签署率",
  },
  table: {
    summary: "中文化表头、自动隐藏冗余 ID 列、状态枚举自动转中文，支持分页。",
    bestFor: "台账明细 · 合规核查",
  },
};

export type AppPublishStatus = "published" | "outdated" | "unpublished";

export function appPublishStatus(
  app: Chart,
  publishedApps?: Record<string, number>,
): AppPublishStatus {
  const pubRev = publishedApps?.[app.id];
  if (pubRev === undefined) return "unpublished";
  if (pubRev === app.revision) return "published";
  return "outdated";
}

export const STATUS_META: Record<
  AppPublishStatus,
  { label: string; badgeClass: string; dotClass: string }
> = {
  published: {
    label: "已发布",
    badgeClass:
      "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
    dotClass: "bg-emerald-500",
  },
  outdated: {
    label: "待更新",
    badgeClass:
      "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300",
    dotClass: "bg-amber-500",
  },
  unpublished: {
    label: "未发布",
    badgeClass: "border-border bg-muted/60 text-muted-foreground",
    dotClass: "bg-slate-400",
  },
};

export function toolDomain(toolName?: string): string {
  if (!toolName) return "其他";
  const parts = toolName.split("_").filter(Boolean);
  if (parts.length >= 2) {
    return `${parts[0]}_${parts[1]}`;
  }
  return parts[0] || "其他";
}

export function defaultToolInput(tool?: ToolDef): Record<string, unknown> {
  if (!tool) return {};
  return Object.fromEntries(
    (tool.params ?? [])
      .filter((p) => p.defaultValue !== undefined && p.defaultValue !== "")
      .map((p) => [p.name, p.defaultValue]),
  );
}

export function hasMissingRequiredParams(
  tool: ToolDef | undefined,
  input: Record<string, unknown>,
): boolean {
  if (!tool) return false;
  return (tool.params ?? []).some(
    (p) =>
      p.required &&
      (input[p.name] === undefined ||
        input[p.name] === null ||
        String(input[p.name]).trim() === ""),
  );
}

export function chartPagingMode(chart?: Chart): "cursor" | "local" {
  return chart?.paging?.enabled && chart.paging.cursorField?.trim()
    ? "cursor"
    : "local";
}

export function chartPagingSummary(chart?: Chart): string {
  const p = chart?.paging;
  if (!p?.enabled) return "前端本地分页（10 / 20 / 50 条/页）";
  return `游标分页（主键列 ${p.cursorField || "未选"} · 入参 cursor）`;
}

const KIND_DESC_LABEL: Record<Kind, string> = {
  line: "折线图",
  area: "面积图",
  stack: "堆叠柱状图",
  scatter: "散点图",
  bar: "柱状图",
  row: "条形图",
  combo: "组合图",
  funnel: "漏斗图",
  pie: "饼图",
  ring: "环形图",
  number: "数值卡",
  gauge: "仪表盘",
  table: "数据表",
};

/** 与后端 internal/api/chart_description.go 保持一致 */
export function formatChartDescription(c: Chart): string {
  const label = (k: string) => c.fieldLabels?.[k]?.trim() || k;
  const parts: string[] = [c.name.trim() || "未命名", KIND_DESC_LABEL[c.kind] || "图表"];
  if (c.x) parts.push(`维度 ${label(c.x)}`);
  const y = Array.isArray(c.y) ? c.y : [];
  if (y.length > 0) parts.push(`指标 ${y.map(label).join("、")}`);
  if (c.unit) parts.push(`单位 ${c.unit}`);
  return parts.join("，");
}

export function chartPagingIssue(chart?: Chart): string {
  const p = chart?.paging;
  if (!p?.enabled) return "";
  if (!p.cursorField?.trim()) return "请选择主键或唯一列";
  return "";
}
