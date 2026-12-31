import { createContext, createElement, Fragment, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { EN_DICT } from "./i18n-en";

export type Locale = "en" | "zh-CN";

const STORAGE_KEY = "lakerelay:locale";

function detectInitialLocale(): Locale {
  if (typeof window === "undefined") return "en";
  try {
    const params = new URLSearchParams(window.location.search);
    const qp = (params.get("lang") || params.get("locale") || "").trim().toLowerCase();
    if (qp === "en" || qp.startsWith("en-")) return "en";
    if (qp === "zh" || qp === "zh-cn" || qp === "zh-hans" || qp.startsWith("zh-")) return "zh-CN";
  } catch {
    // ignore URL errors
  }
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === "en" || saved === "zh-CN") return saved;
  } catch {
    // ignore storage errors
  }
  if (typeof navigator !== "undefined") {
    const nav = (navigator.language || "").toLowerCase();
    if (nav.startsWith("zh")) return "zh-CN";
  }
  return "en";
}

let currentLocale: Locale = detectInitialLocale();

export function getLocale(): Locale {
  return currentLocale;
}

export function setStoredLocale(locale: Locale) {
  currentLocale = locale;
  if (typeof document !== "undefined") {
    document.documentElement.lang = locale;
  }
  try {
    localStorage.setItem(STORAGE_KEY, locale);
  } catch {
    // ignore storage errors
  }
}

const CJK_RE = /[\u4e00-\u9fff]/;

// Ordered pattern rules for dynamic strings containing numbers, names, or IDs.
const PATTERN_RULES: Array<[RegExp, (m: RegExpMatchArray) => string]> = [
  [/^共\s*([\d,]+)\s*条记录?$/, (m) => `${m[1]} items`],
  [/^共\s*([\d,]+)\s*条$/, (m) => `${m[1]} items`],
  [/^共\s*([\d,]+)\s*行$/, (m) => `${m[1]} rows`],
  [/^共\s*([\d,]+)\s*列$/, (m) => `${m[1]} columns`],
  [/^共\s*([\d,]+)\s*行\s*[·•]\s*([\d,]+)\s*列$/, (m) => `${m[1]} rows · ${m[2]} columns`],
  [/^([\d,]+)\s*行样本\s*[·•]\s*([\d,]+)\s*列(.*)$/, (m) => `${m[1]} sample rows · ${m[2]} cols${m[3] ? ` (${translateText(m[3].replace(/^[（(]|[）)]$/g, "").trim(), "en")})` : ""}`],
  [/^([\d,]+)\s*行样本$/, (m) => `${m[1]} sample rows`],
  [/^最多\s*([\d,]+)\s*行$/, (m) => `Max ${m[1]} rows`],
  [/^给\s*(.+?)\s*看$/, (m) => `For ${m[1]}`],
  [/^(.+?)\s*字段，便于审计与核对口径[。.]?$/, (m) => `${m[1]} field for auditing and verification.`],
  [/^([\d,]+)\s*行\s*[·•]\s*([\d,]+)\s*列$/, (m) => `${m[1]} rows · ${m[2]} cols`],
  [/^([\d,]+)\s*行$/, (m) => `${m[1]} rows`],
  [/^([\d,]+)\s*列$/, (m) => `${m[1]} cols`],
  [/^([\d,]+)\s*次\s*\/\s*今日$/, (m) => `${m[1]} calls/day`],
  [/^平均\s*([\d,]+)\s*ms$/, (m) => `Avg ${m[1]} ms`],
  [/^预估上下文\s*(.+)$/, (m) => `Est. context ${m[1]}`],
  [/^已授权\s*([\d,]+)\s*个工具$/, (m) => `${m[1]} tools authorized`],
  [/^([\d,]+)\s*工具$/, (m) => `${m[1]} tools`],
  [/^([\d,]+)\s*条同步异常待处理$/, (m) => `${m[1]} sync alerts pending`],
  [/^内置引擎\s*[·•]\s*(.+)$/, (m) => `Built-in engine · ${m[1]}`],
  [/^SQL\s*执行落库\s*[·•]\s*(.+)$/, (m) => `Target DB · ${m[1]}`],
  [/^落库\s+(.+)$/, (m) => `DB: ${m[1]}`],
  [/^命中\s*(\d+\s*\/\s*\d+)$/, (m) => `Matched ${m[1]}`],
  [/^展开\s+SQL$/, () => "Expanded SQL"],
  [/^条件参数\s+(.+)$/, (m) => `Optional param: ${m[1]}`],
  [/^(\d+)\s*张资产表$/, (m) => `${m[1]} asset tables`],
  [/^控制面\s*[·•]\s*(.+)$/, (m) => `Control plane · ${m[1]}`],
  [/^共\s*(\d+)\s*个表$/, (m) => `${m[1]} tables`],
  [/^共\s*(\d+)\s*张表$/, (m) => `${m[1]} tables`],
  [/^共\s*(\d+)\s*个字段$/, (m) => `${m[1]} columns`],
  [/^共\s*(\d+)\s*个工具$/, (m) => `${m[1]} tools`],
  [/^共\s*(\d+)\s*个数据源$/, (m) => `${m[1]} sources`],
  [/^共\s*(\d+)\s*个任务$/, (m) => `${m[1]} jobs`],
  [/^共\s*(\d+)\s*个节点$/, (m) => `${m[1]} nodes`],
  [/^共\s*(\d+)\s*个端点$/, (m) => `${m[1]} endpoints`],
  [/^共\s*(\d+)\s*个工作空间$/, (m) => `${m[1]} workspaces`],
  [/^共\s*(\d+)\s*个成员$/, (m) => `${m[1]} members`],
  [/^共\s*(\d+)\s*个变更$/, (m) => `${m[1]} changes`],
  [/^(\d+)\s*条待审变更$/, (m) => `${m[1]} pending changes`],
  [/^已选(?:择)?\s*(\d+)\s*个工具$/, (m) => `${m[1]} tools selected`],
  [/^已选(?:择)?\s*(\d+)\s*张表$/, (m) => `${m[1]} tables selected`],
  [/^已选(?:择)?\s*(\d+)\s*个?项$/, (m) => `${m[1]} selected`],
  [/^已选(?:择)?\s*(\d+)\s*个?$/, (m) => `${m[1]} selected`],
  [/^第\s*(\d+)\s*\/\s*(\d+)\s*页$/, (m) => `Page ${m[1]} / ${m[2]}`],
  [/^第\s*(\d+)\s*页$/, (m) => `Page ${m[1]}`],
  [/^每页\s*(\d+)\s*条$/, (m) => `${m[1]} / page`],
  [/^还有\s*(\d+)\s*行$/, (m) => `${m[1]} more rows`],
  [/^前\s*(\d+)\s*行$/, (m) => `First ${m[1]} rows`],
  [/^最近\s*(\d+)\s*天$/, (m) => `Last ${m[1]} days`],
  [/^最近\s*(\d+)\s*次$/, (m) => `Last ${m[1]} runs`],
  [/^最近\s*(\d+)\s*条$/, (m) => `Latest ${m[1]}`],
  [/^每\s*(\d+)\s*分钟$/, (m) => `Every ${m[1]} min`],
  [/^每\s*(\d+)\s*小时$/, (m) => `Every ${m[1]} hr`],
  [/^每\s*(\d+)\s*秒$/, (m) => `Every ${m[1]} s`],
  [/^约\s*(\d+)\s*秒$/, (m) => `~${m[1]} s`],
  [/^约\s*(\d+)\s*分钟$/, (m) => `~${m[1]} min`],
  [/^(\d+)\s*秒前$/, (m) => `${m[1]}s ago`],
  [/^(\d+)\s*分钟前$/, (m) => `${m[1]}m ago`],
  [/^(\d+)\s*小时前$/, (m) => `${m[1]}h ago`],
  [/^(\d+)\s*天前$/, (m) => `${m[1]}d ago`],
  [/^(\d+)\s*条记录$/, (m) => `${m[1]} rows`],
  [/^(\d+)\s*行$/, (m) => `${m[1]} rows`],
  [/^(\d+)\s*列$/, (m) => `${m[1]} cols`],
  [/^(\d+)\s*张表$/, (m) => `${m[1]} tables`],
  [/^(\d+)\s*个工具$/, (m) => `${m[1]} tools`],
  [/^(\d+)\s*个数据源$/, (m) => `${m[1]} sources`],
  [/^(\d+)\s*个连接$/, (m) => `${m[1]} connections`],
  [/^(\d+)\s*个模型$/, (m) => `${m[1]} models`],
  [/^(\d+)\s*个端点$/, (m) => `${m[1]} endpoints`],
  [/^(\d+)\s*个任务$/, (m) => `${m[1]} tasks`],
  [/^(\d+)\s*个节点$/, (m) => `${m[1]} nodes`],
  [/^(\d+)\s*个字段$/, (m) => `${m[1]} fields`],
  [/^(\d+)\s*个图表$/, (m) => `${m[1]} charts`],
  [/^(\d+)\s*个?待审$/, (m) => `${m[1]} pending`],
  [/^(\d+)\s*个?失败$/, (m) => `${m[1]} failed`],
  [/^(\d+)\s*个?运行中$/, (m) => `${m[1]} running`],
  [/^(\d+)\s*个?成功$/, (m) => `${m[1]} succeeded`],
  [/^(\d+)\s*个?启用$/, (m) => `${m[1]} enabled`],
  [/^(\d+)\s*个?外部连接$/, (m) => `${m[1]} external connections`],
  [/^(\d+)\s*任务\s*[·•]\s*(\d+)\s*工具$/, (m) => `${m[1]} jobs · ${m[2]} tools`],
  [/^已授权\s*(\d+)\s*个工具$/, (m) => `${m[1]} tools authorized`],
  [/^已添\s*(\d+)\s*个$/, (m) => `${m[1]} added`],
  [/^探测库[：:]\s*(.+)$/, (m) => `Probe DB: ${m[1]}`],
  [/^默认\s+(.+?)，受限时填已授权库名$/, (m) => `Default ${m[1]}; enter an authorized DB if restricted`],
  [/^当前版本[：:]\s*(.+)$/, (m) => `Current version: ${m[1]}`],
  [/^上次同步[：:]\s*(.+)$/, (m) => `Last synced: ${m[1]}`],
  [/^上次运行[：:]\s*(.+)$/, (m) => `Last run: ${m[1]}`],
  [/^创建时间[：:]\s*(.+)$/, (m) => `Created: ${m[1]}`],
  [/^更新时间[：:]\s*(.+)$/, (m) => `Updated: ${m[1]}`],
  [/^策略[：:]\s*(.+)$/, (m) => `Policy: ${translateText(m[1], "en")}`],
  [/^（基准\s*(\d+)px）$/, (m) => `(base ${m[1]}px)`],
  [/^\(基准\s*(\d+)px\)$/, (m) => `(base ${m[1]}px)`],
  [/^失败[：:]\s*(.+)$/, (m) => `Failed: ${translateText(m[1], "en")}`],
  [/^错误[：:]\s*(.+)$/, (m) => `Error: ${translateText(m[1], "en")}`],
  [/^共\s*(\d+)\s*项$/, (m) => `${m[1]} items`],
  [/^已授权\s*(\d+)\s*个?\s*MCP\s*Apps?$/, (m) => `${m[1]} MCP Apps authorized`],
  [/^导入了\s*(\d+)\s*行$/, (m) => `Imported ${m[1]} rows`],
  [/^耗时\s*(.+)$/, (m) => `Duration ${m[1]}`],
  [/^实时连接中断，上次同步[：:]\s*(.+?)，点击手动刷新$/, (m) => `Live stream disconnected (last synced ${m[1]}). Click to refresh.`],
  [/^最多\s*(\d+)\s*个$/, (m) => `Max ${m[1]}`],
  [/^显示\s*(\d+)\s*\/\s*(\d+)\s*行$/, (m) => `Showing ${m[1]} / ${m[2]} rows`],
  [/^(\d+)\s*ms$/, (m) => `${m[1]} ms`],
  [/^确认删除[「"'](.+?)[」"']？?$/, (m) => `Delete "${m[1]}"?`],
  [/^步骤\s*(\d+)\s*\/\s*(\d+)$/, (m) => `Step ${m[1]} / ${m[2]}`],
  [/^版本\s*(v?\d[\w.-]*)$/, (m) => `Version ${m[1]}`],
  [/^已复制\s*(.+)$/, (m) => `Copied ${m[1]}`],
  [/^已保存\s*(.+)$/, (m) => `Saved ${m[1]}`],
  [/^已删除\s*(.+)$/, (m) => `Deleted ${m[1]}`],
  [/^已发布\s*(.+)$/, (m) => `Published ${m[1]}`],
  [/^加载失败[：:]\s*(.+)$/, (m) => `Failed to load: ${m[1]}`],
  [/^保存失败[：:]\s*(.+)$/, (m) => `Failed to save: ${m[1]}`],
  [/^删除失败[：:]\s*(.+)$/, (m) => `Failed to delete: ${m[1]}`],
  [/^导出失败[：:]\s*(.+)$/, (m) => `Export failed: ${m[1]}`],
  [/^导入失败[：:]\s*(.+)$/, (m) => `Import failed: ${m[1]}`],
  [/^测试失败[：:]\s*(.+)$/, (m) => `Test failed: ${m[1]}`],
  [/^发布失败[：:]\s*(.+)$/, (m) => `Publish failed: ${m[1]}`],
  [/^连接失败[：:]\s*(.+)$/, (m) => `Connection failed: ${m[1]}`],
  [/^执行失败[：:]\s*(.+)$/, (m) => `Execution failed: ${m[1]}`],
  [/^同步失败[：:]\s*(.+)$/, (m) => `Sync failed: ${m[1]}`],
  [/^预览[：:]\s*(.+)$/, (m) => `Preview: ${m[1]}`],
  [/^源表[：:]\s*(.+)$/, (m) => `Source: ${m[1]}`],
  [/^目标表[：:]\s*(.+)$/, (m) => `Target: ${m[1]}`],
  [/^查看全部\s*\(([\d,]+)\)$/, (m) => `View all (${m[1]})`],
  [/^查看全部队列\s*\(([\d,]+)\)$/, (m) => `View full queue (${m[1]})`],
  [/^已处理\s*\(([\d,]+)\)$/, (m) => `Processed (${m[1]})`],
  [/^已签发 Control API Key[：:]\s*(.+?)（仅显示一次，请立即保存）$/, (m) => `Issued Control API Key: ${m[1].trim()} (shown once; save now)`],
  [/^新签发 Key\s*[·•]\s*(.+?)（仅显示一次，请立即保存）$/, (m) => `New Key · ${m[1].trim()} (shown once; save now)`],
  [/^新签发 Key\s*[·•]\s*(.+?)（仅本次展示，20 秒后自动隐藏）$/, (m) => `New key · ${m[1].trim()} (shown once; hides automatically after 20s)`],
  [/^将撤销 Key「(.+?)」（(.+?)），使用该 Key 的客户端会立即失去访问权限，且无法恢复。$/, (m) => `Revoke key "${m[1]}" (${m[2]}). Clients using this key lose access immediately; this cannot be undone.`],
  [/^已签发 Control Key[：:]\s*(.+)$/, (m) => `Issued Control Key: ${m[1].trim()}`],
  [/^自主权策略已切换为[：:]\s*(.+)$/, (m) => `Autonomy policy switched to: ${translateText(m[1].trim(), "en")}`],
  [/^(?:·\s*)?([\d,]+)\s*中文字段$/, (m) => `${m[0].trim().startsWith("·") ? "· " : ""}${m[1]} Chinese fields`],
  [/^已绑\s*([\d,]+)\s*端点$/, (m) => `${m[1]} endpoints bound`],
  [/^端点\s*([\d,]+)$/, (m) => `${m[1]} endpoints`],
  [/^([\d,]+)\s*个\s*SQL\s*工具$/, (m) => `${m[1]} SQL tools`],
  [/^([\d,]+)\s*个工具\s*[·•]\s*([\d,]+)\s*组$/, (m) => `${m[1]} tools · ${m[2]} groups`],
  [/^工作空间\s+(.+?)\s*[·•]\s*自主权=(.+)$/, (m) => `Workspace ${m[1]} · Autonomy=${m[2]}`],
  [/^已写入待审变更\s*(.*?)（未发布）$/, (m) => (m[1].trim() ? `Saved pending change ${m[1].trim()} (unpublished)` : "Saved pending change (unpublished)")],
  [/^识别引擎\s+dialect=([^\s·•]+)\s*[·•]\s*自主权=(.+)$/, (m) => `Detected dialect=${m[1]} · Autonomy=${m[2]}`],
  [/^未找到匹配「(.+?)」的(分析直连|数据同步)数据源$/, (m) => `No ${m[2] === "分析直连" ? "analytics" : "sync"} sources matching "${m[1]}"`],
  [/^未找到匹配「(.+?)」的工具$/, (m) => `No tools matching "${m[1]}"`],
  [/^(.+?)\s+必填$/, (m) => `${m[1]} required`],
  [/^删除参数\s+(.+)$/, (m) => `Remove parameter ${m[1]}`],
];

// Multi-token fallback replacements for split JSX nodes and composite punctuation.
const PUNCT_MAP: Array<[string, string]> = [
  ["（", " ("],
  ["）", ")"],
  ["：", ": "],
  ["；", "; "],
  ["，", ", "],
  ["。", "."],
  ["、", ", "],
  ["「", "\""],
  ["」", "\""],
  ["【", "["],
  ["】", "]"],
];

let sortedDictKeys: string[] | null = null;
function getSortedDictKeys(): string[] {
  if (!sortedDictKeys) {
    sortedDictKeys = Object.keys(EN_DICT).sort((a, b) => b.length - a.length);
  }
  return sortedDictKeys;
}

export function translateText(input: string, locale: Locale = currentLocale): string {
  if (locale !== "en" || !input || !CJK_RE.test(input)) return input;

  const leading = input.match(/^\s*/)?.[0] ?? "";
  const trailing = input.match(/\s*$/)?.[0] ?? "";
  const core = input.trim();
  if (!core) return input;

  // 1. Exact dictionary match
  const exact = EN_DICT[core];
  if (exact !== undefined) return leading + exact + trailing;

  // 1b. Handle wrapped fullwidth/ASCII parentheses
  const parenWrap = core.match(/^[（(](.+)[）)]$/);
  if (parenWrap) {
    const inner = translateText(parenWrap[1].trim(), "en");
    if (inner !== parenWrap[1].trim()) return `${leading}(${inner})${trailing}`;
  }

  // 2. Dynamic pattern rules
  for (const [re, fn] of PATTERN_RULES) {
    const m = core.match(re);
    if (m) return leading + fn(m) + trailing;
  }

  // 3. Handle trailing arrows, parenthesized counts, and middot counts
  const arrowMatch = core.match(/^(.+?)\s*(→|->)$/);
  if (arrowMatch) {
    const lhs = translateText(arrowMatch[1].trim(), "en");
    if (lhs !== arrowMatch[1].trim()) return `${leading}${lhs} ${arrowMatch[2]}${trailing}`;
  }
  const parenCount = core.match(/^(.+?)\s*\(([\d,]+)\)$/);
  if (parenCount) {
    const lhs = translateText(parenCount[1].trim(), "en");
    if (lhs !== parenCount[1].trim()) return `${leading}${lhs} (${parenCount[2]})${trailing}`;
  }
  const middotCount = core.match(/^(.+?)\s*·\s*([\d,]+)$/);
  if (middotCount) {
    const lhs = translateText(middotCount[1].trim(), "en");
    if (lhs !== middotCount[1].trim()) return `${leading}${lhs} · ${middotCount[2]}${trailing}`;
  }

  // 4. Handle leading/trailing middot separator like " · 原型" or "行 ·"
  if (core.startsWith("·") || core.endsWith("·")) {
    const leadDot = core.startsWith("·") ? "· " : "";
    const trailDot = core.endsWith("·") ? " ·" : "";
    const rest = core.replace(/^·\s*/, "").replace(/\s*·$/, "").trim();
    if (rest) {
      const tr = translateText(rest, "en");
      if (tr !== rest) return `${leading}${leadDot}${tr}${trailDot}${trailing}`;
    }
  }
  if (core.includes(" · ")) {
    const parts = core.split(" · ");
    const translated = parts.map((p) => translateText(p, "en"));
    if (translated.some((t, i) => t !== parts[i])) {
      return leading + translated.join(" · ") + trailing;
    }
  }
  if (core.includes(" / ")) {
    const parts = core.split(" / ");
    const translated = parts.map((p) => translateText(p, "en"));
    if (translated.some((t, i) => t !== parts[i])) {
      return leading + translated.join(" / ") + trailing;
    }
  }

  // 4. Strip trailing colon or punctuation and retry exact match
  const trailingPunct = core.match(/([：:。.…!！?？,，;；]+)$/)?.[1] ?? "";
  if (trailingPunct) {
    const stem = core.slice(0, core.length - trailingPunct.length).trim();
    const stemTr = EN_DICT[stem];
    if (stemTr !== undefined) {
      const enPunct =
        trailingPunct.includes("：") ? ": "
        : trailingPunct.includes("…") ? "…"
        : trailingPunct.includes("。") ? "."
        : trailingPunct.includes("？") ? "?"
        : trailingPunct.includes("！") ? "!"
        : trailingPunct;
      return leading + stemTr + enPunct + trailing;
    }
  }

  // 5. Substring phrase replacement for composite sentences (only keys >= 2 chars)
  // Insert spaces cleanly when Latin word chars abut.
  let out = core;
  for (const k of getSortedDictKeys()) {
    if (k.length < 2) continue;
    if (out.includes(k)) {
      const rep = EN_DICT[k];
      out = out.split(k).reduce((acc, part, idx) => {
        if (idx === 0) return part;
        const needPre = acc.length > 0 && /[A-Za-z0-9]$/.test(acc) && /^[A-Za-z0-9]/.test(rep);
        const needPost = part.length > 0 && /[A-Za-z0-9]$/.test(rep) && /^[A-Za-z0-9]/.test(part);
        return acc + (needPre ? " " : "") + rep + (needPost ? " " : "") + part;
      }, "");
      if (!CJK_RE.test(out)) break;
    }
  }
  if (out !== core && !CJK_RE.test(out)) {
    for (const [zhP, enP] of PUNCT_MAP) {
      out = out.split(zhP).join(enP);
    }
    return leading + out.replace(/\s{2,}/g, " ").replace(/\s+([,.;:!?)])/g, "$1").trim() + trailing;
  }

  return input;
}

export function msg(text: string): string {
  return translateText(text, currentLocale);
}

export function tr(text: string, vars?: Record<string, string | number>): string {
  let out = translateText(text, currentLocale);
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      out = out.split(`{${k}}`).join(String(v));
    }
  }
  return out;
}

const SKIP_TAGS = new Set(["SCRIPT", "STYLE", "NOSCRIPT", "TEXTAREA", "CODE", "PRE"]);
const TRANSLATED_ATTRS = ["placeholder", "title", "aria-label", "alt"] as const;

function shouldSkipTextNode(node: Text): boolean {
  const el = node.parentElement;
  if (!el) return true;
  if (SKIP_TAGS.has(el.tagName)) return true;
  if (el.isContentEditable) return true;
  if (el.closest(".monaco-editor, [data-no-i18n], pre")) return true;
  return false;
}

function translateElementAttrs(el: Element) {
  if (el.tagName === "SCRIPT" || el.tagName === "STYLE") return;
  if (el.closest?.(".monaco-editor, [data-no-i18n]")) return;
  for (const attr of TRANSLATED_ATTRS) {
    const val = el.getAttribute(attr);
    if (val && CJK_RE.test(val)) {
      const next = translateText(val, "en");
      if (next !== val) el.setAttribute(attr, next);
    }
  }
}

function translateSubtree(root: Node) {
  if (root.nodeType === Node.TEXT_NODE) {
    const tn = root as Text;
    if (!shouldSkipTextNode(tn)) {
      const val = tn.nodeValue;
      if (val && CJK_RE.test(val)) {
        const next = translateText(val, "en");
        if (next !== val) tn.nodeValue = next;
      }
    }
    return;
  }
  if (root.nodeType !== Node.ELEMENT_NODE && root.nodeType !== Node.DOCUMENT_NODE) return;
  if (root.nodeType === Node.ELEMENT_NODE) {
    translateElementAttrs(root as Element);
  }
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  let cur = walker.nextNode();
  while (cur) {
    if (cur.nodeType === Node.TEXT_NODE) {
      const tn = cur as Text;
      if (!shouldSkipTextNode(tn)) {
        const val = tn.nodeValue;
        if (val && CJK_RE.test(val)) {
          const next = translateText(val, "en");
          if (next !== val) tn.nodeValue = next;
        }
      }
    } else if (cur.nodeType === Node.ELEMENT_NODE) {
      translateElementAttrs(cur as Element);
    }
    cur = walker.nextNode();
  }
}

function useDomI18n(locale: Locale) {
  useEffect(() => {
    document.documentElement.lang = locale;
    if (locale !== "en") return;
    let active = true;
    translateSubtree(document.body);
    const observer = new MutationObserver((mutations) => {
      if (!active) return;
      observer.disconnect();
      try {
        for (const m of mutations) {
          if (m.type === "characterData") {
            translateSubtree(m.target);
          } else if (m.type === "attributes" && m.target.nodeType === Node.ELEMENT_NODE) {
            translateElementAttrs(m.target as Element);
          } else if (m.type === "childList") {
            m.addedNodes.forEach((n) => translateSubtree(n));
          }
        }
      } finally {
        if (active) {
          observer.observe(document.body, {
            childList: true,
            subtree: true,
            characterData: true,
            attributes: true,
            attributeFilter: [...TRANSLATED_ATTRS],
          });
        }
      }
    });
    observer.observe(document.body, {
      childList: true,
      subtree: true,
      characterData: true,
      attributes: true,
      attributeFilter: [...TRANSLATED_ATTRS],
    });
    return () => {
      active = false;
      observer.disconnect();
    };
  }, [locale]);
}

interface I18nContextValue {
  locale: Locale;
  setLocale: (next: Locale) => void;
  t: (zh: string, vars?: Record<string, string | number>) => string;
  msg: (zh: string) => string;
}

const I18nContext = createContext<I18nContextValue>({
  locale: "en",
  setLocale: () => {},
  t: (zh) => zh,
  msg: (zh) => zh,
});

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(() => currentLocale);

  const setLocale = (next: Locale) => {
    if (next === locale) return;
    setStoredLocale(next);
    setLocaleState(next);
  };

  useDomI18n(locale);

  const value = useMemo<I18nContextValue>(
    () => ({
      locale,
      setLocale,
      t: (zh, vars) => tr(zh, vars),
      msg: (zh) => translateText(zh, locale),
    }),
    [locale],
  );

  return createElement(
    I18nContext.Provider,
    { value },
    createElement(Fragment, { key: locale }, children),
  );
}

export function useI18n() {
  return useContext(I18nContext);
}
