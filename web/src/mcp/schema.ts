export const types = {
  line: "折线图",
  area: "面积图",
  stack: "堆叠柱状图",
  scatter: "散点图",
  bar: "柱状图",
  row: "条形图",
  combo: "双轴图",
  funnel: "漏斗图",
  pie: "饼图",
  ring: "环形图",
  number: "指标卡",
  gauge: "仪表盘",
  table: "表格",
};
export type Kind = keyof typeof types;

export const groups: Array<{
  title: string;
  items: Array<{ kind: Kind; hint: string }>;
}> = [
  {
    title: "趋势与分布",
    items: [
      { kind: "line", hint: "时间趋势" },
      { kind: "area", hint: "趋势面积" },
      { kind: "stack", hint: "构成堆叠" },
      { kind: "scatter", hint: "相关性分析" },
    ],
  },
  {
    title: "分类与排名",
    items: [
      { kind: "bar", hint: "分组比较" },
      { kind: "row", hint: "分类排名" },
      { kind: "combo", hint: "柱线双轴" },
      { kind: "funnel", hint: "转化漏斗" },
    ],
  },
  {
    title: "占比与层级",
    items: [
      { kind: "pie", hint: "构成占比" },
      { kind: "ring", hint: "占比对比" },
    ],
  },
  {
    title: "指标与明细",
    items: [
      { kind: "number", hint: "单个数值" },
      { kind: "gauge", hint: "目标达成" },
      { kind: "table", hint: "明细数据" },
    ],
  },
];

export type ChartPaging = {
  enabled: boolean;
  cursorField?: string;
};

export type Chart = {
  id: string;
  toolId: string;
  name: string;
  kind: Kind;
  x: string;
  y: string[];
  unit: string;
  smooth: boolean;
  labels: boolean;
  fieldLabels?: Record<string, string>;
  paging?: ChartPaging;
  revision: number;
  updatedAt?: string;
};
export function fieldLabel(c: Pick<Chart, "fieldLabels">, key: string): string {
  const mapped = c.fieldLabels?.[key]?.trim();
  return mapped || key;
}
// 兼容历史缓存中 chart.y 为 null/缺失的情况，统一归一化为字符串数组。
export function normalizeChart(c: Chart): Chart {
  if (Array.isArray(c.y)) return c;
  return { ...c, y: [] };
}
export type Row = Record<string, string | number | boolean | null>;
export const noX = (k: Kind) => k === "number" || k === "gauge";
export const single = (k: Kind) =>
  ["number", "gauge", "pie", "ring", "funnel"].includes(k);
const numeric = (v: unknown) =>
  typeof v === "number"
    ? Number.isFinite(v)
    : typeof v === "string" && v.trim() !== "" && Number.isFinite(Number(v));
export function fields(rows: Row[]) {
  const keys = Object.keys(rows[0] || {});
  const numbers = keys.filter(
    (k) =>
      rows.some((r) => numeric(r[k])) &&
      rows.every((r) => r[k] == null || numeric(r[k])),
  );
  return { keys, numbers };
}
export function issue(c: Chart, rows: Row[]) {
  if (!rows.length) return "查询未返回数据，请调整参数后重新运行";
  const { keys, numbers } = fields(rows);
  const y = Array.isArray(c.y) ? c.y : [];
  if (!noX(c.kind) && !keys.includes(c.x)) return "请选择有效的维度字段";
  if (c.kind === "scatter" && !numbers.includes(c.x))
    return "散点图的 X 轴需要数值字段";
  if (
    (!y.length && c.kind !== "table") ||
    y.some((k) => !(c.kind === "table" ? keys : numbers).includes(k))
  )
    return c.kind === "table" ? "请选择展示字段" : "请选取有效的数值字段";
  if (c.kind === "combo" && y.length < 2)
    return "双轴图至少需要两个数值指标字段";
  if (!noX(c.kind) && y.includes(c.x)) return "维度与指标不能相同";
  if (
    ["pie", "ring", "funnel"].includes(c.kind) &&
    (rows.some((r) => Number(r[y[0]]) < 0) ||
      !rows.some((r) => Number(r[y[0]]) > 0))
  )
    return "该图表需要非负数值且总和大于零";
  return "";
}
