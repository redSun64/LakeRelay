export const types = {
  line: "折线图",
  bar: "柱状图",
  row: "条形图",
  pie: "饼图",
  ring: "环形图",
  number: "指标卡",
  table: "表格",
};
export type Kind = keyof typeof types;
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
  revision: number;
  updatedAt?: string;
};
export type Row = Record<string, string | number | boolean | null>;
export const single = (k: Kind) => ["number", "pie", "ring"].includes(k);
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
  if (c.kind !== "number" && !keys.includes(c.x)) return "请选择有效的维度字段";
  if (
    (!c.y.length && c.kind !== "table") ||
    c.y.some((k) => !(c.kind === "table" ? keys : numbers).includes(k))
  )
    return c.kind === "table" ? "请选择展示字段" : "请选取有效的数值字段";
  if (c.kind !== "number" && c.y.includes(c.x)) return "维度与指标不能相同";
  if (
    ["pie", "ring"].includes(c.kind) &&
    (rows.some((r) => Number(r[c.y[0]]) < 0) ||
      !rows.some((r) => Number(r[c.y[0]]) > 0))
  )
    return "占比图需要非负数值且总和大于零";
  return "";
}
