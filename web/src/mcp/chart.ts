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
  "#139b88",
  "#e89239",
  "#628ade",
  "#a384c7",
  "#db657a",
  "#82a24e",
];

export function paint(el: HTMLElement, c: Chart, rows: Row[], raw = false) {
  el.replaceChildren();
  const error = raw ? "" : issue(c, rows);
  if (error && !raw) {
    el.textContent = error;
    return;
  }
  if (raw || c.kind === "table") {
    const keys = raw ? Object.keys(rows[0] || {}) : [c.x, ...c.y];
    const table = document.createElement("table");
    for (const r of [null, ...rows]) {
      const tr = table.insertRow();
      for (const k of keys) {
        const td = document.createElement(r ? "td" : "th");
        td.textContent = r ? String(r[k] ?? "—") : k;
        tr.append(td);
      }
    }
    el.append(table);
    return;
  }
  const metric = c.y[0];
  if (c.kind === "number") {
    const box = document.createElement("div");
    box.style.cssText =
      "display:grid;place-content:center;text-align:center;height:100%;gap:12px";
    box.textContent = metric + " · 最后一行";
    const val = document.createElement("strong");
    val.style.fontSize = "40px";
    val.textContent = String(rows.at(-1)?.[metric] ?? "—") + c.unit;
    box.append(val);
    el.append(box);
    return;
  }
  const plot = init(el);
  const fg = getComputedStyle(el).color;
  const horizontal = c.kind === "row";
  const pie = c.kind === "pie" || c.kind === "ring";
  const funnel = c.kind === "funnel";
  const gauge = c.kind === "gauge";
  const scatter = c.kind === "scatter";
  const combo = c.kind === "combo";
  const stack = c.kind === "stack";
  const area = c.kind === "area";

  const group = {
    type: "category",
    data: rows.map((r) => String(r[c.x] ?? "—")),
    axisLabel: { color: fg, hideOverlap: true },
    axisTick: { show: false },
    axisLine: { show: false },
  };
  const measure = {
    type: "value",
    name: c.unit,
    axisLabel: { color: fg },
    splitLine: { lineStyle: { color: "#8883", type: "dashed" } },
  };
  const label = {
    show: c.labels,
    color: fg,
    position: horizontal ? "right" : stack ? "inside" : "top",
  };

  if (gauge) {
    const last = Number(rows.at(-1)?.[metric] ?? 0);
    const max =
      c.unit === "%" || (last >= 0 && last <= 100)
        ? 100
        : Math.max(100, Math.ceil(last * 1.2));
    plot.setOption({
      color: palette,
      tooltip: { renderMode: "richText", confine: true },
      series: [
        {
          type: "gauge",
          name: metric,
          min: 0,
          max,
          progress: { show: true, width: 14 },
          axisLine: { lineStyle: { width: 14, color: [[1, "#8883"]] } },
          axisTick: { show: false },
          splitLine: { length: 8, lineStyle: { width: 1.5, color: "#8886" } },
          axisLabel: { color: fg, distance: 20 },
          title: { show: true, offsetCenter: [0, "70%"], color: fg, fontSize: 13 },
          detail: {
            valueAnimation: true,
            fontSize: 28,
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
      tooltip: { trigger: "item", renderMode: "richText", confine: true },
      legend: { bottom: 0, type: "scroll", textStyle: { color: fg } },
      series: [
        {
          type: "funnel",
          name: metric + c.unit,
          top: 24,
          bottom: 48,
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
      tooltip: { trigger: "item", renderMode: "richText", confine: true },
      legend: { bottom: 0, type: "scroll", textStyle: { color: fg } },
      series: [
        {
          type: "pie",
          name: metric + c.unit,
          radius: c.kind === "ring" ? ["39%", "65%"] : "65%",
          center: ["50%", "45%"],
          label: { show: c.labels, color: fg, formatter: "{b} {d}%" },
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
      tooltip: { trigger: "item", renderMode: "richText", confine: true },
      legend: { bottom: 0, type: "scroll", textStyle: { color: fg } },
      grid: { top: 36, bottom: 52, left: 48, right: 40, containLabel: true },
      xAxis: {
        type: "value",
        name: c.x,
        axisLabel: { color: fg },
        splitLine: { lineStyle: { color: "#8883", type: "dashed" } },
      },
      yAxis: measure,
      series: c.y.map((k) => ({
        name: k,
        type: "scatter",
        symbolSize: 10,
        label: { show: c.labels, color: fg, position: "top" },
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
      tooltip: { trigger: "axis", renderMode: "richText", confine: true },
      legend: { bottom: 0, type: "scroll", textStyle: { color: fg } },
      grid: { top: 36, bottom: 52, left: 48, right: 48, containLabel: true },
      xAxis: group,
      yAxis: [
        measure,
        {
          type: "value",
          name: lineMetric,
          axisLabel: { color: fg },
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
          label: { show: c.labels, color: fg, position: "top" },
          barMaxWidth: 42,
          data: rows.map((r) => (r[k] == null ? null : Number(r[k]))),
        };
      }),
    });
  } else {
    plot.setOption({
      color: palette,
      tooltip: { trigger: "axis", renderMode: "richText", confine: true },
      legend: { bottom: 0, type: "scroll", textStyle: { color: fg } },
      grid: { top: 36, bottom: 52, left: 48, right: 40, containLabel: true },
      xAxis: horizontal ? measure : group,
      yAxis: horizontal ? group : measure,
      series: c.y.map((k) => ({
        name: k,
        type: c.kind === "line" || area ? "line" : "bar",
        smooth: c.smooth,
        ...(area ? { areaStyle: { opacity: 0.2 } } : {}),
        ...(stack ? { stack: "total" } : {}),
        label,
        barMaxWidth: 46,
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
