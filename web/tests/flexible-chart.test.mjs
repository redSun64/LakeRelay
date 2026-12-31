import test from "node:test";
import assert from "node:assert/strict";
import { compatibleCharts } from "../src/mcp/flexible.ts";
import { issue, normalizeChart } from "../src/mcp/schema.ts";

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

test("compatibleCharts and issue tolerate historical chart.y = null", () => {
  const rows = [
    { dept: "一车间", count: 12 },
    { dept: "二车间", count: 8 },
  ];
  const legacy = { ...baseTable, y: null };

  assert.deepEqual(normalizeChart(legacy).y, []);
  assert.equal(issue({ ...legacy, kind: "bar", x: "dept" }, rows), "请选取有效的数值字段");
  assert.equal(issue({ ...legacy, kind: "bar", x: "dept", y: ["count"] }, rows), "");

  const { charts, metrics } = compatibleCharts(legacy, rows);
  const kinds = charts.map((c) => c.kind);
  assert.ok(kinds.includes("bar"));
  assert.ok(kinds.includes("pie"));
  assert.ok(kinds.includes("table"));
  assert.deepEqual(
    charts.find((c) => c.kind === "bar")?.y,
    ["count"],
  );
  assert.deepEqual(metrics, [{ key: "count", label: "count" }]);
});

test("compatibleCharts keeps explicit chart configuration", () => {
  const rows = [
    { dept: "一车间", count: 12, rate: 30 },
    { dept: "二车间", count: 8, rate: 70 },
  ];
  const explicit = { ...baseTable, kind: "pie", x: "dept", y: ["count"] };
  const { charts, metrics } = compatibleCharts(explicit, rows);
  const pie = charts.find((c) => c.kind === "pie");
  assert.ok(pie);
  assert.equal(pie.x, "dept");
  assert.deepEqual(pie.y, ["count"]);
  assert.deepEqual(
    charts.find((c) => c.kind === "bar")?.y,
    ["count"],
  );
  assert.deepEqual(
    metrics.map((m) => m.key),
    ["count", "rate"],
  );
});
