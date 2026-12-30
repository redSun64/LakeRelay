import { test } from "node:test";
import assert from "node:assert/strict";
import {
  buildProfilePayload,
  findMergeCandidates,
  nextDriverDefaults,
} from "../src/lib/instance-profile.ts";

test("driver switch updates default port and resets unsupported TLS", () => {
  assert.deepEqual(nextDriverDefaults("mysql", "postgres", "3306", "prefer"), {
    port: "5432",
    sslMode: "prefer",
  });
  assert.deepEqual(nextDriverDefaults("postgres", "sqlserver", "15432", "verify-full"), {
    port: "15432",
    sslMode: "verify-full",
  });
  assert.deepEqual(nextDriverDefaults("mysql", "sqlserver", "3306", "verify-ca"), {
    port: "1433",
    sslMode: "require",
  });
});

test("findMergeCandidates matches ungrouped direct connections of same driver, endpoint, user and TLS", () => {
  const conns = [
    { id: "c1", kind: "postgres", purpose: "direct", endpointLabel: "10.0.0.1:5432", username: "ro", sslMode: "disable", database: "db1" },
    { id: "c2", kind: "postgres", purpose: "direct", endpointLabel: "10.0.0.1:5432", username: "ro", sslMode: "disable", database: "db2", profileId: "prof-1" },
    { id: "c3", kind: "mysql", purpose: "direct", endpointLabel: "10.0.0.1:5432", username: "ro", sslMode: "disable", database: "db3" },
    { id: "c4", kind: "postgres", purpose: "sync", endpointLabel: "10.0.0.1:5432", username: "ro", sslMode: "disable", database: "db4" },
  ];
  const matches = findMergeCandidates(conns, undefined, {
    kind: "postgres",
    host: "10.0.0.1",
    port: "5432",
    username: "ro",
    sslMode: "disable",
  });
  assert.deepEqual(matches.map((c) => c.id), ["c1"]);
});

test("buildProfilePayload builds PG multi-db payload with secretRef, manualDatabases and schemas", () => {
  const existing = [{ id: "c1", revision: 3, database: "db1" }];
  const candidate = { id: "c2", revision: 5, database: "db2" };
  const payload = buildProfilePayload({
    source: existing[0],
    kind: "postgres",
    name: "PG 实例",
    host: "10.0.0.1",
    port: "5432",
    username: "ro",
    authMode: "secret",
    password: "",
    secretRef: "env:PG_PASS",
    sslMode: "disable",
    probeDatabase: "postgres",
    existingMembers: existing,
    candidates: [candidate],
    discoveredSelections: { db2: "c2", db3: "new" },
    manualSelections: { db4: "new" },
    schemas: { db3: "analytics", db4: "ods" },
  });

  assert.equal(payload.connection.kind, "postgres");
  assert.equal(payload.connection.password, "");
  assert.equal(payload.connection.secretRef, "env:PG_PASS");
  assert.deepEqual(payload.members, { c1: 3, c2: 5 });
  assert.deepEqual(payload.databases, ["db3"]);
  assert.deepEqual(payload.manualDatabases, ["db4"]);
  assert.deepEqual(payload.schemas, { db3: "analytics", db4: "ods" });
});
