import { test } from "node:test";
import assert from "node:assert/strict";
import { tenantRows } from "../src/lib/tenant-status.ts";

const policy = { enabled: true, defaultColumn: "tenant_id", columnAliases: [], publicTables: [], tableOverrides: {} };
const tables = Array.from({ length: 50 }, (_, i) => ({
  name: "t" + i, schema: "db", columns: [{ name: i < 48 ? "tenant_id" : "org" }],
}));
const saved = { tables, tenantPolicy: policy };

test("reopen, edit, revert and save public and manual rules", () => {
  const original = tenantRows(tables, policy, saved);
  assert.equal(original.filter(r => r.status === "已生效").length, 48);
  assert.equal(original.filter(r => r.status === "未配置").length, 2);
  const draft = { ...policy, publicTables: ["t0"], tableOverrides: { t1: "tenant_id", t48: "org" } };
  assert.deepEqual(tenantRows(tables, draft, saved).filter(r => r.status === "待保存").map(r => r.t.name), ["t0","t1","t48"]);
  assert.deepEqual(tenantRows(tables, policy, saved), original);
  const reopened = tenantRows(tables, draft, { tables, tenantPolicy: draft });
  assert.equal(reopened.filter(r => r.status === "已生效").length, 49);
  assert.equal(reopened[0].value, "public");
  assert.equal(reopened[48].value, "col:org");
});

test("new, disabled, changed schema, ambiguous or missing columns never show active", () => {
  const first = [tables[0]];
  for (const prev of [undefined, { tables, tenantPolicy: { ...policy, enabled: false } }, { tables: [], tenantPolicy: policy }]) {
    assert.equal(tenantRows(first, policy, prev)[0].status, "待保存");
  }
  assert.equal(tenantRows([{ ...tables[0], schema: "other" }], policy, saved)[0].status, "待保存");
  const alias = { ...policy, columnAliases: ["org"] };
  assert.equal(tenantRows(tables, alias, saved)[48].status, "待保存");
  assert.equal(tenantRows([{ ...tables[0], columns: [{name:"tenant_id"}, {name:"org"}] }], alias, saved)[0].status, "未配置");
  assert.equal(tenantRows(first, { ...policy, tableOverrides: { t0: "missing" } }, saved)[0].status, "未配置");
});
