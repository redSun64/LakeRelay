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
  "#2563eb",
  "#0d9488",
  "#d97706",
  "#7c3aed",
  "#e11d48",
  "#475569",
];

const fontFamily =
  '"Geist Variable","MiSans VF","MiSans","PingFang SC","HarmonyOS Sans SC","Microsoft YaHei",-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif';

function isNumericValue(v: unknown): boolean {
  if (typeof v === "number") return Number.isFinite(v);
  if (typeof v === "string" && v.trim() !== "") return Number.isFinite(Number(v));
  return false;
}

function formatNumber(v: unknown): string {
  const n = Number(v);
  if (!Number.isFinite(n)) return String(v ?? "—");
  return n.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
}

function formatWithUnit(v: unknown, unit: string): string {
  if (v == null || v === "") return "—";
  const num = formatNumber(v);
  if (!unit) return num;
  return unit === "%" ? `${num}%` : `${num} ${unit}`;
}

function readPct(row: Row | undefined): string | undefined {
  if (!row || row.pct == null || row.pct === "") return undefined;
  const n = Number(row.pct);
  if (!Number.isFinite(n)) return undefined;
  return `${Number.isInteger(n) ? n : n.toFixed(2).replace(/\.?0+$/, "")}%`;
}

function semanticColor(label: string): string | undefined {
  if (/(重大风险|\(红\)|红色)/.test(label)) return "#dc2626";
  if (/(较大风险|\(橙\)|橙色)/.test(label)) return "#ea580c";
  if (/(一般风险|\(黄\)|黄色)/.test(label)) return "#eab308";
  if (/(低风险|\(蓝\)|蓝色)/.test(label)) return "#2563eb";
  return undefined;
}

function gaugeColor(value: number, unit: string): string {
  if (unit !== "%") return palette[0];
  if (value >= 80) return "#0d9488";
  if (value >= 60) return "#d97706";
  return "#e11d48";
}

function renderTable(el: HTMLElement, c: Chart, rows: Row[], raw: boolean) {
  const keys = (raw ? Object.keys(rows[0] || {}) : [c.x, ...c.y]).filter(Boolean);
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
        td.className = numericCols.has(k) ? "num is-null" : "is-null";
      } else if (numericCols.has(k)) {
        td.textContent = formatNumber(val);
        td.className = "num";
      } else {
        const text = String(val);
        td.textContent = text;
        if (text.length > 24) td.title = text;
      }
    }
  }
  el.append(table);
}

function renderKpi(el: HTMLElement, c: Chart, rows: Row[]) {
  const metric = c.y[0];
  const lastRow = rows.at(-1) ?? {};
  const box = document.createElement("div");
  box.className = "kpi";

  const lbl = document.createElement("div");
  lbl.className = "kpi-label";
  lbl.textContent = metric;

  const main = document.createElement("div");
  main.className = "kpi-main";
  const val = document.createElement("strong");
  val.className = "kpi-value";
  const rawVal = lastRow[metric];
  val.textContent = rawVal == null || rawVal === "" ? "—" : formatNumber(rawVal);
  main.append(val);
  if (c.unit) {
    const unitEl = document.createElement("span");
    unitEl.className = "kpi-unit";
    unitEl.textContent = c.unit;
    main.append(unitEl);
  }
  box.append(lbl, main);

  // Surface up to 4 sibling numeric summary fields when the tool returns a single summary row.
  if (rows.length === 1) {
    const extras = Object.entries(lastRow)
      .filter(
        ([k, v]) =>
          k !== metric &&
          !/^(id|.*_id)$/i.test(k) &&
          v != null &&
          v !== "" &&
          isNumericValue(v),
      )
      .slice(0, 4);
    if (extras.length > 0) {
      const grid = document.createElement("div");
      grid.className = "kpi-sub";
      for (const [k, v] of extras) {
        const item = document.createElement("div");
        item.className = "kpi-item";
        const kEl = document.createElement("div");
        kEl.className = "kpi-item-label";
        kEl.textContent = k;
        kEl.title = k;
        const vEl = document.createElement("div");
        vEl.className = "kpi-item-value";
        vEl.textContent = /rate|pct/i.test(k)
          ? `${formatNumber(v)}%`
          : formatNumber(v);
        item.append(kEl, vEl);
        grid.append(item);
      }
      box.append(grid);
    }
  }
  el.append(box);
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
    renderTable(el, c, rows, raw);
    return;
  }
  const metric = c.y[0];
  if (c.kind === "number") {
    renderKpi(el, c, rows);
    return;
  }

  const plot = init(el);
  const dark = window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
  const fg = dark ? "#e2e8f0" : "#0f172a";
  const muted = dark ? "#94a3b8" : "#64748b";
  const split = dark ? "rgba(148,163,184,.15)" : "rgba(15,23,42,.08)";
  const showLegend = c.y.length > 1;
  const horizontal = c.kind === "row";
  const pie = c.kind === "pie" || c.kind === "ring";
  const funnel = c.kind === "funnel";
  const gauge = c.kind === "gauge";
  const scatter = c.kind === "scatter";
  const combo = c.kind === "combo";
  const stack = c.kind === "stack";
  const area = c.kind === "area";
  const isPct = c.unit === "%";
  const allValues = c.y.flatMap((k) =>
    rows.map((r) => Number(r[k])).filter((n) => Number.isFinite(n)),
  );
  const maxVal = allValues.length ? Math.max(...allValues) : 0;
  const pctMax = isPct && maxVal <= 100 ? 100 : undefined;
  const labels = rows.map((r) => String(r[c.x] ?? "—"));
  const hasLongLabels = labels.some((s) => s.length > 8);
  const singleSemantic =
    c.y.length === 1 && labels.some((s) => Boolean(semanticColor(s)));

  const tooltipBase = {
    renderMode: "richText" as const,
    confine: true,
    padding: [8, 12],
    backgroundColor: dark ? "#1e293b" : "#ffffff",
    borderColor: dark ? "#334155" : "#e2e8f0",
    borderWidth: 1,
    textStyle: { color: fg, fontSize: 12, fontFamily },
  };
  const axisTooltipFormatter = (params: unknown) => {
    const list = Array.isArray(params) ? params : [params];
    const first = list[0] as { axisValueLabel?: string; dataIndex?: number } | undefined;
    const header = first?.axisValueLabel ?? "";
    const row = typeof first?.dataIndex === "number" ? rows[first.dataIndex] : undefined;
    const pct = !isPct && c.y.length === 1 ? readPct(row) : undefined;
    const lines = header ? [header] : [];
    for (const item of list as Array<{ seriesName?: string; value?: unknown }>) {
      const valueText = formatWithUnit(item.value, c.unit);
      const suffix = pct ? `（${pct}）` : "";
      lines.push(showLegend && item.seriesName ? `${item.seriesName}: ${valueText}${suffix}` : `${valueText}${suffix}`);
    }
    return lines.join("\n");
  };

  const categoryAxis = {
    type: "category" as const,
    data: labels,
    inverse: horizontal,
    axisLabel: {
      color: muted,
      fontSize: 11.5,
      fontFamily,
      interval: horizontal ? 0 : rows.length > 10 ? "auto" : 0,
      width: horizontal ? 116 : hasLongLabels ? 78 : 96,
      overflow: "truncate" as const,
      ellipsis: "…",
      rotate: !horizontal && hasLongLabels && rows.length > 5 ? 20 : 0,
    },
    axisTick: { show: false },
    axisLine: { lineStyle: { color: split } },
  };
  const valueAxis = {
    type: "value" as const,
    name: isPct ? "" : c.unit,
    max: pctMax,
    boundaryGap: c.labels && !stack && !horizontal ? [0, "14%"] : undefined,
    nameTextStyle: { color: muted, fontSize: 11, fontFamily, padding: [0, 0, 4, 0] },
    axisLabel: {
      color: muted,
      fontSize: 11,
      fontFamily,
      formatter: isPct ? "{value}%" : undefined,
    },
    splitLine: { lineStyle: { color: split, type: "dashed" as const } },
  };
  const labelStyle = {
    show: c.labels,
    color: fg,
    fontSize: 11.5,
    fontWeight: 500,
    fontFamily,
    position: horizontal ? ("right" as const) : stack ? ("inside" as const) : ("top" as const),
    distance: 6,
    formatter: (p: { value?: unknown }) =>
      p.value == null ? "" : isPct ? `${formatNumber(p.value)}%` : formatNumber(p.value),
  };

  if (gauge) {
    const rawLast = Number(rows.at(-1)?.[metric] ?? 0);
    const val = Number.isFinite(rawLast) ? rawLast : 0;
    const max = isPct || (val >= 0 && val <= 100) ? 100 : Math.max(100, Math.ceil(val * 1.2));
    const color = gaugeColor(val, c.unit);
    plot.setOption({
      textStyle: { fontFamily },
      tooltip: {
        ...tooltipBase,
        formatter: () => `${metric}\n${formatWithUnit(val, c.unit)}`,
      },
      series: [
        {
          type: "gauge",
          name: metric,
          startAngle: 205,
          endAngle: -25,
          center: ["50%", "60%"],
          radius: "88%",
          min: 0,
          max,
          progress: { show: true, width: 14, roundCap: true, itemStyle: { color } },
          pointer: { show: false },
          axisLine: { roundCap: true, lineStyle: { width: 14, color: [[1, split]] } },
          axisTick: { show: false },
          splitLine: { show: false },
          axisLabel: { show: false },
          title: { show: true, offsetCenter: [0, "18%"], color: muted, fontSize: 12, fontFamily },
          detail: {
            valueAnimation: true,
            fontSize: 32,
            fontWeight: 600,
            fontFamily,
            color: fg,
            offsetCenter: [0, "-10%"],
            formatter: () => formatWithUnit(val, c.unit),
          },
          data: [{ value: val, name: metric }],
        },
      ],
    });
  } else if (funnel) {
    plot.setOption({
      textStyle: { fontFamily },
      color: palette,
      tooltip: {
        ...tooltipBase,
        trigger: "item",
        formatter: (p: { name?: string; value?: unknown; percent?: number }) =>
          `${p.name ?? ""}\n${formatWithUnit(p.value, c.unit)}`,
      },
      legend: { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 11.5, fontFamily } },
      series: [
        {
          type: "funnel",
          name: metric,
          top: 16,
          bottom: 36,
          left: "12%",
          width: "76%",
          gap: 3,
          itemStyle: { borderColor: dark ? "#0f172a" : "#ffffff", borderWidth: 1 },
          label: {
            show: true,
            color: "#ffffff",
            fontSize: 11.5,
            fontFamily,
            position: "inside",
            formatter: (p: { name?: string; value?: unknown }) =>
              `${p.name ?? ""}: ${formatWithUnit(p.value, c.unit)}`,
          },
          data: rows.map((r) => ({
            name: String(r[c.x] ?? "—"),
            value: Number(r[metric]),
          })),
        },
      ],
    });
  } else if (pie) {
    plot.setOption({
      textStyle: { fontFamily },
      color: palette,
      tooltip: {
        ...tooltipBase,
        trigger: "item",
        formatter: (p: { name?: string; value?: unknown; percent?: number }) =>
          `${p.name ?? ""}\n${formatWithUnit(p.value, c.unit)}（${p.percent ?? 0}%）`,
      },
      legend: { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 11.5, fontFamily } },
      series: [
        {
          type: "pie",
          name: metric,
          radius: c.kind === "ring" ? ["46%", "72%"] : "70%",
          center: ["50%", "44%"],
          itemStyle: {
            borderRadius: 4,
            borderColor: dark ? "#0f172a" : "#ffffff",
            borderWidth: 2,
          },
          label: {
            show: c.labels,
            color: fg,
            fontSize: 11.5,
            fontFamily,
            formatter: "{b} {d}%",
          },
          data: rows.map((r, i) => {
            const name = String(r[c.x] ?? "—");
            const color = semanticColor(name);
            return {
              name,
              value: Number(r[metric]),
              ...(color ? { itemStyle: { color } } : { itemStyle: { color: palette[i % palette.length] } }),
            };
          }),
        },
      ],
    });
  } else if (scatter) {
    plot.setOption({
      textStyle: { fontFamily },
      color: palette,
      tooltip: { ...tooltipBase, trigger: "item" },
      legend: showLegend ? { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 11.5, fontFamily } } : { show: false },
      grid: { top: 24, bottom: showLegend ? 38 : 12, left: 10, right: 24, containLabel: true },
      xAxis: {
        type: "value",
        name: c.x,
        nameTextStyle: { color: muted, fontSize: 11, fontFamily },
        axisLabel: { color: muted, fontSize: 11, fontFamily },
        splitLine: { lineStyle: { color: split, type: "dashed" } },
      },
      yAxis: valueAxis,
      series: c.y.map((k) => ({
        name: k,
        type: "scatter",
        symbolSize: 10,
        label: { show: c.labels, color: fg, position: "top", fontSize: 11, fontFamily },
        data: rows.map((r) => [
          r[c.x] == null ? null : Number(r[c.x]),
          r[k] == null ? null : Number(r[k]),
        ]),
      })),
    });
  } else if (combo) {
    const lineMetric = c.y[c.y.length - 1];
    plot.setOption({
      textStyle: { fontFamily },
      color: palette,
      tooltip: { ...tooltipBase, trigger: "axis", formatter: axisTooltipFormatter },
      legend: showLegend ? { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 11.5, fontFamily } } : { show: false },
      grid: { top: 28, bottom: showLegend ? 38 : 12, left: 8, right: 10, containLabel: true },
      xAxis: categoryAxis,
      yAxis: [
        valueAxis,
        {
          type: "value",
          name: lineMetric,
          nameTextStyle: { color: muted, fontSize: 11, fontFamily },
          axisLabel: { color: muted, fontSize: 11, fontFamily },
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
          symbolSize: 6,
          label: { show: c.labels, color: fg, position: "top", fontSize: 11, fontFamily },
          barMaxWidth: 34,
          itemStyle: isLine ? undefined : { borderRadius: [5, 5, 0, 0] },
          data: rows.map((r) => (r[k] == null ? null : Number(r[k]))),
        };
      }),
    });
  } else {
    const isBar = c.kind !== "line" && !area;
    const barRadius = horizontal ? [0, 5, 5, 0] : [5, 5, 0, 0];
    plot.setOption({
      textStyle: { fontFamily },
      color: palette,
      tooltip: {
        ...tooltipBase,
        trigger: "axis",
        axisPointer: {
          type: isBar ? "shadow" : "line",
          shadowStyle: { color: dark ? "rgba(148,163,184,.08)" : "rgba(15,23,42,.04)" },
        },
        formatter: axisTooltipFormatter,
      },
      legend: showLegend ? { bottom: 0, type: "scroll", textStyle: { color: muted, fontSize: 11.5, fontFamily } } : { show: false },
      grid: {
        top: isBar && c.labels && !horizontal ? 28 : 18,
        bottom: showLegend ? 38 : 10,
        left: horizontal ? 8 : 6,
        right: horizontal ? (c.labels ? 48 : 22) : 14,
        containLabel: true,
      },
      xAxis: horizontal ? valueAxis : categoryAxis,
      yAxis: horizontal ? categoryAxis : valueAxis,
      series: c.y.map((k, sIdx) => ({
        name: k,
        type: c.kind === "line" || area ? "line" : "bar",
        smooth: c.smooth,
        symbolSize: 6,
        lineStyle: c.kind === "line" || area ? { width: 2.2 } : undefined,
        ...(area ? { areaStyle: { opacity: dark ? 0.2 : 0.14 } } : {}),
        ...(stack ? { stack: "total" } : {}),
        ...(isBar && !stack ? { itemStyle: { borderRadius: barRadius } } : {}),
        emphasis: { focus: showLegend ? "series" : "none" },
        label: labelStyle,
        barMaxWidth: horizontal ? 24 : 36,
        data: rows.map((r, i) => {
          const val = r[k] == null ? null : Number(r[k]);
          if (singleSemantic && isBar) {
            const sem = semanticColor(labels[i]);
            return { value: val, itemStyle: { color: sem ?? palette[sIdx % palette.length], borderRadius: barRadius } };
          }
          return val;
        }),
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
