import { App } from "@modelcontextprotocol/ext-apps/app-with-deps";
import { type Chart, type Row } from "./schema";
import { paint } from "./chart";

const config: Chart = JSON.parse(
  document.getElementById("config")!.textContent!,
);
const host = document.getElementById("plot")!;
const meta = document.getElementById("meta")!;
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

app.ontoolresult = (result) => {
  dispose?.();
  dispose = undefined;
  const rows = (result.structuredContent as { rows?: unknown } | undefined)
    ?.rows;
  switcher.hidden = true;
  meta.hidden = true;
  if (result.isError || !Array.isArray(rows)) {
    setEmpty("未收到有效的工具结果");
    return;
  }
  const typedRows = rows as Row[];
  const parts = [`共 ${typedRows.length} 条记录`];
  if (config.unit) parts.push(`单位：${config.unit}`);
  meta.textContent = parts.join(" · ");
  meta.hidden = false;

  const isTableOnly = config.kind === "table";
  let raw = isTableOnly;
  const draw = () => {
    dispose?.();
    const showTable = raw || isTableOnly;
    host.className = showTable ? "is-table" : "";
    dispose = paint(host, config, typedRows, showTable);
    updateButtons(showTable);
  };
  if (!isTableOnly && typedRows.length > 0) {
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
