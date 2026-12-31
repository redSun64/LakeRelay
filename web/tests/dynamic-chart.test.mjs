import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import {
  appsTabForFocusedTool,
  toolHasDynamicChart,
} from "../src/lib/dynamic-chart.ts";

test("dynamic charts follow SQL defaults and respect chart parameter conflicts", () => {
  const sql = {kind:"sql", params:[]};
  assert.equal(toolHasDynamicChart(sql), true);
  assert.equal(toolHasDynamicChart({...sql, outputConfig:{dynamicChart:false}}), false);
  assert.equal(toolHasDynamicChart({...sql, outputConfig:{dynamicChart:true}}), true);
  assert.equal(toolHasDynamicChart({...sql, params:[{name:"chart"}]}), false);
  assert.equal(toolHasDynamicChart({...sql, kind:"http"}), false);
});

test("chart card omits config export and fullscreen buttons", () => {
  const runtime = fs.readFileSync(new URL("../src/mcp/runtime.ts", import.meta.url), "utf8");
  assert.equal(runtime.includes("导出配置"), false);
  assert.equal(runtime.includes("全屏"), false);
  assert.equal(runtime.includes("requestDisplayMode"), false);
  assert.equal(runtime.includes("chartExport"), false);
  const appResource = fs.readFileSync(new URL("../../internal/api/app_resource.go", import.meta.url), "utf8");
  assert.equal(appResource.includes("导出配置"), false);
  assert.equal(appResource.includes("全屏"), false);
  assert.equal(appResource.includes("--radius"), true);
  assert.equal(appResource.includes("select.metric-sel"), true);
  assert.equal(appResource.includes("focus-visible"), true);
});

test("focused tool selects the matching MCP Apps tab", () => {
  const dynamicTool = {kind:"sql", params:[]};
  const fixedAppTool = {...dynamicTool, outputConfig:{dynamicChart:false}};
  assert.equal(appsTabForFocusedTool(dynamicTool), "dynamic");
  assert.equal(appsTabForFocusedTool(fixedAppTool), "apps");
  assert.equal(appsTabForFocusedTool({...dynamicTool, kind:"http"}), "apps");
  assert.equal(appsTabForFocusedTool(undefined), "apps");
});
