export const CONTROL_KEY_PLACEHOLDER = "<WORKSPACE_API_KEY>";

export interface ControlApiKeySummary {
  id: string;
  label: string;
  prefix: string;
  scopes?: string[];
  revoked: boolean;
}

export type PastedKeyMatch =
  | { status: "empty" }
  | { status: "invalid"; message: string }
  | { status: "revoked"; key: ControlApiKeySummary; message: string }
  | { status: "unmatched"; message: string }
  | { status: "matched"; key: ControlApiKeySummary };

const CONTROL_KEY_PATTERN = /^ads_ctl_[0-9a-f]{48}$/;

export function controlMcpEndpoint(origin: string, slug: string): string {
  const base = origin.replace(/\/+$/, "");
  return `${base}/control-mcp/${encodeURIComponent(slug)}`;
}

export function controlApiKeyPrefix(token: string): string {
  const value = token.trim();
  return value.length > 16 ? `${value.slice(0, 16)}…` : value;
}

export function createDemoControlApiKey(): string {
  const bytes = new Uint8Array(24);
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256);
  }
  return "ads_ctl_" + Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

export function isCompleteControlApiKey(value: string): boolean {
  return CONTROL_KEY_PATTERN.test(value.trim());
}

export function buildControlMcpConfig(origin: string, slug: string, apiKey: string): string {
  const token = apiKey.trim();
  if (!isCompleteControlApiKey(token)) {
    throw new Error("需要完整的 Control API Key");
  }
  return JSON.stringify(
    {
      mcpServers: {
        [`ads-control-${slug}`]: {
          url: controlMcpEndpoint(origin, slug),
          headers: { Authorization: `Bearer ${token}` },
        },
      },
    },
    null,
    2,
  );
}

export function maskControlApiKey(token: string): string {
  const value = token.trim();
  if (!value) return CONTROL_KEY_PLACEHOLDER;
  return value.startsWith("ads_ctl_") ? "ads_ctl_••••••••" : "••••••••";
}

export function buildControlMcpPreview(
  origin: string,
  slug: string,
  apiKey: string | null,
): string {
  const token = apiKey?.trim() || "";
  return JSON.stringify(
    {
      mcpServers: {
        [`ads-control-${slug}`]: {
          url: controlMcpEndpoint(origin, slug),
          headers: {
            Authorization: `Bearer ${token ? maskControlApiKey(token) : CONTROL_KEY_PLACEHOLDER}`,
          },
        },
      },
    },
    null,
    2,
  );
}

export function matchWorkspaceApiKey(
  raw: string,
  keys: ControlApiKeySummary[],
): PastedKeyMatch {
  const token = raw.trim();
  if (!token) return { status: "empty" };
  if (
    token.includes("<") ||
    token.includes(">") ||
    /[…*•]/.test(token) ||
    !token.startsWith("ads_ctl_")
  ) {
    return {
      status: "invalid",
      message: "请粘贴签发时保存的完整 Control API Key（以 ads_ctl_ 开头）",
    };
  }
  if (!CONTROL_KEY_PATTERN.test(token)) {
    return {
      status: "invalid",
      message: "Key 格式不完整，请粘贴签发时保存的完整 Key",
    };
  }
  const prefix = controlApiKeyPrefix(token);
  const matches = keys.filter((k) => k.prefix === prefix);
  if (matches.length === 0) {
    return {
      status: "unmatched",
      message: "未匹配到当前工作空间的 Key，请确认粘贴的是此工作空间的完整 Key",
    };
  }
  const active = matches.find((k) => !k.revoked);
  if (active) return { status: "matched", key: active };
  return {
    status: "revoked",
    key: matches[0],
    message: "该 Key 已撤销，无法用于复制；请签发新 Key",
  };
}
