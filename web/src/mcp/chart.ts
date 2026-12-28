import { init, use } from "echarts/core";
import {
  LineChart,
  BarChart,
  PieChart,
  ScatterChart,
  FunnelChart,
  GaugeChart,
} from "echarts/charts";
import {
  GridComponent,
  LegendComponent,
  TooltipComponent,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
use([
  LineChart,
  BarChart,
  PieChart,
  ScatterChart,
  FunnelChart,
  GaugeChart,
  GridComponent,
  LegendComponent,
  TooltipComponent,
  CanvasRenderer,
]);
import { issue, type Chart, type Row } from "./schema";

const palette = [
  "#3b6cf5",
  "#14b8a6",
  "#f59e0b",
  "#8b5cf6",
  "#ef6b7a",
  "#5b9a5b",
];

function isNumericValue(v: unknown): boolean {
  if (typeof v === "number") return Number.isFinite(v);
  if (typeof v === "string" && v.trim() !== "") return Number.isFinite(Number(v));
  return false;
}

function formatNumber(v: unknown): string {
  const n = Number(v);
  if (!Number.isFinite(n)) return String(v ?? "—");
  return n.toLocaleString("zh-CN");
}

function readPct(row: Row | undefined): string | undefined {
  if (!row || row.pct == null || row.pct === "") return undefined;
  const n = Number(row.pct);
  if (!Number.isFinite(n)) return undefined;
  return `${Number.isInteger(n) ? n : n.toFixed(2).replace(/\.?0+$/, "")}%`;
}

export function paint(el: HTMLElement, c: Chart, rows: Row[], raw = false) {
  el.replaceChildren();
  const error = raw ? "" : issue(c, rows);
  if (error && !raw) {
    el.classList.add("is-empty");
    el.textContent = error;
    return;
  }
  if (raw || c.kind === "table") {
    const keys = raw ? Object.keys(rows[0] || {}) : [c.x, ...c.y];
    const numericCols = new Set(
      keys.filter(
        (k) =>
          rows.some((r) => isNumericValue(r[k])) &&
          rows.every((r) => r[k] == null || r[k] === "" || isNumericValue(r[k])),
      ),
    );
    const table = document.createElement("table");
    const thead = table.createTHead();
    const headRow = thead.insertRow();
    for (const k of keys) {
      const th = document.createElement("th");
      th.textContent = k;
      if (numericCols.has(k)) th.className = "num";
      headRow.append(th);
    }
    const tbody = table.createTBody();
    for (const r of rows) {
      const tr = tbody.insertRow();
      for (const k of keys) {
        const td = tr.insertCell();
        const val = r[k];
        if (val == null || val === "") {
          td.textContent = "—";
        } else if (numericCols.has(k)) {
          td.textContent = formatNumber(val);
        } else {
          td.textContent = String(val);
        }
        if (numericCols.has(k)) td.className = "num";
      }
    }
    el.append(table);
    return;
  }
  const metric = c.y[0];
  if (c.kind === "number") {
    const box = document.createElement("div");
    box.className = "kpi";
    const lbl = document.createElement("div");
    lbl.className = "kpi-label";
    lbl.textContent = metric;
    const val = document.createElement("strong");
    val.className = "kpi-value";
    const rawVal = rows.at(-1)?.[metric];
    val.textContent = (rawVal == null ? "—" : formatNumber(rawVal)) + (c.unit ? ` ${c.unit}` : "");
    box.append(lbl, val);
    el.append(box);
    return;
  }
  const plot = init(el);
  const dark = window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
  const fg = dark ? "#e2e8f0" : "#0f172a";
  const muted = dark ? "#94a3b8" : "#64748b";
  const split = dark ? "rgba(148,163,184,.16)" : "rgba(15,23,42,.08)";
  const showLegend = c.y.length > 1;
  const horizontal = c.kind === "row";
  const pie = c.kind === "pie" || c.kind === "ring";
  const funnel = c.kind === "funnel";
  const gauge = c.kind === "gauge";
  const scatter = c.kind === "scatter";
  const combo = c.kind === "combo";
  const stack = c.kind === "stack";
  const area = c.kind === "area";
  const tooltipBase = {
    renderMode: "richText" as const,
    confine: true,
    backgroundColor: dark ? "#1e293b" : "#ffffff",
    borderColor: dark ? "#334155" : "#e2e8f0",
    borderWidth: 1,
    textStyle: { color: fg, fontSize: 12 },
  };
  const axisTooltipFormatter = (params: unknown) => {
    const list = Array.isArray(params) ? params : [params];
    const first = list[0] as { axisValueLabel?: string; dataIndex?: number } | undefined;
    const header = first?.axisValueLabel ?? "";
    const row = typeof first?.dataIndex === "number" ? rows[first.dataIndex] : undefined;
    const pct = c.y.length === 1 ? readPct(row) : undefined;
    const lines = header ? [header] : [];
    for (const item of list as Array<{ seriesName?: string; value?: unknown }>) {
      const valueText =
        item.value == null ? "—" : `${formatNumber(item.value)}${c.unit ? ` ${c.unit}` : ""}`;
      const suffix = pct ? `（${pct}）` : "";
      lines.push(showLegend && item.seriesName ? `${item.seriesName}: ${valueText}${suffix}` : `${valueText}${suffix}`);
    }
    return lines.join("\n");
  };

  const group = {
    type: "category",
    data: rows.map((r) => String(r[c.x] ?? "—")),
    axisLabel: { color: muted, fontSize: 12, hideOverlap: true },
    axisTick: { show: false },
    axisLine: { lineStyle: { color: split } },
  };
  const measure = {
    type: "value",
    name: c.unit,
    nameTextStyle: { color: muted, fontSize: 11, padding: [0, 0, 4, 0] },
    axisLabel: { color: muted, fontSize: 11 },
    splitLine: { lineStyle: { color: split, type: "dashed" } },
  };
  const label = {
    show: c.labels,
    color: fg,
    fontSize: 12,
    fontWeight: 500,
    position: horizontal ? "right" : stack ? "inside" : "top",
    formatter: (p: { value?: unknown }) => (p.value == null ? "" : formatNumber(p.value)),
  };

  if (gauge) {
    const last = Number(rows.at(-1)?.[metric] ?? 0);
    const max =
      c.unit === "%" || (last >= 0 && last <= 100)
        ? 100
        : Math.max(100, Math.ceil(last * 1.2));
    plot.setOption({
      color: palette,
      tooltip: tooltipBase,
      series: [
        {
          type: "gauge",
          name: metric,
          min: 0,
          max,
          progress: { show: true, width: 14, roundCap: true },
          axisLine: { roundCap: true, lineStyle: { width: 14, color: [[1, split]] } },
          axisTick: { show: false },
          splitLine: { length: 8, lineStyle: { width: 1.5, color: muted } },
          axisLabel: { color: muted, distance: 20 },
          title: { show: true, offsetCenter: [0, "70%"], color: muted, fontSize: 13 },
          detail: {
            valueAnimation: true,
            fontSize: 28,
            fontWeight: 600,
            color: fg,
            offsetCenter: [0, "45%"],
            formatter: `{value}${c.unit}`,
          },
          data: [{ value: Number.isFinite(last) ? last : 0, name: metric }],
        },
      ],
    });
  } else if (funnel) {
    plot.setOption({
      color: palette,
      tooltip: { ...tooltipBase, trigger: "item" },
      legend: { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 12 } },
      series: [
        {
          type: "funnel",
          name: metric + c.unit,
          top: 20,
          bottom: 44,
          left: "12%",
          width: "76%",
          gap: 3,
          label: { show: c.labels || true, color: fg, position: "inside", formatter: `{b}: {c}${c.unit}` },
          data: rows.map((r) => ({
            name: String(r[c.x] ?? "—"),
            value: Number(r[metric]),
          })),
        },
      ],
    });
  } else if (pie) {
    plot.setOption({
      color: palette,
      tooltip: { ...tooltipBase, trigger: "item" },
      legend: { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 12 } },
      series: [
        {
          type: "pie",
          name: metric + c.unit,
          radius: c.kind === "ring" ? ["42%", "68%"] : "66%",
          center: ["50%", "44%"],
          itemStyle: { borderRadius: 4, borderColor: dark ? "#0f172a" : "#ffffff", borderWidth: 2 },
          label: { show: c.labels, color: fg, fontSize: 12, formatter: "{b} {d}%" },
          data: rows.map((r) => ({
            name: String(r[c.x] ?? "—"),
            value: Number(r[metric]),
          })),
        },
      ],
    });
  } else if (scatter) {
    plot.setOption({
      color: palette,
      tooltip: { ...tooltipBase, trigger: "item" },
      legend: showLegend ? { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 12 } } : { show: false },
      grid: { top: 28, bottom: showLegend ? 44 : 18, left: 16, right: 28, containLabel: true },
      xAxis: {
        type: "value",
        name: c.x,
        nameTextStyle: { color: muted, fontSize: 11 },
        axisLabel: { color: muted, fontSize: 11 },
        splitLine: { lineStyle: { color: split, type: "dashed" } },
      },
      yAxis: measure,
      series: c.y.map((k) => ({
        name: k,
        type: "scatter",
        symbolSize: 10,
        label: { show: c.labels, color: fg, position: "top", fontSize: 11 },
        data: rows.map((r) => [
          r[c.x] == null ? null : Number(r[c.x]),
          r[k] == null ? null : Number(r[k]),
        ]),
      })),
    });
  } else if (combo) {
    const lineMetric = c.y[c.y.length - 1];
    plot.setOption({
      color: palette,
      tooltip: { ...tooltipBase, trigger: "axis", formatter: axisTooltipFormatter },
      legend: showLegend ? { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 12 } } : { show: false },
      grid: { top: 32, bottom: showLegend ? 44 : 18, left: 16, right: 16, containLabel: true },
      xAxis: group,
      yAxis: [
        measure,
        {
          type: "value",
          name: lineMetric,
          nameTextStyle: { color: muted, fontSize: 11 },
          axisLabel: { color: muted, fontSize: 11 },
          splitLine: { show: false },
        },
      ],
      series: c.y.map((k, idx) => {
        const isLine = idx === c.y.length - 1;
        return {
          name: k,
          type: isLine ? "line" : "bar",
          yAxisIndex: isLine ? 1 : 0,
          smooth: isLine ? c.smooth : false,
          label: { show: c.labels, color: fg, position: "top", fontSize: 11 },
          barMaxWidth: 38,
          itemStyle: isLine ? undefined : { borderRadius: [6, 6, 0, 0] },
          data: rows.map((r) => (r[k] == null ? null : Number(r[k]))),
        };
      }),
    });
  } else {
    const isBar = c.kind !== "line" && !area;
    const barRadius = horizontal ? [0, 6, 6, 0] : [6, 6, 0, 0];
    plot.setOption({
      color: palette,
      tooltip: { ...tooltipBase, trigger: "axis", axisPointer: { type: isBar ? "shadow" : "line" }, formatter: axisTooltipFormatter },
      legend: showLegend ? { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 12 } } : { show: false },
      grid: { top: 28, bottom: showLegend ? 44 : 16, left: 16, right: horizontal ? 36 : 20, containLabel: true },
      xAxis: horizontal ? measure : group,
      yAxis: horizontal ? group : measure,
      series: c.y.map((k) => ({
        name: k,
        type: c.kind === "line" || area ? "line" : "bar",
        smooth: c.smooth,
        ...(area ? { areaStyle: { opacity: 0.16 } } : {}),
        ...(stack ? { stack: "total" } : {}),
        ...(isBar && !stack ? { itemStyle: { borderRadius: barRadius } } : {}),
        label,
        barMaxWidth: 38,
        data: rows.map((r) => (r[k] == null ? null : Number(r[k]))),
      })),
    });
  }

  const watch = new ResizeObserver(() => plot.resize());
  watch.observe(el);
  return () => {
    watch.disconnect();
    plot.dispose();
  };
}
