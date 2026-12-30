import test from "node:test";
import assert from "node:assert/strict";
import { compatibleCharts } from "../src/mcp/flexible.ts";

const baseTable = {
  id: "dynamic-t1",
  toolId: "t1",
  name: "相关方统计",
  kind: "table",
  x: "",
  y: [],
  unit: "",
  smooth: false,
  labels: false,
  fieldLabels: { contractor_name: "承包商", active_count: "在场人数", violation_count: "违章次数" },
  revision: 1,
};

test("compatibleCharts builds valid switchable chart options and metric choices", () => {
  const rows = [
    { contractor_name: "华建", active_count: 120, violation_count: 3 },
    { contractor_name: "海川", active_count: 85, violation_count: 5 },
  ];
  const { charts, metrics } = compatibleCharts(baseTable, rows);
  const kinds = charts.map((c) => c.kind);
  assert.ok(kinds.includes("bar"));
  assert.ok(kinds.includes("row"));
  assert.ok(kinds.includes("line"));
  assert.ok(kinds.includes("pie"));
  assert.ok(kinds.includes("ring"));
  assert.ok(kinds.includes("combo"));
  assert.ok(kinds.includes("table"));
  assert.deepEqual(
    metrics.map((m) => m.label),
    ["在场人数", "违章次数"],
  );
  const pie = charts.find((c) => c.kind === "pie");
  assert.ok(pie);
  assert.equal(pie.x, "contractor_name");
  assert.deepEqual(pie.y, ["active_count"]);

  const singleMetric = compatibleCharts(baseTable, rows, "violation_count");
  assert.deepEqual(
    singleMetric.charts.find((c) => c.kind === "bar")?.y,
    ["violation_count"],
  );
  assert.ok(!singleMetric.charts.some((c) => c.kind === "combo"));
});

test("compatibleCharts hides pie when negative values exist and hides chart pills on text-only rows", () => {
  const negativeRows = [
    { dept: "一车间", delta: -5 },
    { dept: "二车间", delta: 12 },
  ];
  const neg = compatibleCharts(baseTable, negativeRows);
  assert.ok(neg.charts.some((c) => c.kind === "bar"));
  assert.ok(!neg.charts.some((c) => c.kind === "pie"));

  const textOnly = compatibleCharts(baseTable, [{ name: "张三", role: "安全员" }]);
  assert.deepEqual(
    textOnly.charts.map((c) => c.kind),
    ["table"],
  );
});
