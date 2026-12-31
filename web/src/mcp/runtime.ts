import { App } from "@modelcontextprotocol/ext-apps/app-with-deps";
import { issue, normalizeChart, types, type Chart, type Row } from "./schema";
import { compatibleCharts } from "./flexible";
import { paint } from "./chart";

type PagingMode = "cursor" | "offset" | "page" | "local";
type RuntimeMeta = {
  toolName?: string;
  paging?: {
    mode: PagingMode;
    cursorParam?: string;
    cursorField?: string;
    offsetParam?: string;
    pageParam?: string;
    limitParam?: string;
  };
};

const initialConfig: Chart = normalizeChart(
  JSON.parse(document.getElementById("config")!.textContent!),
);
let config = initialConfig;
const runtimeEl = document.getElementById("runtime");
const runtimeMeta: RuntimeMeta = runtimeEl?.textContent
  ? JSON.parse(runtimeEl.textContent)
  : { paging: { mode: "local" } };

const host = document.getElementById("plot")!;
const meta = document.getElementById("meta")!;
const notice = document.getElementById("notice")!;
const switcher = document.getElementById("view-switch")!;
const kindBar = document.getElementById("kind-bar")!;
const kindSwitch = document.getElementById("kind-switch")!;
const metricSelect = document.getElementById("metric-select") as HTMLSelectElement;
const pager = document.getElementById("pager")!;
const buttons = Array.from(switcher.querySelectorAll<HTMLButtonElement>("button[data-mode]"));

const isZh = (() => {
  try {
    const qp = new URLSearchParams(location.search).get("lang")?.toLowerCase();
    if (qp) return qp.startsWith("zh");
  } catch {
    // ignore URL errors
  }
  return (navigator.language || "").toLowerCase().startsWith("zh");
})();
const txt = (en: string, zh: string) => (isZh ? zh : en);
document.documentElement.lang = isZh ? "zh-CN" : "en";
switcher.setAttribute("aria-label", txt("View switch", "视图切换"));
for (const b of buttons) {
  b.textContent = b.dataset.mode === "table" ? txt("Table", "数据") : txt("Chart", "图表");
}
host.textContent = txt("Waiting for tool result…", "等待工具返回数据…");
kindSwitch.setAttribute("aria-label", txt("Chart type", "图表类型"));
metricSelect.setAttribute("aria-label", txt("Metric field", "指标字段"));
const EN_TYPES: Record<Chart["kind"], string> = {
  line: "Line",
  area: "Area",
  stack: "Stacked",
  scatter: "Scatter",
  bar: "Bar",
  row: "Horizontal",
  combo: "Combo",
  funnel: "Funnel",
  pie: "Pie",
  ring: "Donut",
  number: "KPI",
  gauge: "Gauge",
  table: "Table",
};

document.querySelector("h3")!.textContent = config.name;
const app = new App({ name: "LakeRelay", version: "1.0.0" }, {});
let dispose: (() => void) | undefined;

type StructuredResult = {
  chart?: Chart;
  rows?: unknown;
  truncated?: unknown;
  nextCursor?: unknown;
  next_cursor?: unknown;
  hasMore?: unknown;
  has_more?: unknown;
  total?: unknown;
};

let lastArgs: Record<string, unknown> = {};
let allRows: Row[] = [];
let currentTruncated = false;
let currentNextCursor: string | number | undefined;
let currentHasMore = false;
let currentTotal: number | undefined;

// Paging state
let localPage = 1;
let localPageSize = 10;
let serverPageIndex = 0; // 0-based page count
let cursorStack: Array<string | number | undefined> = [];
let currentCursor: string | number | undefined;
let serverBusy = false;
let serverError = "";
let serverDisabled = false;
let showRawMode = config.kind === "table";
let autoTableMode = false;
let activeChart = config;
let metricOverride = "";
let availableCharts: Chart[] = [];
let availableMetrics: Array<{ key: string; label: string }> = [];

function readPositiveInt(v: unknown, fallback: number): number {
  const n = Number(v);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : fallback;
}

function getPaging() {
  return runtimeMeta.paging ?? { mode: "local" as PagingMode };
}

function canServerPage(): boolean {
  const p = getPaging();
  return (
    !serverDisabled &&
    Boolean(runtimeMeta.toolName) &&
    (p.mode === "cursor" || p.mode === "offset" || p.mode === "page")
  );
}

function extractNextCursor(sc: StructuredResult, rows: Row[]): string | number | undefined {
  if (typeof sc.nextCursor === "string" || typeof sc.nextCursor === "number") {
    return sc.nextCursor === "" ? undefined : sc.nextCursor;
  }
  if (typeof sc.next_cursor === "string" || typeof sc.next_cursor === "number") {
    return sc.next_cursor === "" ? undefined : sc.next_cursor;
  }
  const p = getPaging();
  if (p.mode !== "cursor" || !p.cursorField || !rows.length) return undefined;
  const last = rows[rows.length - 1];
  const candidate = last[p.cursorField];
  if (typeof candidate === "string" || typeof candidate === "number") {
    return candidate === "" ? undefined : candidate;
  }
  return undefined;
}

function setEmpty(text: string) {
  host.className = "is-empty";
  host.textContent = text;
}

function updateButtons(raw: boolean) {
  for (const button of buttons) {
    const active = (button.dataset.mode === "table") === raw;
    button.setAttribute("aria-pressed", String(active));
  }
}

function plotClass(showTable: boolean) {
  if (showTable) return "is-table";
  if (activeChart.kind === "number") return "is-kpi";
  if (activeChart.kind === "gauge") return "is-gauge";
  return "";
}

function syncHeader(rows: Row[], showTable: boolean) {
  const isSingleKpi = !showTable && activeChart.kind === "number" && rows.length === 1;
  if (isSingleKpi) {
    meta.hidden = true;
    return;
  }
  const parts = [txt(`${rows.length} rows`, `${rows.length} 条记录`)];
  if (!showTable && activeChart.unit) parts.push(txt(`Unit: ${activeChart.unit}`, `单位 ${activeChart.unit}`));
  if (currentTruncated) parts.push(txt("Truncated", "已截断"));
  meta.textContent = parts.join(" · ");
  meta.hidden = false;
}

function renderToolbar(showTable: boolean) {
  kindSwitch.replaceChildren();
  if (availableCharts.length <= 1) {
    kindBar.hidden = true;
    metricSelect.hidden = true;
    return;
  }
  kindBar.hidden = false;
  const select = document.createElement("select");
  select.className = "metric-sel";
  select.setAttribute("aria-label", txt("Chart type", "图表类型"));
  for (const candidate of availableCharts) {
    if (candidate.kind !== "table") {
      select.add(new Option(txt(EN_TYPES[candidate.kind], types[candidate.kind]), candidate.kind));
    }
  }
  select.value = activeChart.kind;
  select.onchange = () => {
    activeChart = availableCharts.find(c => c.kind === select.value)!;
    showRawMode = autoTableMode = false;
    notice.hidden = true;
    draw();
    kindSwitch.querySelector("select")?.focus();
  };
  kindSwitch.append(select);
  kindBar.hidden = showTable;

  if (!showTable && activeChart.kind !== "table" && availableMetrics.length > 1) {
    metricSelect.replaceChildren();
    const allOpt = document.createElement("option");
    allOpt.value = "";
    allOpt.textContent = txt(`All metrics (${availableMetrics.length})`, `全部指标 (${availableMetrics.length})`);
    allOpt.selected = metricOverride === "";
    metricSelect.append(allOpt);
    for (const m of availableMetrics) {
      const opt = document.createElement("option");
      opt.value = m.key;
      opt.textContent = m.label;
      opt.selected = metricOverride === m.key;
      metricSelect.append(opt);
    }
    metricSelect.hidden = false;
    metricSelect.onchange = () => {
      metricOverride = metricSelect.value;
      const next = compatibleCharts(config, allRows, metricOverride);
      availableCharts = next.charts;
      availableMetrics = next.metrics;
      activeChart =
        availableCharts.find((c) => c.kind === activeChart.kind) ??
        availableCharts.find((c) => c.kind !== "table") ??
        activeChart;
      draw();
    };
  } else {
    metricSelect.hidden = true;
  }
}

function applyResultData(sc: StructuredResult | undefined, rows: Row[], resetPaging: boolean) {
  allRows = rows;
  currentTruncated = Boolean(sc?.truncated);
  currentTotal = typeof sc?.total === "number" && Number.isFinite(sc.total) ? sc.total : undefined;
  currentNextCursor = sc ? extractNextCursor(sc, rows) : undefined;
  const explicitMore =
    typeof sc?.hasMore === "boolean"
      ? sc.hasMore
      : typeof sc?.has_more === "boolean"
        ? sc.has_more
        : undefined;
  const p = getPaging();
  const limitVal = readPositiveInt(lastArgs.limit ?? lastArgs.page_size ?? lastArgs.pageSize, 0);
  currentHasMore =
    explicitMore !== undefined
      ? explicitMore
      : currentTruncated ||
        (p.mode === "cursor" && Boolean(currentNextCursor) && limitVal > 0 && rows.length >= limitVal);

  if (resetPaging) {
    localPage = 1;
    serverPageIndex = 0;
    cursorStack = [];
    currentCursor = undefined;
    serverError = "";
    serverDisabled = false;
  } else {
    localPage = 1;
  }
}

async function fetchServerPage(direction: "prev" | "next") {
  if (serverBusy || !canServerPage()) return;
  const p = getPaging();
  const toolName = runtimeMeta.toolName!;
  const args: Record<string, unknown> = { ...lastArgs };
  const limitKey = p.limitParam;
  const pageSize = limitKey ? readPositiveInt(lastArgs[limitKey], 20) : 0;

  let nextPageIndex = serverPageIndex;
  let nextCursorForReq: string | number | undefined;
  const nextStack = [...cursorStack];

  if (p.mode === "cursor" && p.cursorParam) {
    if (direction === "next") {
      if (currentNextCursor === undefined) return;
      nextStack.push(currentCursor);
      nextCursorForReq = currentNextCursor;
      nextPageIndex = serverPageIndex + 1;
    } else {
      if (nextStack.length === 0) return;
      nextCursorForReq = nextStack.pop();
      nextPageIndex = Math.max(0, serverPageIndex - 1);
    }
    if (nextCursorForReq === undefined) delete args[p.cursorParam];
    else args[p.cursorParam] = nextCursorForReq;
    if (limitKey && pageSize > 0) args[limitKey] = pageSize;
  } else if (p.mode === "offset" && p.offsetParam) {
    const baseOffset = Number(lastArgs[p.offsetParam] ?? 0) || 0;
    nextPageIndex = direction === "next" ? serverPageIndex + 1 : Math.max(0, serverPageIndex - 1);
    args[p.offsetParam] = baseOffset + nextPageIndex * pageSize;
    if (limitKey) args[limitKey] = pageSize;
  } else if (p.mode === "page" && p.pageParam) {
    const basePage = readPositiveInt(lastArgs[p.pageParam], 1);
    nextPageIndex = direction === "next" ? serverPageIndex + 1 : Math.max(0, serverPageIndex - 1);
    args[p.pageParam] = basePage + nextPageIndex;
    if (limitKey) args[limitKey] = pageSize;
  }

  serverBusy = true;
  serverError = "";
  renderPager(true);
  try {
    const res = await app.callServerTool({
      name: toolName,
      arguments: args,
    });
    const sc = res.structuredContent as StructuredResult | undefined;
    if (res.isError || !sc || !Array.isArray(sc.rows)) {
      throw new Error(txt("Pagination request returned invalid data", "分页请求未返回有效数据"));
    }
    serverPageIndex = nextPageIndex;
    cursorStack = nextStack;
    currentCursor = nextCursorForReq;
    applyResultData(sc, sc.rows as Row[], false);
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    // If host denies serverTools or tool lacks paging support, gracefully fall back to local paging.
    if (/403|428|not supported|method not found|denied/i.test(msg)) {
      serverDisabled = true;
      serverError = txt("Remote paging not supported by host; switched to local paging", "当前宿主不支持远端翻页，已切换本地分页");
    } else {
      serverError = txt(`Pagination failed: ${msg}`, `翻页失败：${msg}`);
    }
  } finally {
    serverBusy = false;
    draw();
  }
}

function renderPager(showTable: boolean) {
  pager.replaceChildren();
  if (!showTable || !allRows.length) {
    pager.hidden = true;
    return;
  }

  const useServer = canServerPage();
  const needLocalPager = allRows.length > localPageSize;
  if (!useServer && !needLocalPager && !currentTruncated && !serverError) {
    pager.hidden = true;
    return;
  }

  pager.hidden = false;
  const left = document.createElement("div");
  left.className = "pager-left";
  const right = document.createElement("div");
  right.className = "pager-right";

  if (useServer) {
    const p = getPaging();
    const info = document.createElement("span");
    const modeText =
      p.mode === "cursor"
        ? txt("Cursor paging", "游标分页")
        : p.mode === "offset"
          ? txt("Offset paging", "偏移分页")
          : txt("Server paging", "服务端分页");
    const totalText = currentTotal !== undefined ? txt(` / ${currentTotal} total`, ` / 共 ${currentTotal} 条`) : "";
    info.textContent = txt(
      `Page ${serverPageIndex + 1} · ${allRows.length} rows${totalText} · ${modeText}`,
      `第 ${serverPageIndex + 1} 页 · 本页 ${allRows.length} 条${totalText} · ${modeText}`,
    );
    left.append(info);

    if (serverError) {
      const errEl = document.createElement("span");
      errEl.className = "pager-err";
      errEl.textContent = serverError;
      left.append(errEl);
    }

    const prevBtn = document.createElement("button");
    prevBtn.type = "button";
    prevBtn.textContent = txt("Prev", "上一页");
    prevBtn.disabled = serverBusy || serverPageIndex <= 0;
    prevBtn.onclick = () => void fetchServerPage("prev");

    const nextBtn = document.createElement("button");
    nextBtn.type = "button";
    nextBtn.textContent = serverBusy ? txt("Loading…", "加载中…") : txt("Next", "下一页");
    nextBtn.disabled = serverBusy || !currentHasMore;
    nextBtn.onclick = () => void fetchServerPage("next");

    right.append(prevBtn, nextBtn);
  } else {
    const totalPages = Math.max(1, Math.ceil(allRows.length / localPageSize));
    if (localPage > totalPages) localPage = totalPages;
    const start = (localPage - 1) * localPageSize + 1;
    const end = Math.min(allRows.length, localPage * localPageSize);
    const info = document.createElement("span");
    info.textContent = txt(
      `${start}–${end} of ${allRows.length}${currentTruncated ? " (truncated)" : ""}`,
      `第 ${start}–${end} / ${allRows.length} 条${currentTruncated ? "（已按工具上限截断）" : ""}`,
    );
    left.append(info);

    if (serverError) {
      const errEl = document.createElement("span");
      errEl.className = "pager-err";
      errEl.textContent = serverError;
      left.append(errEl);
    }

    if (allRows.length > 10) {
      const sizeSel = document.createElement("select");
      sizeSel.className = "pager-size";
      sizeSel.setAttribute("aria-label", txt("Rows per page", "每页条数"));
      for (const sz of [10, 20, 50]) {
        const opt = document.createElement("option");
        opt.value = String(sz);
        opt.textContent = txt(`${sz} / page`, `${sz} 条/页`);
        opt.selected = sz === localPageSize;
        sizeSel.append(opt);
      }
      sizeSel.onchange = () => {
        localPageSize = Number(sizeSel.value) || 10;
        localPage = 1;
        draw();
      };
      right.append(sizeSel);
    }

    if (totalPages > 1) {
      const prevBtn = document.createElement("button");
      prevBtn.type = "button";
      prevBtn.textContent = txt("Prev", "上一页");
      prevBtn.disabled = localPage <= 1;
      prevBtn.onclick = () => {
        if (localPage > 1) {
          localPage -= 1;
          draw();
        }
      };

      const pageLbl = document.createElement("span");
      pageLbl.textContent = `${localPage}/${totalPages}`;

      const nextBtn = document.createElement("button");
      nextBtn.type = "button";
      nextBtn.textContent = txt("Next", "下一页");
      nextBtn.disabled = localPage >= totalPages;
      nextBtn.onclick = () => {
        if (localPage < totalPages) {
          localPage += 1;
          draw();
        }
      };

      right.append(prevBtn, pageLbl, nextBtn);
    }
  }

  pager.append(left, right);
}

function draw() {
  dispose?.();
  dispose = undefined;
  const isTableOnly = activeChart.kind === "table";
  const showTable = showRawMode || isTableOnly || autoTableMode;
  host.className = plotClass(showTable);
  const useLocalSlice = showTable && !canServerPage();
  const rowsToPaint = useLocalSlice
    ? allRows.slice((localPage - 1) * localPageSize, localPage * localPageSize)
    : allRows;
  dispose = paint(host, activeChart, rowsToPaint, showTable);
  updateButtons(showTable);
  syncHeader(allRows, showTable);
  renderToolbar(showTable);
  renderPager(showTable);
}

app.ontoolinput = (params) => {
  if (params?.arguments && typeof params.arguments === "object") {
    lastArgs = { ...(params.arguments as Record<string, unknown>) };
  }
};

app.ontoolresult = (result) => {
  try {
    renderToolResult(result);
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    console.error(txt("MCP App render failed", "MCP App 渲染失败"), err);
    switcher.hidden = true;
    kindBar.hidden = true;
    metricSelect.hidden = true;
    meta.hidden = true;
    notice.hidden = true;
    pager.hidden = true;
    setEmpty(txt(`Chart render failed: ${msg}`, `图表渲染失败：${msg}`));
  }
};

function renderToolResult(result: Parameters<NonNullable<typeof app.ontoolresult>>[0]) {
  dispose?.();
  dispose = undefined;
  const sc = result.structuredContent as StructuredResult | undefined;
  if (sc?.chart) {
    config = normalizeChart(sc.chart);
    document.querySelector("h3")!.textContent = config.name;
  } else {
    config = initialConfig;
    document.querySelector("h3")!.textContent = config.name;
  }
  activeChart = config;
  metricOverride = "";
  availableCharts = [];
  availableMetrics = [];
  const rows = sc?.rows;
  switcher.hidden = true;
  kindBar.hidden = true;
  metricSelect.hidden = true;
  meta.hidden = true;
  notice.hidden = true;
  pager.hidden = true;
  if (result.isError || !Array.isArray(rows)) {
    setEmpty(txt("No valid tool result received", "未收到有效的工具结果"));
    return;
  }
  const typedRows = rows as Row[];
  if (!typedRows.length) {
    meta.textContent = txt("0 rows", "共 0 条记录");
    meta.hidden = false;
    setEmpty(txt("No data for the current filters", "当前筛选条件下暂无数据"));
    return;
  }

  applyResultData(sc, typedRows, true);
  const flex = compatibleCharts(config, typedRows, "");
  availableCharts = flex.charts;
  availableMetrics = flex.metrics;

  const isTableOnly = config.kind === "table";
  const chartErr = isTableOnly ? "" : issue(config, typedRows);
  autoTableMode = !isTableOnly && Boolean(chartErr);
  showRawMode = isTableOnly || autoTableMode;


  if (autoTableMode) {
    notice.textContent = txt("Auto table view", "自动表格视图");
    notice.hidden = false;
  }

  const hasAnyChart = availableCharts.some((c) => c.kind !== "table");
  if ((!isTableOnly && !autoTableMode) || hasAnyChart) {
    switcher.hidden = false;
    for (const button of buttons) {
      button.onclick = () => {
        const nextRaw = button.dataset.mode === "table";
        if (!nextRaw && activeChart.kind === "table") {
          const firstChart = availableCharts.find((c) => c.kind !== "table");
          if (firstChart) activeChart = firstChart;
          autoTableMode = false;
        }
        if (nextRaw === showRawMode && !(nextRaw && activeChart.kind !== "table")) {
          if (nextRaw === showRawMode) return;
        }
        showRawMode = nextRaw;
        draw();
      };
    }
  }
  draw();
}

app.connect().catch(() => {
  setEmpty(txt("Unable to connect to MCP host", "无法连接 MCP 客户端"));
});
