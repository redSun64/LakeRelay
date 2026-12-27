import { App } from "@modelcontextprotocol/ext-apps/app-with-deps";
import { type Chart, type Row } from "./schema";
import { paint } from "./chart";
const config: Chart = JSON.parse(
  document.getElementById("config")!.textContent!,
);
const host = document.getElementById("plot")!;
const toggle = document.querySelector("button")!;
document.querySelector("h3")!.textContent = config.name;
const app = new App({ name: "LakeRelay", version: "1.0.0" }, {});
let dispose: (() => void) | undefined;
app.ontoolresult = (result) => {
  dispose?.();
  dispose = undefined;
  const rows = (result.structuredContent as { rows?: unknown } | undefined)
    ?.rows;
  toggle.hidden = true;
  if (result.isError || !Array.isArray(rows)) {
    host.textContent = "未收到有效的工具结果";
    return;
  }
  let raw = false;
  const draw = () => {
    dispose?.();
    dispose = paint(host, config, rows as Row[], raw);
    toggle.textContent = raw ? "返回视图" : "查看数据";
  };
  toggle.hidden = false;
  toggle.onclick = () => {
    raw = !raw;
    draw();
  };
  draw();
};
app.connect().catch(() => {
  host.textContent = "无法连接 MCP 客户端";
});
