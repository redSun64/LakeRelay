import { App } from "@modelcontextprotocol/ext-apps/app-with-deps";
import { issue, type Chart, type Row } from "./schema";
import { paint } from "./chart";

const config: Chart = JSON.parse(
  document.getElementById("config")!.textContent!,
);
const host = document.getElementById("plot")!;
const meta = document.getElementById("meta")!;
const notice = document.getElementById("notice")!;
const switcher = document.getElementById("view-switch")!;
const buttons = Array.from(
  switcher.querySelectorAll<HTMLButtonElement>("button[data-mode]"),
);

document.querySelector("h3")!.textContent = config.name;
const app = new App({ name: "LakeRelay", version: "1.0.0" }, {});
let dispose: (() => void) | undefined;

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
  if (config.kind === "number") return "is-kpi";
  if (config.kind === "gauge") return "is-gauge";
  return "";
}

app.ontoolresult = (result) => {
  dispose?.();
  dispose = undefined;
  const rows = (result.structuredContent as { rows?: unknown } | undefined)
    ?.rows;
  switcher.hidden = true;
  meta.hidden = true;
  notice.hidden = true;
  if (result.isError || !Array.isArray(rows)) {
    setEmpty("未收到有效的工具结果");
    return;
  }
  const typedRows = rows as Row[];
  if (!typedRows.length) {
    meta.textContent = "共 0 条记录";
    meta.hidden = false;
    setEmpty("当前筛选条件下暂无数据");
    return;
  }

  const isTableOnly = config.kind === "table";
  const chartErr = isTableOnly ? "" : issue(config, typedRows);
  const autoTable = !isTableOnly && Boolean(chartErr);
  const isSingleKpi =
    !autoTable && config.kind === "number" && typedRows.length === 1;
  if (isSingleKpi) {
    meta.hidden = true;
  } else {
    const parts = [`${typedRows.length} 条记录`];
    if (!autoTable && config.unit) parts.push(`单位 ${config.unit}`);
    meta.textContent = parts.join(" · ");
    meta.hidden = false;
  }

  if (autoTable) {
    notice.textContent = "自动表格视图";
    notice.hidden = false;
  }

  let raw = isTableOnly || autoTable;
  const draw = () => {
    dispose?.();
    dispose = undefined;
    const showTable = raw || isTableOnly || autoTable;
    host.className = plotClass(showTable);
    dispose = paint(host, config, typedRows, showTable);
    updateButtons(showTable);
  };
  if (!isTableOnly && !autoTable) {
    switcher.hidden = false;
    for (const button of buttons) {
      button.onclick = () => {
        const nextRaw = button.dataset.mode === "table";
        if (nextRaw === raw) return;
        raw = nextRaw;
        draw();
      };
    }
  }
  draw();
};

app.connect().catch(() => {
  setEmpty("无法连接 MCP 客户端");
});
