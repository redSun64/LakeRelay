import { init, use } from "echarts/core";
import { LineChart, BarChart, PieChart } from "echarts/charts";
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
  GridComponent,
  LegendComponent,
  TooltipComponent,
  CanvasRenderer,
]);
import { issue, type Chart, type Row } from "./schema";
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
  const horizontal = c.kind === "row",
    pie = ["pie", "ring"].includes(c.kind);
  const fg = getComputedStyle(el).color;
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
    position: horizontal ? "right" : "top",
  };
  plot.setOption({
    color: ["#139b88", "#e89239", "#628ade", "#a384c7", "#db657a", "#82a24e"],
    tooltip: {
      trigger: pie ? "item" : "axis",
      renderMode: "richText",
      confine: true,
    },
    legend: { bottom: 0, type: "scroll", textStyle: { color: fg } },
    ...(pie
      ? {}
      : {
          grid: {
            top: 36,
            bottom: 52,
            left: 48,
            right: 40,
            containLabel: true,
          },
          xAxis: horizontal ? measure : group,
          yAxis: horizontal ? group : measure,
        }),
    series: pie
      ? [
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
        ]
      : c.y.map((k) => ({
          name: k,
          type: c.kind === "line" ? "line" : "bar",
          smooth: c.smooth,
          label,
          barMaxWidth: 46,
          data: rows.map((r) => (r[k] == null ? null : Number(r[k]))),
        })),
  });
  const watch = new ResizeObserver(() => plot.resize());
  watch.observe(el);
  return () => {
    watch.disconnect();
    plot.dispose();
  };
}
