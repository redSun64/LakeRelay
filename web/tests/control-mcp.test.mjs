import test from "node:test";
import assert from "node:assert/strict";
import {
  CONTROL_KEY_PLACEHOLDER,
  buildControlMcpConfig,
  buildControlMcpPreview,
  controlApiKeyPrefix,
  controlMcpEndpoint,
  createDemoControlApiKey,
  matchWorkspaceApiKey,
  maskControlApiKey,
} from "../src/lib/control-mcp.ts";

const ORIGIN = "https://ads.example.com";
const SLUG = "geek-ehs";
const EXISTING_KEY = "ads_ctl_" + "0123456789abcdef".repeat(3);
const REVOKED_KEY = "ads_ctl_" + "fedcba9876543210".repeat(3);
const UNKNOWN_KEY = "ads_ctl_" + "1111111111111111".repeat(3);

const keys = [
  {
    id: "ak-existing",
    label: "existing",
    prefix: controlApiKeyPrefix(EXISTING_KEY),
    scopes: ["catalog:read"],
    revoked: false,
  },
  {
    id: "ak-revoked",
    label: "revoked",
    prefix: controlApiKeyPrefix(REVOKED_KEY),
    scopes: ["catalog:read"],
    revoked: true,
  },
];

test("完整配置包含工作空间地址与完整 Authorization", () => {
  const config = JSON.parse(buildControlMcpConfig(ORIGIN, SLUG, EXISTING_KEY));
  const server = config.mcpServers["ads-control-geek-ehs"];
  assert.equal(server.url, "https://ads.example.com/control-mcp/geek-ehs");
  assert.equal(server.headers.Authorization, `Bearer ${EXISTING_KEY}`);
  assert.equal(controlMcpEndpoint("https://ads.example.com/", SLUG), server.url);
});

test("配置生成拒绝占位符、脱敏值与不完整 Key", () => {
  for (const invalid of [
    "",
    CONTROL_KEY_PLACEHOLDER,
    `Bearer ${CONTROL_KEY_PLACEHOLDER}`,
    maskControlApiKey(EXISTING_KEY),
    "ads_ctl_0123456789abcdef",
    "Bearer ads_ctl_" + "0123456789abcdef".repeat(3),
  ]) {
    assert.throws(() => buildControlMcpConfig(ORIGIN, SLUG, invalid));
  }
});

test("预览默认脱敏且不包含完整 Key", () => {
  const masked = buildControlMcpPreview(ORIGIN, SLUG, EXISTING_KEY);
  assert.ok(!masked.includes(EXISTING_KEY));
  assert.ok(masked.includes("ads_ctl_••••••••"));
  assert.ok(masked.includes("https://ads.example.com/control-mcp/geek-ehs"));

  const placeholder = buildControlMcpPreview(ORIGIN, SLUG, null);
  assert.ok(!placeholder.includes(EXISTING_KEY));
  assert.ok(placeholder.includes(`Bearer ${CONTROL_KEY_PLACEHOLDER}`));
  assert.ok(maskControlApiKey("").includes(CONTROL_KEY_PLACEHOLDER));
});

test("原型模式演示 Key 符合完整格式且可按前缀关联", () => {
  const token = createDemoControlApiKey();
  assert.match(token, /^ads_ctl_[0-9a-f]{48}$/);
  const prefix = controlApiKeyPrefix(token);
  assert.equal(prefix, token.slice(0, 16) + "…");
  assert.doesNotThrow(() => buildControlMcpConfig(ORIGIN, SLUG, token));
  const matched = matchWorkspaceApiKey(token, [
    { id: "ak-demo", label: "demo", prefix, revoked: false },
  ]);
  assert.equal(matched.status, "matched");
  assert.equal(matched.key.label, "demo");
});

test("粘贴已有 Key 时按前缀关联并区分有效、已撤销、未匹配与非法值", () => {
  assert.equal(matchWorkspaceApiKey("", keys).status, "empty");
  assert.equal(matchWorkspaceApiKey("   ", keys).status, "empty");

  const matched = matchWorkspaceApiKey(EXISTING_KEY, keys);
  assert.equal(matched.status, "matched");
  assert.equal(matched.key.label, "existing");
  assert.equal(matched.key.id, "ak-existing");

  const revoked = matchWorkspaceApiKey(REVOKED_KEY, keys);
  assert.equal(revoked.status, "revoked");
  assert.equal(revoked.key.label, "revoked");

  const unmatched = matchWorkspaceApiKey(UNKNOWN_KEY, keys);
  assert.equal(unmatched.status, "unmatched");

  for (const invalid of [
    CONTROL_KEY_PLACEHOLDER,
    "Bearer " + EXISTING_KEY,
    "ads_ctl_••••••••",
    "ads_ctl_0123456789abcdef",
    "not-a-key",
  ]) {
    assert.equal(matchWorkspaceApiKey(invalid, keys).status, "invalid");
  }
});
