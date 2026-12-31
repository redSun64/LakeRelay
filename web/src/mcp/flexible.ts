import {
  fieldLabel,
  fields,
  issue,
  noX,
  single,
  type Chart,
  type Kind,
  type Row,
} from "./schema.ts";

export const FLEXIBLE_KINDS: Kind[] = [
  "bar",
  "row",
  "line",
  "area",
  "pie",
  "ring",
  "stack",
  "combo",
  "scatter",
  "funnel",
  "number",
  "gauge",
  "table",
];

function buildCandidate(
  base: Chart,
  rows: Row[],
  kind: Kind,
  metricOverride = "",
): Chart | null {
  if (kind === "table") {
    return { ...base, kind: "table" };
  }
  const { keys, numbers } = fields(rows);
  if (!numbers.length) return null;

  const nonNumbers = keys.filter((k) => !numbers.includes(k));
  const defaultX =
    kind === "scatter"
      ? numbers.includes(base.x)
        ? base.x
        : numbers[0]
      : base.x && keys.includes(base.x) && !numbers.includes(base.x)
        ? base.x
        : nonNumbers[0] ?? (base.x && keys.includes(base.x) ? base.x : "");

  if (kind === base.kind && !metricOverride && !issue(base, rows)) {
    return { ...base };
  }

  const validYPool = numbers.filter((k) => noX(kind) || k !== defaultX);
  const pickedOverride =
    metricOverride && validYPool.includes(metricOverride) ? metricOverride : "";
  const baseY = (Array.isArray(base.y) ? base.y : []).filter((k) =>
    validYPool.includes(k),
  );

  let y: string[];
  if (pickedOverride) {
    y = [pickedOverride];
  } else if (single(kind)) {
    y = [baseY[0] ?? validYPool[0] ?? ""].filter(Boolean);
  } else {
    y = baseY.length ? baseY : validYPool;
  }

  const candidate: Chart = {
    ...base,
    kind,
    x: noX(kind) ? "" : defaultX,
    y,
  };
  return issue(candidate, rows) ? null : candidate;
}

export function compatibleCharts(
  base: Chart,
  rows: Row[],
  metricOverride = "",
): { charts: Chart[]; metrics: Array<{ key: string; label: string }> } {
  if (!rows.length) return { charts: [], metrics: [] };
  const { keys, numbers } = fields(rows);
  const charts: Chart[] = [];
  for (const kind of FLEXIBLE_KINDS) {
    const c = buildCandidate(base, rows, kind, metricOverride);
    if (c) charts.push(c);
  }
  const nonNumbers = keys.filter((k) => !numbers.includes(k));
  const xForMetrics =
    base.x && keys.includes(base.x) ? base.x : (nonNumbers[0] ?? "");
  const metricKeys = numbers.filter((k) => !xForMetrics || k !== xForMetrics);
  const metrics = (metricKeys.length > 1 ? metricKeys : numbers).map((k) => ({
    key: k,
    label: fieldLabel(base, k),
  }));
  return { charts, metrics };
}
