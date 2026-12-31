import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowLeft,
  ChartColumn,
  ChevronLeft,
  ChevronRight,
  Copy,
  Eye,
  LayoutGrid,
  List,
  MessagesSquare,
  Play,
  Plus,
  RefreshCw,
  Save,
  Search,
  Table2,
  Trash2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { appsTabForFocusedTool } from "@/lib/dynamic-chart";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { askConfirm } from "@/components/confirm-dialog";
import { api } from "@/lib/api";
import { useStudio } from "@/lib/store";
import { cn } from "@/lib/utils";
import type { ToolDef } from "@/types/studio";
import {
  appPublishStatus,
  chartPagingIssue,
  chartPagingSummary,
  defaultToolInput,
  formatChartDescription,
  hasMissingRequiredParams,
  KIND_COLOR,
  KIND_DESC,
  STATUS_META,
  toolDomain,
  type AppPublishStatus,
} from "./appMeta";
import { paint } from "./chart";
import { DynamicChartsTab } from "./DynamicChartsTab";
import { Gallery, handoff, mapping, Thumb, transfer } from "./Gallery";
import {
  fieldLabel,
  fields,
  groups,
  issue,
  noX,
  single,
  types,
  type Chart,
  type Kind,
  type Row,
} from "./schema";

type CachedDebugResult = {
  rows: Row[];
  truncated: boolean;
  fetchedAt: number;
};

const DEBUG_CACHE_TTL_MS = 5 * 60 * 1000;
const PREVIEW_TABLE_PAGE_SIZE = 10;

function FieldSelect({
  value,
  options,
  label,
  change,
}: {
  value: string;
  options: string[];
  label: string;
  change: (v: string) => void;
}) {
  return (
    <Select value={value} onValueChange={change}>
      <SelectTrigger aria-label={label} className="min-w-0 w-full">
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {options.filter(Boolean).map((k) => (
          <SelectItem key={k} value={k}>
            {k}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

const box = "rounded-xl border bg-card p-4 space-y-3 min-w-0";
const muted = "text-xs text-muted-foreground";

function Plot({
  c,
  rows,
  raw = false,
}: {
  c: Chart;
  rows: Row[];
  raw?: boolean;
}) {
  if (raw || c.kind === "table") {
    const keys = (raw ? Object.keys(rows[0] ?? {}) : [c.x, ...c.y]).filter(
      Boolean,
    );
    return (
      <div className="max-h-[330px] overflow-auto">
        <Table className="text-xs">
          <TableHeader>
            <TableRow>
              {keys.map((k) => (
                <TableHead key={k}>{fieldLabel(c, k)}</TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r, i) => (
              <TableRow key={i}>
                {keys.map((k) => (
                  <TableCell key={k}>{String(r[k] ?? "—")}</TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    );
  }
  return <ChartSurface key={c.kind} c={c} rows={rows} />;
}

// Keep imperative chart DOM separate from the React-managed table.
function ChartSurface({ c, rows }: { c: Chart; rows: Row[] }) {
  const el = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const host = el.current!;
    const dispose = paint(host, c, rows);
    return () => {
      dispose?.();
      host.replaceChildren();
    };
  }, [c, rows]);
  const h =
    c.kind === "number"
      ? "min-h-[140px]"
      : c.kind === "gauge"
        ? "h-[240px]"
        : "h-[300px]";
  return (
    <div ref={el} data-chart-host className={`${h} overflow-auto text-xs`} />
  );
}

function mappedCols(c: Chart): Array<{ key: string; label: string; role: string }> {
  const out: Array<{ key: string; label: string; role: string }> = [];
  if (!noX(c.kind) && c.x) {
    out.push({
      key: c.x,
      label: fieldLabel(c, c.x),
      role: c.kind === "table" ? "首列" : c.kind === "row" ? "Y 轴" : "X 轴",
    });
  }
  for (const y of c.y) {
    out.push({
      key: y,
      label: fieldLabel(c, y),
      role:
        c.kind === "table"
          ? "展示列"
          : noX(c.kind)
            ? "主指标"
            : c.kind === "row"
              ? "X 轴指标"
              : "指标",
    });
  }
  return out;
}

export default function Apps() {
  const { workspace: ws, state, refreshWorkspace, dispatch } = useStudio();
  const tools = useMemo(
    () => ws.tools.filter((t) => t.kind === "sql"),
    [ws.tools],
  );
  const apps = useMemo(() => ws.charts ?? [], [ws.charts]);
  const toolMap = useMemo(
    () => new Map(tools.map((t) => [t.id, t])),
    [tools],
  );
  const seed = handoff?.workspace === ws.id ? handoff : undefined;

  const focusedToolId = useMemo(() => {
    const rawFocus = state.focus ?? "";
    if (!rawFocus.startsWith("tool:")) return "";
    const id = rawFocus.slice("tool:".length).trim();
    return id;
  }, [state.focus]);

  // Editor state (kept intact for create/edit flow)
  const [chart, set] = useState<Chart | undefined>(seed?.chart);
  const [tid, toolId] = useState(seed?.chart.toolId || "");
  const [rows, data] = useState<Row[]>(seed?.rows ?? []);
  const [params, input] = useState(JSON.stringify(seed?.input ?? {}, null, 2));
  const [gallery, pick] = useState(false);
  const [raw, show] = useState(false);
  const [chat, preview] = useState(false);
  const [style, format] = useState(false);
  const [busy, loading] = useState(false);
  const [error, warn] = useState("");
  const [detail, expand] = useState(false);

  // List & Tab state (dynamic charts is the default tab; a focused tool selects its tab on mount)
  const [mainTab, setMainTab] = useState<"dynamic" | "apps" | "components">(
    () =>
      focusedToolId
        ? appsTabForFocusedTool(toolMap.get(focusedToolId))
        : "dynamic",
  );
  const [q, search] = useState("");
  const [statusFilter, setStatusFilter] = useState<"all" | AppPublishStatus>("all");
  const [kindFilter, setKindFilter] = useState<"all" | Kind>("all");
  const [domainFilter, setDomainFilter] = useState("all");
  const [viewMode, setViewMode] = useState<"grid" | "list">("grid");
  const [groupBy, setGroupBy] = useState<"status" | "domain" | "kind" | "none">("status");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(8);
  const [toolFilterId, setToolFilterId] = useState<string>(focusedToolId);
  const lastAppliedFocusRef = useRef<string>(focusedToolId);

  useEffect(() => {
    if (focusedToolId === lastAppliedFocusRef.current) return;
    lastAppliedFocusRef.current = focusedToolId;
    setToolFilterId(focusedToolId);
    if (focusedToolId) {
      setMainTab(
        appsTabForFocusedTool(toolMap.get(focusedToolId)),
      );
      setPage(1);
    }
  }, [focusedToolId, toolMap]);

  // Component library state
  const [compFilter, setCompFilter] = useState<"all" | "used" | "unused">("all");
  const [compSelected, setCompSelected] = useState<Kind>("row");
  const [compAppId, setCompAppId] = useState<string | null>(null);
  const [compMode, setCompMode] = useState<"chart" | "table">("chart");

  // Preview Drawer state
  const [previewAppId, setPreviewAppId] = useState<string | null>(null);
  const [drawerTab, setDrawerTab] = useState<"chart" | "table">("chart");
  const [drawerTablePage, setDrawerTablePage] = useState(1);
  const [drawerParams, setDrawerParams] = useState("{}");
  const [drawerRows, setDrawerRows] = useState<Row[] | null>(null);
  const [drawerTruncated, setDrawerTruncated] = useState(false);
  const [drawerBusy, setDrawerBusy] = useState(false);
  const [drawerError, setDrawerError] = useState("");

  // Shared debug result cache (avoid re-querying SQL on quick tab/card switches)
  const debugCacheRef = useRef<Map<string, CachedDebugResult>>(new Map());
  const [compRows, setCompRows] = useState<Row[] | null>(null);
  const [compTruncated, setCompTruncated] = useState(false);
  const [compBusy, setCompBusy] = useState(false);
  const [compError, setCompError] = useState("");

  useEffect(() => {
    transfer();
  }, []);

  const fetchDebugRows = useCallback(
    async (
      targetTool: ToolDef,
      parsedInput: Record<string, unknown>,
      force = false,
    ): Promise<CachedDebugResult> => {
      const key = `${ws.id}:${targetTool.id}:${targetTool.revision}:${JSON.stringify(parsedInput)}`;
      const cached = debugCacheRef.current.get(key);
      if (!force && cached && Date.now() - cached.fetchedAt < DEBUG_CACHE_TTL_MS) {
        return cached;
      }
      const result = await api.debugTool(ws.id, targetTool, parsedInput);
      const next: CachedDebugResult = {
        rows: result.rows ?? [],
        truncated: Boolean(result.truncated),
        fetchedAt: Date.now(),
      };
      debugCacheRef.current.set(key, next);
      return next;
    },
    [ws.id],
  );

  const tool = tools.find((t) => t.id === tid);

  function choose(id: string) {
    toolId(id);
    data([]);
    warn("");
    show(false);
    format(false);
    input(JSON.stringify(defaultToolInput(toolMap.get(id)), null, 2));
  }

  function openEditor(a: Chart, copy = false) {
    setPreviewAppId(null);
    choose(a.toolId);
    set(copy ? { ...a, id: "", revision: 0, name: a.name + " 副本" } : a);
  }

  async function removeApp(a: Chart) {
    const links = ws.endpoints.filter((ep) => ep.appIds.includes(a.id));
    if (links.length > 0) {
      toast.error(`请先从端点「${links.map((l) => l.name || l.slug).join("、")}」解除绑定`);
      return;
    }
    if (
      !(await askConfirm({
        title: "删除 MCP App",
        description: `确认删除「${a.name}」？已发布版本不受影响。`,
        destructive: true,
      }))
    ) {
      return;
    }
    try {
      await api.deleteChart(ws.id, a.id);
      if (previewAppId === a.id) setPreviewAppId(null);
      await refreshWorkspace(ws.id);
      toast.success(`已删除「${a.name}」`);
    } catch (e) {
      toast.error(String(e));
    }
  }

  async function run() {
    if (!tool) return;
    loading(true);
    warn("");
    data([]);
    try {
      const result = await api.debugTool(ws.id, tool, JSON.parse(params));
      if (!result.rows.length) {
        warn("未返回数据，请检查参数或工具 SQL");
        return;
      }
      data(result.rows);
      if (!chart) pick(true);
      if (result.truncated) toast.info("结果已按工具行数上限截断");
    } catch (e) {
      warn(e instanceof Error ? e.message : String(e));
    } finally {
      loading(false);
    }
  }

  function back() {
    set(undefined);
    choose("");
    pick(false);
  }

  const runDrawerQuery = useCallback(
    async (a: Chart, paramText: string, force = false) => {
      const t = toolMap.get(a.toolId);
      if (!t) {
        setDrawerError("关联的 SQL 工具不存在");
        return;
      }
      let parsed: Record<string, unknown> = {};
      try {
        const rawParsed = JSON.parse(paramText || "{}");
        if (!rawParsed || typeof rawParsed !== "object" || Array.isArray(rawParsed)) {
          throw new Error("参数须为 JSON 对象");
        }
        parsed = rawParsed as Record<string, unknown>;
      } catch (err) {
        setDrawerError(err instanceof Error ? err.message : "参数 JSON 无效");
        return;
      }
      setDrawerBusy(true);
      setDrawerError("");
      try {
        const res = await fetchDebugRows(t, parsed, force);
        setDrawerRows(res.rows);
        setDrawerTruncated(res.truncated);
        setDrawerTablePage(1);
      } catch (err) {
        setDrawerRows(null);
        setDrawerError(err instanceof Error ? err.message : String(err));
      } finally {
        setDrawerBusy(false);
      }
    },
    [fetchDebugRows, toolMap],
  );

  function openPreview(a: Chart) {
    const t = toolMap.get(a.toolId);
    const initArgs = defaultToolInput(t);
    const initText = JSON.stringify(initArgs, null, 2);
    setPreviewAppId(a.id);
    setDrawerTab(a.kind === "table" ? "table" : "chart");
    setDrawerTablePage(1);
    setDrawerParams(initText);
    setDrawerRows(null);
    setDrawerTruncated(false);
    setDrawerError("");
    if (t && !hasMissingRequiredParams(t, initArgs)) {
      void runDrawerQuery(a, initText, false);
    }
  }

  function clearToolFilter() {
    setToolFilterId("");
    lastAppliedFocusRef.current = "";
    setPage(1);
    if (focusedToolId) {
      dispatch({ type: "SET_PAGE", page: "apps" });
    }
  }

  function startNewApp() {
    const preselected =
      (toolFilterId && toolMap.has(toolFilterId) ? toolFilterId : "") ||
      tools[0]?.id ||
      "";
    if (preselected) choose(preselected);
    else dispatch({ type: "SET_PAGE", page: "tools" });
  }

  const focusedTool = toolFilterId ? toolMap.get(toolFilterId) : undefined;
  const scopedApps = useMemo(
    () =>
      toolFilterId ? apps.filter((a) => a.toolId === toolFilterId) : apps,
    [apps, toolFilterId],
  );

  // Stats & derived filters
  const statusCounts = useMemo(() => {
    const counts = { all: scopedApps.length, published: 0, outdated: 0, unpublished: 0 };
    for (const a of scopedApps) {
      counts[appPublishStatus(a, ws.publishedApps)]++;
    }
    return counts;
  }, [scopedApps, ws.publishedApps]);

  const domains = useMemo(() => {
    const setD = new Set<string>();
    for (const a of scopedApps) {
      setD.add(toolDomain(toolMap.get(a.toolId)?.name));
    }
    return Array.from(setD).sort();
  }, [scopedApps, toolMap]);

  const kindCounts = useMemo(() => {
    const counts = new Map<Kind, number>();
    for (const a of apps) counts.set(a.kind, (counts.get(a.kind) ?? 0) + 1);
    return counts;
  }, [apps]);

  const scopedKindCounts = useMemo(() => {
    const counts = new Map<Kind, number>();
    for (const a of scopedApps) counts.set(a.kind, (counts.get(a.kind) ?? 0) + 1);
    return counts;
  }, [scopedApps]);

  const visible = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return scopedApps.filter((a) => {
      const t = toolMap.get(a.toolId);
      const st = appPublishStatus(a, ws.publishedApps);
      if (statusFilter !== "all" && st !== statusFilter) return false;
      if (kindFilter !== "all" && a.kind !== kindFilter) return false;
      if (domainFilter !== "all" && toolDomain(t?.name) !== domainFilter) return false;
      if (needle) {
        const hay = [
          a.name,
          t?.name ?? "",
          ...Object.values(a.fieldLabels ?? {}),
        ]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
  }, [scopedApps, toolMap, ws.publishedApps, q, statusFilter, kindFilter, domainFilter]);

  const totalPages = Math.max(1, Math.ceil(visible.length / pageSize));
  const safePage = Math.min(page, totalPages);
  const pageItems = useMemo(
    () => visible.slice((safePage - 1) * pageSize, safePage * pageSize),
    [visible, safePage, pageSize],
  );

  // Component library derived state
  const allKindDefs = useMemo(
    () => groups.flatMap((g) => g.items.map((item) => ({ ...item, group: g.title }))),
    [],
  );
  const usedKindCount = useMemo(
    () => allKindDefs.filter((d) => (kindCounts.get(d.kind) ?? 0) > 0).length,
    [allKindDefs, kindCounts],
  );
  const activeCompApps = useMemo(
    () => apps.filter((a) => a.kind === compSelected),
    [apps, compSelected],
  );
  const activeCompApp = useMemo(() => {
    if (compAppId === "__sample__") return null;
    return activeCompApps.find((a) => a.id === compAppId) ?? activeCompApps[0] ?? null;
  }, [activeCompApps, compAppId]);

  useEffect(() => {
    if (mainTab !== "components" || tid) return;
    if (!activeCompApp) {
      setCompRows(null);
      setCompError("");
      setCompTruncated(false);
      return;
    }
    const t = toolMap.get(activeCompApp.toolId);
    const initArgs = defaultToolInput(t);
    if (!t || hasMissingRequiredParams(t, initArgs)) {
      setCompRows(null);
      setCompError("该工具包含未填默认值的必填参数，请打开预览抽屉填写参数运行。");
      return;
    }
    let cancelled = false;
    setCompBusy(true);
    setCompError("");
    void fetchDebugRows(t, initArgs, false)
      .then((res) => {
        if (cancelled) return;
        setCompRows(res.rows);
        setCompTruncated(res.truncated);
      })
      .catch((err) => {
        if (cancelled) return;
        setCompRows(null);
        setCompError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (!cancelled) setCompBusy(false);
      });
    return () => {
      cancelled = true;
    };
  }, [mainTab, tid, activeCompApp, toolMap, fetchDebugRows]);

  const previewApp = previewAppId
    ? apps.find((a) => a.id === previewAppId) ?? null
    : null;
  const previewTool = previewApp ? toolMap.get(previewApp.toolId) : undefined;
  const previewLinks = previewApp
    ? ws.endpoints.filter((ep) => ep.appIds.includes(previewApp.id))
    : [];
  const drawerTotalTablePages = drawerRows
    ? Math.max(1, Math.ceil(drawerRows.length / PREVIEW_TABLE_PAGE_SIZE))
    : 1;
  const drawerSafeTablePage = Math.min(drawerTablePage, drawerTotalTablePages);
  const drawerSliceRows = drawerRows
    ? drawerTab === "table"
      ? drawerRows.slice(
          (drawerSafeTablePage - 1) * PREVIEW_TABLE_PAGE_SIZE,
          drawerSafeTablePage * PREVIEW_TABLE_PAGE_SIZE,
        )
      : drawerRows
    : [];

  function renderStatusBadge(a: Chart) {
    const st = appPublishStatus(a, ws.publishedApps);
    const meta = STATUS_META[st];
    return (
      <Badge variant="outline" className={cn("gap-1.5 text-[11.5px] font-medium", meta.badgeClass)}>
        <span className={cn("size-1.5 rounded-full", meta.dotClass)} />
        {meta.label}
      </Badge>
    );
  }

  function renderAppCard(a: Chart) {
    const t = toolMap.get(a.toolId);
    const links = ws.endpoints.filter((ep) => ep.appIds.includes(a.id));
    const isSelected = previewAppId === a.id;
    return (
      <Card
        key={a.id}
        className={cn(
          "flex flex-col gap-0 overflow-hidden p-0 transition-colors",
          isSelected
            ? "border-teal-600 ring-1 ring-teal-600/30 dark:border-teal-400 dark:ring-teal-400/30"
            : "hover:border-teal-600/50 dark:hover:border-teal-400/50",
        )}
      >
        <div className="border-b bg-muted/25 px-3 py-2">
          <Thumb kind={a.kind} className="h-[68px]! w-full!" />
        </div>
        <div className="flex flex-1 flex-col gap-2 p-3">
          <div className="min-w-0 space-y-1">
            <div className="flex items-center justify-between gap-2">
              <span className="truncate text-[13.5px] font-semibold text-foreground">
                {a.name}
              </span>
              {renderStatusBadge(a)}
            </div>
            <div className="flex items-center gap-1.5 text-[11.5px] text-muted-foreground min-w-0">
              <span className="inline-flex shrink-0 items-center gap-1 font-medium text-foreground/80">
                <span
                  className="size-1.5 rounded-full"
                  style={{ backgroundColor: KIND_COLOR[a.kind] }}
                />
                {types[a.kind]}
              </span>
              <span aria-hidden>·</span>
              <span className="truncate font-mono">
                {t?.name ?? a.toolId}
              </span>
            </div>
          </div>

          <div className="mt-auto flex flex-wrap items-center justify-between gap-1.5 border-t pt-2">
            <Button
              variant="ghost"
              size="xs"
              className="max-w-[120px] truncate px-1.5 text-muted-foreground"
              onClick={() =>
                dispatch({
                  type: "SET_PAGE",
                  page: "endpoints",
                  focus: `apps:${a.id}`,
                })
              }
            >
              {links.length ? `端点 ${links.length}` : "绑定端点"}
            </Button>
            <div className="flex items-center gap-1 shrink-0">
              <Button variant="secondary" size="xs" onClick={() => openPreview(a)}>
                <Eye />
                预览
              </Button>
              <Button variant="ghost" size="xs" onClick={() => openEditor(a)}>
                编辑
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label="复制"
                onClick={() => openEditor(a, true)}
              >
                <Copy />
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label="删除"
                onClick={() => void removeApp(a)}
              >
                <Trash2 />
              </Button>
            </div>
          </div>
        </div>
      </Card>
    );
  }

  function renderAppListRow(a: Chart) {
    const t = toolMap.get(a.toolId);
    const links = ws.endpoints.filter((ep) => ep.appIds.includes(a.id));
    const isSelected = previewAppId === a.id;
    return (
      <div
        key={a.id}
        className={cn(
          "flex flex-col gap-2.5 px-3.5 py-2.5 transition-colors sm:flex-row sm:items-center",
          isSelected ? "bg-teal-600/8 dark:bg-teal-400/10" : "hover:bg-muted/25",
        )}
      >
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <div className="shrink-0 overflow-hidden rounded-md border bg-muted/20 px-1">
            <Thumb kind={a.kind} className="h-[38px]! w-[64px]!" />
          </div>
          <div className="min-w-0 flex-1 space-y-0.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="truncate text-[13.5px] font-semibold text-foreground">
                {a.name}
              </span>
              <Badge variant="secondary" className="gap-1 text-[11px] font-normal">
                <span
                  className="size-1.5 rounded-full"
                  style={{ backgroundColor: KIND_COLOR[a.kind] }}
                />
                {types[a.kind]}
              </Badge>
              {renderStatusBadge(a)}
            </div>
            <div className="truncate font-mono text-[11.5px] text-muted-foreground">
              {t?.name ?? a.toolId}
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-1.5 sm:ml-auto sm:shrink-0 sm:justify-end">
          <Button
            variant="ghost"
            size="xs"
            className="px-1.5 text-muted-foreground"
            onClick={() =>
              dispatch({
                type: "SET_PAGE",
                page: "endpoints",
                focus: `apps:${a.id}`,
              })
            }
          >
            {links.length ? `端点 ${links.length}` : "绑定端点"}
          </Button>
          <div className="flex items-center gap-1">
            <Button variant="secondary" size="xs" onClick={() => openPreview(a)}>
              <Eye />
              预览
            </Button>
            <Button variant="ghost" size="xs" onClick={() => openEditor(a)}>
              编辑
            </Button>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label="复制"
              onClick={() => openEditor(a, true)}
            >
              <Copy />
            </Button>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label="删除"
              onClick={() => void removeApp(a)}
            >
              <Trash2 />
            </Button>
          </div>
        </div>
      </div>
    );
  }

  // Editor helpers
  const c = chart;
  const patch = (v: Partial<Chart>) => {
    if (c) set({ ...c, ...v });
    show(false);
  };
  const { keys, numbers } = fields(rows);
  const errorText = c ? issue(c, rows) : "";
  const pagingError = c ? chartPagingIssue(c) : "";
  const hasCursorParam = (tool?.params ?? []).some(
    (p) => p.name.trim() === "cursor",
  );
  const cursorFieldOptions = Array.from(
    new Set([c?.paging?.cursorField ?? "", ...keys].filter(Boolean)),
  );
  const opts = c?.kind === "table" ? keys : numbers;
  const remaining = opts.filter((k) => k !== c?.x && !c?.y.includes(k));
  const controls = (
    <div className="space-y-2">
      {tool && tool.params.length > 0 && (
        <Label className="grid gap-1">
          运行参数 · JSON{" "}
          <span className={muted}>
            {tool.params
              .map((p) => p.name + (p.required ? " *" : ""))
              .join("、")}
          </span>
          <Textarea
            className="min-h-20 font-mono text-xs"
            value={params}
            onChange={(e) => {
              input(e.target.value);
              data([]);
            }}
          />
        </Label>
      )}
      <Button
        size="sm"
        variant={c ? "outline" : "default"}
        disabled={busy || !tool}
        onClick={run}
      >
        <Play />
        {busy ? "运行中…" : rows.length ? "重新运行" : "运行工具"}
      </Button>
      {error && (
        <div role="alert" className="text-destructive break-all">
          {error}
        </div>
      )}
    </div>
  );
  const plot = c && (
    <div className={box}>
      <div className="flex justify-between items-center gap-2">
        <h3 className="font-semibold break-all">{c.name}</h3>
        <span className={muted}>{types[c.kind]}</span>
      </div>
      <Plot c={c} rows={rows} raw={raw} />
    </div>
  );

  // Render grouped list rows for current page
  const groupedPageItems = useMemo(() => {
    const map = new Map<string, Chart[]>();
    for (const a of pageItems) {
      const t = toolMap.get(a.toolId);
      const st = appPublishStatus(a, ws.publishedApps);
      const key =
        groupBy === "status"
          ? STATUS_META[st].label
          : groupBy === "domain"
            ? toolDomain(t?.name)
            : groupBy === "kind"
              ? types[a.kind]
              : "全部应用";
      const list = map.get(key) ?? [];
      list.push(a);
      map.set(key, list);
    }
    return Array.from(map.entries());
  }, [pageItems, groupBy, toolMap, ws.publishedApps]);

  const pageNumbers = useMemo(() => {
    const out: number[] = [];
    for (let i = 1; i <= totalPages; i++) out.push(i);
    return out;
  }, [totalPages]);

  return (
    <div className="space-y-4 text-[13px]">
      {!tid ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-[20px] leading-[28px] font-semibold tracking-[-0.02em]">
              MCP Apps
            </h2>
            {mainTab === "apps" && <Button size="sm" onClick={startNewApp}>
              <Plus />
              {tools.length ? "新建应用" : "开发工具"}
            </Button>}
          </div>

          <Tabs
            value={mainTab}
            onValueChange={(v) => setMainTab(v as "dynamic" | "apps" | "components")}
            className="space-y-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-2.5">
              <TabsList className="h-auto max-w-full flex-wrap">
                <TabsTrigger value="dynamic" className="gap-1.5">
                  <ChartColumn className="size-3.5" />
                  动态图表
                </TabsTrigger>
                <TabsTrigger value="apps" className="gap-1.5">
                  固定应用
                  <Badge variant="secondary" className="h-5 px-1.5 text-[11px] tabular-nums">
                    {scopedApps.length}
                  </Badge>
                </TabsTrigger>
                <TabsTrigger value="components" className="gap-1.5">
                  组件样式库
                  <Badge variant="secondary" className="h-5 px-1.5 text-[11px] tabular-nums">
                    {allKindDefs.length}
                  </Badge>
                </TabsTrigger>
              </TabsList>
              {toolFilterId && (
                <div className="flex items-center gap-1.5 rounded-md border border-teal-600/35 bg-teal-600/8 px-2.5 py-1 text-xs dark:border-teal-400/35 dark:bg-teal-400/10">
                  <span className="text-muted-foreground">当前工具</span>
                  <span className="max-w-[220px] truncate font-mono font-medium text-foreground">
                    {focusedTool?.name ?? toolFilterId}
                  </span>
                  <Button
                    variant="ghost"
                    size="icon-xs"
                    aria-label="清除工具筛选"
                    onClick={clearToolFilter}
                  >
                    <X className="size-3.5" />
                  </Button>
                </div>
              )}
            </div>

            {/* TAB 0: Dynamic Charts (SQL tools with the dynamic chart switch on) */}
            <TabsContent value="dynamic" className="mt-0 space-y-3">
              <DynamicChartsTab key={toolFilterId} toolFilterId={toolFilterId} />
            </TabsContent>

            {/* TAB 1: Configured Apps */}
            <TabsContent value="apps" className="mt-0 space-y-3">
              {/* Compact Filter toolbar */}
              <div className="space-y-2 border-b pb-3">
                <div className="flex flex-wrap items-center gap-2">
                  <div className="relative min-w-[180px] flex-1 sm:max-w-[260px]">
                    <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
                    <Input
                      className="h-8 pl-8 text-xs"
                      placeholder="搜索应用或工具"
                      value={q}
                      onChange={(e) => {
                        search(e.target.value);
                        setPage(1);
                      }}
                    />
                  </div>

                  <Tabs
                    value={statusFilter}
                    onValueChange={(v) => {
                      setStatusFilter(v as "all" | AppPublishStatus);
                      setPage(1);
                    }}
                    className="min-w-0 max-w-full [&_[role=tablist]]:h-auto [&_[role=tablist]]:max-w-full [&_[role=tablist]]:flex-wrap"
                  >
                    <TabsList className="h-8">
                      <TabsTrigger value="all" className="text-xs tabular-nums">
                        全部 {statusCounts.all}
                      </TabsTrigger>
                      <TabsTrigger value="published" className="text-xs tabular-nums">
                        已发布 {statusCounts.published}
                      </TabsTrigger>
                      {statusCounts.outdated > 0 && (
                        <TabsTrigger value="outdated" className="text-xs tabular-nums">
                          待更新 {statusCounts.outdated}
                        </TabsTrigger>
                      )}
                      <TabsTrigger value="unpublished" className="text-xs tabular-nums">
                        未发布 {statusCounts.unpublished}
                      </TabsTrigger>
                    </TabsList>
                  </Tabs>

                  <div className="ml-auto flex flex-wrap items-center gap-2">
                    <Select
                      value={domainFilter}
                      onValueChange={(v) => {
                        setDomainFilter(v);
                        setPage(1);
                      }}
                    >
                      <SelectTrigger aria-label="业务域筛选" className="h-8 w-[132px] text-xs">
                        <SelectValue placeholder="全部业务域" />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="all">全部业务域</SelectItem>
                        {domains.map((d) => (
                          <SelectItem key={d} value={d} className="font-mono text-xs">
                            {d}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>

                    {viewMode === "list" && (
                      <Select
                        value={groupBy}
                        onValueChange={(v) =>
                          setGroupBy(v as "status" | "domain" | "kind" | "none")
                        }
                      >
                        <SelectTrigger aria-label="分组方式" className="h-8 w-[124px] text-xs">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="status">按状态分组</SelectItem>
                          <SelectItem value="domain">按业务域分组</SelectItem>
                          <SelectItem value="kind">按类型分组</SelectItem>
                          <SelectItem value="none">不分组</SelectItem>
                        </SelectContent>
                      </Select>
                    )}

                    <Tabs
                      value={viewMode}
                      onValueChange={(v) => setViewMode(v as "grid" | "list")}
                    >
                      <TabsList className="h-8">
                        <TabsTrigger value="grid" className="gap-1 text-xs">
                          <LayoutGrid className="size-3.5" />
                          卡片
                        </TabsTrigger>
                        <TabsTrigger value="list" className="gap-1 text-xs">
                          <List className="size-3.5" />
                          列表
                        </TabsTrigger>
                      </TabsList>
                    </Tabs>
                  </div>
                </div>

                {/* Chart kind chips */}
                <div className="flex flex-wrap items-center gap-1.5">
                  <Button
                    size="xs"
                    variant={kindFilter === "all" ? "secondary" : "ghost"}
                    className="h-6 px-2 text-[11.5px]"
                    onClick={() => {
                      setKindFilter("all");
                      setPage(1);
                    }}
                  >
                    全部类型
                  </Button>
                  {Array.from(scopedKindCounts.entries()).map(([k]) => (
                    <Button
                      key={k}
                      size="xs"
                      variant={kindFilter === k ? "secondary" : "ghost"}
                      className="h-6 px-2 text-[11.5px]"
                      onClick={() => {
                        setKindFilter(k);
                        setPage(1);
                      }}
                    >
                      <span
                        className="size-1.5 rounded-full"
                        style={{ backgroundColor: KIND_COLOR[k] }}
                      />
                      {types[k]}
                    </Button>
                  ))}
                </div>
              </div>

              {/* Content area */}
              {!visible.length ? (
                <div className="rounded-xl border border-dashed bg-card py-14 text-center text-muted-foreground">
                  <ChartColumn className="mx-auto mb-3 size-6 opacity-60" />
                  {toolFilterId && scopedApps.length === 0 ? (
                    <div className="space-y-3">
                      <div>该工具暂无绑定应用</div>
                      <div className="flex items-center justify-center gap-2">
                        <Button size="xs" onClick={startNewApp}>
                          <Plus />
                          新建应用
                        </Button>
                        <Button variant="outline" size="xs" onClick={clearToolFilter}>
                          查看全部
                        </Button>
                      </div>
                    </div>
                  ) : q || statusFilter !== "all" || kindFilter !== "all" || domainFilter !== "all" ? (
                    "没有匹配的应用，请调整筛选条件"
                  ) : (
                    "暂无应用，运行 SQL 工具后选择图表类型"
                  )}
                </div>
              ) : viewMode === "grid" ? (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                  {pageItems.map(renderAppCard)}
                </div>
              ) : (
                <div className="space-y-3">
                  {groupedPageItems.map(([gTitle, list]) => (
                    <div key={gTitle} className="overflow-hidden rounded-xl border bg-card">
                      {groupBy !== "none" && (
                        <div className="flex items-center justify-between border-b bg-muted/40 px-3.5 py-2 text-xs">
                          <span className="font-semibold text-foreground">{gTitle}</span>
                          <span className="text-muted-foreground tabular-nums">
                            {list.length} 项
                          </span>
                        </div>
                      )}
                      <div className="divide-y">{list.map(renderAppListRow)}</div>
                    </div>
                  ))}
                </div>
              )}

              {/* Pagination bar (only when multi-page or >8 items) */}
              {(visible.length > 8 || totalPages > 1) && (
                <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-3 text-xs">
                  <div className="flex flex-wrap items-center gap-3 text-muted-foreground tabular-nums">
                    <span>
                      显示{" "}
                      <strong className="font-medium text-foreground">
                        {(safePage - 1) * pageSize + 1}–
                        {Math.min(visible.length, safePage * pageSize)}
                      </strong>{" "}
                      / 共{" "}
                      <strong className="font-medium text-foreground">
                        {visible.length}
                      </strong>{" "}
                      项
                    </span>
                    <div className="flex items-center gap-1.5">
                      <span>每页</span>
                      <Select
                        value={String(pageSize)}
                        onValueChange={(v) => {
                          setPageSize(Number(v) || 8);
                          setPage(1);
                        }}
                      >
                        <SelectTrigger aria-label="每页条数" className="h-7 w-[84px] text-xs">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="8">8 条</SelectItem>
                          <SelectItem value="12">12 条</SelectItem>
                          <SelectItem value="24">24 条</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <Button
                      variant="outline"
                      size="xs"
                      disabled={safePage <= 1}
                      onClick={() => setPage((p) => Math.max(1, p - 1))}
                    >
                      <ChevronLeft />
                      上一页
                    </Button>
                    {pageNumbers.map((n) => (
                      <Button
                        key={n}
                        size="xs"
                        variant={n === safePage ? "default" : "outline"}
                        className="min-w-7 tabular-nums"
                        onClick={() => setPage(n)}
                      >
                        {n}
                      </Button>
                    ))}
                    <Button
                      variant="outline"
                      size="xs"
                      disabled={safePage >= totalPages}
                      onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                    >
                      下一页
                      <ChevronRight />
                    </Button>
                  </div>
                </div>
              )}
            </TabsContent>

            {/* TAB 2: Component Library */}
            <TabsContent value="components" className="mt-0 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-2.5">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Button
                    size="xs"
                    variant={compFilter === "all" ? "secondary" : "ghost"}
                    onClick={() => setCompFilter("all")}
                  >
                    全部组件 {allKindDefs.length}
                  </Button>
                  <Button
                    size="xs"
                    variant={compFilter === "used" ? "secondary" : "ghost"}
                    onClick={() => setCompFilter("used")}
                  >
                    已使用 {usedKindCount}
                  </Button>
                  <Button
                    size="xs"
                    variant={compFilter === "unused" ? "secondary" : "ghost"}
                    onClick={() => setCompFilter("unused")}
                  >
                    未启用 {allKindDefs.length - usedKindCount}
                  </Button>
                </div>
                <span className="text-xs text-muted-foreground">
                  选定组件后，可切换预览已绑定的真实工具
                </span>
              </div>

              <div className="grid items-start gap-4 lg:grid-cols-[288px_minmax(0,1fr)]">
                <aside className="space-y-3">
                  {groups.map((g) => {
                    const items = g.items.filter((item) => {
                      const used = (kindCounts.get(item.kind) ?? 0) > 0;
                      if (compFilter === "used" && !used) return false;
                      if (compFilter === "unused" && used) return false;
                      return true;
                    });
                    if (!items.length) return null;
                    return (
                      <section key={g.title} className="space-y-1.5">
                        <div className="flex items-center justify-between px-1 text-[11.5px] font-medium text-muted-foreground">
                          <span>{g.title}</span>
                          <span className="tabular-nums">{items.length}</span>
                        </div>
                        <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2 lg:grid-cols-1">
                          {items.map((item) => {
                            const cnt = kindCounts.get(item.kind) ?? 0;
                            const active = compSelected === item.kind;
                            return (
                              <Button
                                key={item.kind}
                                variant="outline"
                                size="fit"
                                aria-pressed={active}
                                className={cn(
                                  "w-full justify-start gap-2.5 rounded-xl p-2 text-left",
                                  active
                                    ? "border-teal-600/70 bg-teal-600/8 dark:border-teal-400/70 dark:bg-teal-400/10"
                                    : "bg-card hover:border-teal-600/40 dark:hover:border-teal-400/40",
                                )}
                                onClick={() => {
                                  setCompSelected(item.kind);
                                  setCompAppId(null);
                                  setCompMode(item.kind === "table" ? "table" : "chart");
                                }}
                              >
                                <div className="shrink-0 overflow-hidden rounded-md border bg-muted/20 px-1">
                                  <Thumb kind={item.kind} className="h-[36px]! w-[60px]!" />
                                </div>
                                <div className="min-w-0 flex-1 space-y-0.5">
                                  <div className="flex items-center justify-between gap-1.5">
                                    <span className="truncate text-[13px] font-semibold">
                                      {types[item.kind]}
                                    </span>
                                    <Badge
                                      variant={cnt > 0 ? "secondary" : "outline"}
                                      className="shrink-0 text-[10.5px] tabular-nums"
                                    >
                                      {cnt > 0 ? `${cnt}` : "未启用"}
                                    </Badge>
                                  </div>
                                  <div className="truncate text-[11px] font-normal text-muted-foreground">
                                    {item.hint}
                                  </div>
                                </div>
                              </Button>
                            );
                          })}
                        </div>
                      </section>
                    );
                  })}
                </aside>

                <section className="min-w-0 overflow-hidden rounded-xl border bg-card">
                  <div className="flex flex-wrap items-start justify-between gap-3 border-b px-5 py-4">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className="size-2 rounded-full"
                          style={{ backgroundColor: KIND_COLOR[compSelected] }}
                        />
                        <h3 className="text-[16px] font-semibold">{types[compSelected]}</h3>
                        <Badge variant="outline" className="text-[11.5px]">
                          {KIND_DESC[compSelected].bestFor}
                        </Badge>
                        <Badge variant="secondary" className="font-mono text-[11px]">
                          {compSelected}
                        </Badge>
                      </div>
                      <p className="text-[12.5px] text-muted-foreground">
                        {KIND_DESC[compSelected].summary}
                      </p>
                    </div>
                    {activeCompApp && (
                      <Button
                        variant="outline"
                        size="xs"
                        onClick={() => openPreview(activeCompApp)}
                      >
                        <Eye />
                        打开预览抽屉
                      </Button>
                    )}
                  </div>

                  <div className="space-y-4 p-4 sm:p-5">
                    {/* Preview Stage */}
                    <div className="overflow-hidden rounded-lg border bg-background">
                      <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/25 px-3.5 py-2">
                        <div className="flex flex-wrap items-baseline gap-2 min-w-0">
                          <span className="text-[13px] font-semibold">
                            {activeCompApp
                              ? activeCompApp.name
                              : `${types[compSelected]} · 样式示意`}
                          </span>
                          {activeCompApp && (
                            <span className="font-mono text-[11.5px] text-muted-foreground">
                              {toolMap.get(activeCompApp.toolId)?.name}
                            </span>
                          )}
                        </div>
                        {activeCompApp && activeCompApp.kind !== "table" && (
                          <Tabs
                            value={compMode}
                            onValueChange={(v) => setCompMode(v as "chart" | "table")}
                          >
                            <TabsList className="h-7">
                              <TabsTrigger value="chart" className="text-xs">
                                图表
                              </TabsTrigger>
                              <TabsTrigger value="table" className="text-xs">
                                数据
                              </TabsTrigger>
                            </TabsList>
                          </Tabs>
                        )}
                      </div>
                      <div className="p-4">
                        {!activeCompApp ? (
                          <div className="flex flex-col items-center justify-center py-6">
                            <Thumb kind={compSelected} className="h-[180px]! w-full! max-w-[340px]" />
                            <span className="mt-2 text-xs text-muted-foreground">
                              {KIND_DESC[compSelected].bestFor}
                            </span>
                          </div>
                        ) : compBusy ? (
                          <div className="flex h-[220px] items-center justify-center text-xs text-muted-foreground">
                            正在查询真实工具数据…
                          </div>
                        ) : compError ? (
                          <div className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                            {compError}
                          </div>
                        ) : compRows && compRows.length > 0 ? (
                          <>
                            <Plot
                              c={activeCompApp}
                              rows={compRows}
                              raw={compMode === "table"}
                            />
                            {compTruncated && (
                              <div className="mt-2 text-right text-[11.5px] text-muted-foreground">
                                结果已按工具行数上限截断
                              </div>
                            )}
                          </>
                        ) : (
                          <div className="flex h-[180px] items-center justify-center text-xs text-muted-foreground">
                            该工具当前返回 0 行数据
                          </div>
                        )}
                      </div>
                    </div>

                    {/* Bound tools switcher */}
                    <div className="space-y-2.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[13px] font-semibold">
                          已绑定「{types[compSelected]}」的工具（{activeCompApps.length}）
                        </span>
                        <Button
                          size="xs"
                          variant="outline"
                          onClick={startNewApp}
                        >
                          <Plus />
                          新建应用
                        </Button>
                      </div>
                      <div className="grid gap-2 sm:grid-cols-2">
                        {activeCompApps.map((a) => {
                          const isSelected = activeCompApp?.id === a.id;
                          const st = appPublishStatus(a, ws.publishedApps);
                          return (
                              <Button
                                key={a.id}
                                variant="outline"
                                size="fit"
                                aria-pressed={isSelected}
                                className={cn(
                                  "w-full flex-col items-start gap-1 rounded-lg px-3.5 py-2.5 text-left",
                                  isSelected
                                    ? "border-teal-600/70 bg-teal-600/8 dark:border-teal-400/70 dark:bg-teal-400/10"
                                    : "bg-background hover:border-teal-600/40 dark:hover:border-teal-400/40",
                                )}
                                onClick={() => {
                                  setCompAppId(a.id);
                                  setCompMode(a.kind === "table" ? "table" : "chart");
                                }}
                              >
                                <div className="flex w-full items-center justify-between gap-2">
                                  <span className="truncate text-[13px] font-semibold">
                                    {a.name}
                                  </span>
                                  <span className="shrink-0 text-[11.5px] font-normal text-muted-foreground">
                                    {STATUS_META[st].label}
                                  </span>
                                </div>
                                <div className="flex w-full items-center gap-1.5 font-mono text-[11.5px] font-normal text-muted-foreground">
                                  <span className="truncate">
                                    {toolMap.get(a.toolId)?.name ?? a.toolId}
                                  </span>
                                  <span>· v{a.revision}</span>
                                </div>
                              </Button>
                            );
                          })}
                        <Button
                          variant="outline"
                          size="fit"
                          aria-pressed={!activeCompApp}
                          className={cn(
                            "w-full flex-col items-start gap-1 rounded-lg border-dashed px-3.5 py-2.5 text-left",
                            !activeCompApp &&
                              "border-teal-600/70 bg-teal-600/8 dark:border-teal-400/70 dark:bg-teal-400/10",
                          )}
                          onClick={() => setCompAppId("__sample__")}
                        >
                          <span className="text-[13px] font-medium">查看抽象样式示意</span>
                          <span className="text-[11.5px] font-normal text-muted-foreground">
                            不依赖业务数据预览组件默认形态
                          </span>
                        </Button>
                      </div>
                    </div>
                  </div>
                </section>
              </div>
            </TabsContent>
          </Tabs>

          {/* Preview Drawer (Sheet) */}
          <Sheet
            open={Boolean(previewApp)}
            onOpenChange={(open) => {
              if (!open) setPreviewAppId(null);
            }}
          >
            <SheetContent className="w-full sm:max-w-[680px] p-0 gap-0 flex flex-col">
              {previewApp && (
                <>
                  <SheetHeader className="border-b px-5 py-4 pr-12">
                    <div className="flex flex-wrap items-center gap-2">
                      <SheetTitle className="text-[16px] font-semibold">
                        {previewApp.name}
                      </SheetTitle>
                      <Badge variant="secondary" className="gap-1 text-[11px]">
                        <span
                          className="size-1.5 rounded-full"
                          style={{ backgroundColor: KIND_COLOR[previewApp.kind] }}
                        />
                        {types[previewApp.kind]}
                      </Badge>
                      {renderStatusBadge(previewApp)}
                      <span className="font-mono text-xs text-muted-foreground tabular-nums">
                        v{previewApp.revision}
                      </span>
                    </div>
                    <SheetDescription className="font-mono text-xs">
                      {previewTool?.name ?? previewApp.toolId}
                      {previewLinks.length > 0
                        ? ` · 已关联 ${previewLinks.map((e) => e.slug).join("、")}`
                        : " · 未绑定端点"}
                    </SheetDescription>
                  </SheetHeader>

                  <div className="flex-1 space-y-4 overflow-y-auto p-4 sm:p-5">
                    {/* Simulated chat embed preview */}
                    <div className="space-y-2.5">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
                        <span>对话内嵌预览</span>
                        <div className="flex items-center gap-2">
                          {previewApp.kind !== "table" && (
                            <Tabs
                              value={drawerTab}
                              onValueChange={(v) => {
                                setDrawerTab(v as "chart" | "table");
                                setDrawerTablePage(1);
                              }}
                            >
                              <TabsList className="h-7">
                                <TabsTrigger value="chart" className="text-xs">
                                  图表
                                </TabsTrigger>
                                <TabsTrigger value="table" className="text-xs">
                                  数据
                                </TabsTrigger>
                              </TabsList>
                            </Tabs>
                          )}
                          <Button
                            variant="outline"
                            size="xs"
                            disabled={drawerBusy}
                            onClick={() => void runDrawerQuery(previewApp, drawerParams, true)}
                          >
                            <RefreshCw className={cn(drawerBusy && "animate-spin")} />
                            {drawerBusy ? "查询中…" : "刷新"}
                          </Button>
                        </div>
                      </div>

                      <div className="overflow-hidden rounded-lg border bg-card">
                        <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/20 px-3.5 py-2">
                          <span className="text-[13px] font-semibold">
                            {previewApp.name}
                          </span>
                          <span className="text-xs text-muted-foreground tabular-nums">
                            {drawerRows
                              ? `${drawerRows.length} 行${drawerTruncated ? " · 已截断" : ""}`
                              : "未运行"}
                          </span>
                        </div>
                        <div className="p-3.5">
                          {drawerBusy ? (
                            <div className="flex h-[220px] items-center justify-center text-xs text-muted-foreground">
                              正在调用工具查询实时数据…
                            </div>
                          ) : drawerError ? (
                            <div className="rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-xs text-destructive">
                              {drawerError}
                            </div>
                          ) : drawerRows && drawerRows.length > 0 ? (
                            <>
                              <Plot
                                c={previewApp}
                                rows={drawerSliceRows}
                                raw={drawerTab === "table"}
                              />
                              {drawerTab === "table" &&
                                drawerRows.length > PREVIEW_TABLE_PAGE_SIZE && (
                                  <div className="mt-2.5 flex items-center justify-between border-t pt-2.5 text-xs text-muted-foreground tabular-nums">
                                    <span>
                                      第 {drawerSafeTablePage} / {drawerTotalTablePages} 页 · 共{" "}
                                      {drawerRows.length} 条
                                    </span>
                                    <div className="flex items-center gap-1">
                                      <Button
                                        variant="outline"
                                        size="xs"
                                        disabled={drawerSafeTablePage <= 1}
                                        onClick={() =>
                                          setDrawerTablePage((p) => Math.max(1, p - 1))
                                        }
                                      >
                                        上一页
                                      </Button>
                                      <Button
                                        variant="outline"
                                        size="xs"
                                        disabled={
                                          drawerSafeTablePage >= drawerTotalTablePages
                                        }
                                        onClick={() =>
                                          setDrawerTablePage((p) =>
                                            Math.min(drawerTotalTablePages, p + 1),
                                          )
                                        }
                                      >
                                        下一页
                                      </Button>
                                    </div>
                                  </div>
                                )}
                            </>
                          ) : drawerRows ? (
                            <div className="flex h-[160px] items-center justify-center text-xs text-muted-foreground">
                              查询成功，但当前筛选条件下返回 0 行
                            </div>
                          ) : (
                            <div className="flex flex-col items-center justify-center gap-2 py-6">
                              <Thumb
                                kind={previewApp.kind}
                                className="h-[110px]! w-full! max-w-[220px]"
                              />
                              <span className="text-xs text-muted-foreground">
                                请填写下方必填参数后点击「运行真实数据」
                              </span>
                            </div>
                          )}
                        </div>
                      </div>
                    </div>

                    {/* Tool params input */}
                    {previewTool && previewTool.params.length > 0 && (
                      <div className={box}>
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-semibold">查询参数 · JSON</span>
                          <span className="text-[11.5px] text-muted-foreground">
                            {previewTool.params
                              .map((p) => p.name + (p.required ? " *" : ""))
                              .join("、")}
                          </span>
                        </div>
                        <Textarea
                          className="min-h-16 font-mono text-xs"
                          value={drawerParams}
                          onChange={(e) => setDrawerParams(e.target.value)}
                        />
                        <Button
                          size="xs"
                          variant="outline"
                          disabled={drawerBusy}
                          onClick={() =>
                            void runDrawerQuery(previewApp, drawerParams, true)
                          }
                        >
                          <Play />
                          运行真实数据
                        </Button>
                      </div>
                    )}

                    {/* Resource description (matches backend chartDescription) */}
                    <div className="space-y-1.5 border-t pt-3.5 text-xs">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-semibold">资源描述</span>
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => {
                            const text = formatChartDescription(previewApp);
                            void navigator.clipboard
                              .writeText(text)
                              .then(() => toast.success("已复制资源描述"))
                              .catch(() => toast.error("复制失败"));
                          }}
                        >
                          <Copy />
                          复制
                        </Button>
                      </div>
                      <p className="leading-relaxed text-muted-foreground">
                        {formatChartDescription(previewApp)}
                      </p>
                    </div>

                    {/* Field mapping table */}
                    <div className="overflow-hidden rounded-lg border bg-card">
                      <div className="flex items-center justify-between border-b bg-muted/30 px-3.5 py-2 text-xs">
                        <span className="font-semibold">字段映射</span>
                        <span className="text-muted-foreground tabular-nums">
                          {Object.keys(previewApp.fieldLabels ?? {}).length} 条
                        </span>
                      </div>
                      <Table className="text-xs">
                        <TableHeader>
                          <TableRow>
                            <TableHead>角色</TableHead>
                            <TableHead>原字段名</TableHead>
                            <TableHead>中文显示名</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {mappedCols(previewApp).map((col) => (
                            <TableRow key={`${col.role}-${col.key}`}>
                              <TableCell>
                                <Badge variant="secondary" className="text-[11px] font-normal">
                                  {col.role}
                                </Badge>
                              </TableCell>
                              <TableCell className="font-mono">{col.key}</TableCell>
                              <TableCell className="font-medium">{col.label}</TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>

                    {/* Paging summary */}
                    {previewApp.kind === "table" && (
                      <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-xs">
                        <span className="font-semibold">表格分页</span>
                        <span className="text-muted-foreground font-mono">
                          {chartPagingSummary(previewApp)}
                        </span>
                      </div>
                    )}
                  </div>

                  <SheetFooter className="flex-row flex-wrap items-center justify-between gap-2 border-t px-4 py-3 sm:px-5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => {
                          setPreviewAppId(null);
                          dispatch({
                            type: "SET_PAGE",
                            page: "endpoints",
                            focus: `apps:${previewApp.id}`,
                          });
                        }}
                      >
                        端点管理
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => openEditor(previewApp, true)}
                      >
                        <Copy />
                        复制
                      </Button>
                      {previewLinks.length === 0 && (
                        <Button
                          variant="destructive"
                          size="sm"
                          onClick={() => void removeApp(previewApp)}
                        >
                          <Trash2 />
                          删除
                        </Button>
                      )}
                    </div>
                    <Button size="sm" onClick={() => openEditor(previewApp)}>
                      编辑配置
                    </Button>
                  </SheetFooter>
                </>
              )}
            </SheetContent>
          </Sheet>
        </>
      ) : (
        <>
          <div className="flex items-center flex-wrap gap-2">
            <Button
              variant="outline"
              size="icon"
              disabled={busy}
              aria-label="返回应用列表"
              onClick={back}
            >
              <ArrowLeft />
            </Button>
            <h2 className="text-base font-semibold mr-auto">
              {c?.id ? "编辑" : "创建"} MCP App
            </h2>
            {c && (
              <>
                <Button
                  variant="outline"
                  disabled={!!errorText}
                  onClick={() => {
                    expand(false);
                    preview(true);
                  }}
                >
                  <MessagesSquare />
                  对话预览
                </Button>
                <Button
                  disabled={busy || !!errorText || !!pagingError || !c.name.trim()}
                  onClick={async () => {
                    loading(true);
                    try {
                      await api.saveChart(ws.id, c);
                      await refreshWorkspace(ws.id);
                      toast.success(
                        "已保存应用，请在端点与发布中选择应用并发布",
                      );
                      back();
                    } catch (e) {
                      toast.error(String(e));
                    } finally {
                      loading(false);
                    }
                  }}
                >
                  <Save />
                  保存草稿
                </Button>
              </>
            )}
          </div>
          {!c ? (
            <div className={box + " max-w-xl"}>
              <Label className="grid gap-2">
                关联工具
                <Select value={tid} disabled={busy} onValueChange={choose}>
                  <SelectTrigger className="w-full" aria-label="关联工具">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {tools.map((t) => (
                      <SelectItem key={t.id} value={t.id}>
                        {t.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Label>
              {controls}
              {rows.length > 0 && (
                <>
                  <Button variant="outline" onClick={() => pick(true)}>
                    选择图表类型
                  </Button>
                  <Plot c={{} as Chart} rows={rows} raw />
                </>
              )}
            </div>
          ) : (
            <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_300px] items-start">
              <div className="space-y-3 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono mr-auto">
                    {tool?.name} · {rows.length} 行
                  </span>
                  <Tabs
                    value={raw ? "data" : "chart"}
                    onValueChange={(v) => show(v === "data")}
                  >
                    <TabsList>
                      <TabsTrigger value="chart">
                        <ChartColumn />
                        图表
                      </TabsTrigger>
                      <TabsTrigger value="data">
                        <Table2 />
                        数据
                      </TabsTrigger>
                    </TabsList>
                  </Tabs>
                </div>
                {rows.length ? (
                  plot
                ) : (
                  <div className={box}>运行工具以获取最新字段和预览数据</div>
                )}
                <div className={box}>
                  <b>工具返回字段</b>
                  <div className="flex flex-wrap gap-2">
                    {keys.map((k) => (
                      <span
                        key={k}
                        className="bg-muted rounded px-2 py-1 font-mono text-xs break-all"
                      >
                        {k} · {numbers.includes(k) ? "数值" : "维度"}
                      </span>
                    ))}
                  </div>
                  {controls}
                </div>
              </div>
              <div className={box}>
                <Label className="grid gap-1">
                  应用名称
                  <Input
                    value={c.name}
                    maxLength={64}
                    onChange={(e) => patch({ name: e.target.value })}
                  />
                </Label>
                <div className="flex justify-between items-center">
                  <b>{types[c.kind]}</b>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!rows.length}
                    onClick={() => pick(true)}
                  >
                    切换图表
                  </Button>
                </div>
                <div className="flex gap-1 border-t pt-3">
                  <Tabs
                    value={style ? "style" : "fields"}
                    onValueChange={(v) => format(v === "style")}
                  >
                    <TabsList>
                      <TabsTrigger value="fields">字段映射</TabsTrigger>
                      <TabsTrigger value="style">样式</TabsTrigger>
                    </TabsList>
                  </Tabs>
                </div>
                {style ? (
                  <>
                    {c.kind === "table" ? (
                      <div className="space-y-3">
                        <div className={muted}>表格按字段顺序展示原始值。</div>
                        <div className="space-y-3 rounded-lg border bg-muted/20 p-3">
                          <div className="flex items-center justify-between gap-2">
                            <Label className="text-xs font-medium text-foreground">
                              开启游标分页
                            </Label>
                            <Switch
                              checked={Boolean(c.paging?.enabled)}
                              onCheckedChange={(enabled) =>
                                patch({
                                  paging: enabled
                                    ? {
                                        enabled: true,
                                        cursorField: c.paging?.cursorField ?? "",
                                      }
                                    : {
                                        enabled: false,
                                        cursorField: c.paging?.cursorField ?? "",
                                      },
                                })
                              }
                            />
                          </div>
                          {!c.paging?.enabled ? (
                            <p className={muted}>
                              关闭时仅使用前端本地分页（10 / 20 / 50 条/页）。
                            </p>
                          ) : (
                            <div className="space-y-2">
                              <div className="space-y-1.5">
                                <Label className="text-xs font-medium text-foreground">
                                  主键 / 游标列
                                </Label>
                                <FieldSelect
                                  label="选择主键或唯一列"
                                  value={c.paging.cursorField ?? ""}
                                  options={cursorFieldOptions}
                                  change={(cursorField) =>
                                    patch({
                                      paging: { enabled: true, cursorField },
                                    })
                                  }
                                />
                              </div>
                              <p className={muted}>
                                约定工具入参名为 <code className="font-mono">cursor</code>，每页条数沿用原查询的 <code className="font-mono">limit</code> 参数。
                              </p>
                              {!hasCursorParam && (
                                <div className="space-y-1.5 rounded-md border border-amber-500/30 bg-amber-500/8 p-2 text-xs text-amber-700 dark:text-amber-300">
                                  <p>
                                    当前工具尚未声明 <code className="font-mono">cursor</code> 入参，请在「工具开发」添加可选参数后，在 SQL 中补齐：
                                  </p>
                                  <div className="flex items-center gap-1.5">
                                    <code className="min-w-0 flex-1 truncate rounded bg-background/80 px-1.5 py-1 font-mono text-[11px] text-foreground">
                                      {`{{if .cursor}} AND ${c.paging.cursorField || "id"} < :cursor {{end}}`}
                                    </code>
                                    <Button
                                      size="xs"
                                      variant="outline"
                                      className="shrink-0 bg-background"
                                      onClick={() => {
                                        const snippet = `{{if .cursor}} AND ${c.paging?.cursorField || "id"} < :cursor {{end}}`;
                                        void navigator.clipboard
                                          .writeText(snippet)
                                          .then(() => toast.success("已复制游标 SQL 片段"))
                                          .catch(() => toast.error("复制失败，请手动复制"));
                                      }}
                                    >
                                      <Copy />
                                      复制
                                    </Button>
                                  </div>
                                </div>
                              )}
                            </div>
                          )}
                        </div>
                      </div>
                    ) : (
                      <>
                        <Label className="grid gap-1">
                          单位
                          <Input
                            value={c.unit}
                            maxLength={16}
                            onChange={(e) => patch({ unit: e.target.value })}
                          />
                        </Label>
                        {(c.kind === "line" || c.kind === "area" || c.kind === "combo") && (
                          <Label className="flex gap-2">
                            <Switch
                              checked={c.smooth}
                              onCheckedChange={(v) => patch({ smooth: v })}
                            />
                            平滑曲线
                          </Label>
                        )}
                        {!noX(c.kind) && (
                          <Label className="flex gap-2">
                            <Switch
                              checked={c.labels}
                              onCheckedChange={(v) => patch({ labels: v })}
                            />
                            显示数值标签
                          </Label>
                        )}
                      </>
                    )}
                  </>
                ) : (
                  <>
                    {!noX(c.kind) && (
                      <div className="space-y-1.5">
                        <Label className="text-xs font-medium text-foreground">
                          {c.kind === "table"
                            ? "首列"
                            : c.kind === "row"
                              ? "Y 轴 · 分类"
                              : c.kind === "scatter"
                                ? "X 轴 · 数值"
                                : ["line", "area", "bar", "stack", "combo"].includes(c.kind)
                                  ? "X 轴 · 维度"
                                  : "分类字段"}
                        </Label>
                        <FieldSelect
                          label="选择维度"
                          value={c.x}
                          options={Array.from(
                            new Set([c.x, ...(c.kind === "scatter" ? numbers : keys)]),
                          )}
                          change={(x) =>
                            patch({ x, y: c.y.filter((y) => y !== x) })
                          }
                        />
                      </div>
                    )}
                    <div className="space-y-1.5">
                      <Label className="text-xs font-medium text-foreground">
                        {c.kind === "table"
                          ? "其他列"
                          : noX(c.kind)
                            ? "指标 · 最后一行"
                            : c.kind === "row"
                              ? "X 轴 · 指标"
                              : c.kind === "combo"
                                ? "指标（最后一项显示为折线右轴）"
                                : single(c.kind)
                                  ? "数值字段"
                                  : "Y 轴 · 指标"}
                      </Label>
                      <div className="space-y-1.5">
                        {c.y.map((y, i) => (
                          <div key={i} className="flex gap-1 items-center">
                            <FieldSelect
                              label={"字段 " + (i + 1)}
                              value={y}
                              options={[y, ...remaining]}
                              change={(field) =>
                                patch({
                                  y: c.y.map((v, j) => (j === i ? field : v)),
                                })
                              }
                            />
                            {(c.y.length > 1 || c.kind === "table") && (
                              <Button
                                variant="ghost"
                                size="icon"
                                aria-label="移除字段"
                                onClick={() =>
                                  patch({ y: c.y.filter((k) => k !== y) })
                                }
                              >
                                <Trash2 />
                              </Button>
                            )}
                          </div>
                        ))}
                        {remaining.length > 0 &&
                          (!single(c.kind) || !c.y.length) && (
                            <FieldSelect
                              label="＋ 添加字段"
                              value=""
                              options={remaining}
                              change={(field) => patch({ y: [...c.y, field] })}
                            />
                          )}
                      </div>
                    </div>
                    <p className={muted}>
                      按 SQL 返回顺序展示，不进行二次聚合。
                    </p>
                    {errorText && (
                      <div className="text-destructive text-xs">
                        {errorText}
                      </div>
                    )}
                  </>
                )}
                <div className="space-y-1 border-t pt-3 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium text-foreground">
                      资源描述（自动生成）
                    </span>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label="复制资源描述"
                      onClick={() => {
                        const text = formatChartDescription(c);
                        void navigator.clipboard
                          .writeText(text)
                          .then(() => toast.success("已复制资源描述"))
                          .catch(() => toast.error("复制失败"));
                      }}
                    >
                      <Copy />
                    </Button>
                  </div>
                  <p className="leading-relaxed text-muted-foreground">
                    {formatChartDescription(c)}
                  </p>
                </div>
              </div>
            </div>
          )}
        </>
      )}
      {gallery && tool && (
        <Gallery
          rows={rows}
          name={tool.name}
          current={c?.kind}
          close={() => pick(false)}
          choose={(kind) => {
            set({
              ...(c || {
                id: "",
                toolId: tid,
                name: tool.name + " · 图表",
                revision: 0,
                smooth: true,
                unit: "",
                labels: false,
              }),
              ...mapping(kind, rows, c),
            });
            pick(false);
            show(false);
            format(false);
          }}
        />
      )}
      {chat && c && (
        <Dialog open onOpenChange={preview}>
          <DialogContent className="sm:max-w-xl max-h-[90vh] overflow-y-auto">
            <DialogHeader>
              <DialogTitle>对话预览</DialogTitle>
              <DialogDescription>
                模拟客户端 · 使用当前工具结果
              </DialogDescription>
            </DialogHeader>
            <div className="bg-muted rounded-xl px-4 py-2 ml-auto">
              查看 {c.name}
            </div>
            <span className={muted}>助手调用了 {tool?.name}</span>
            <div className={box}>
              <b>{c.name}</b>
              <Plot c={c} rows={rows} raw={detail} />
            </div>
            <Button variant="outline" onClick={() => expand(!detail)}>
              {detail ? "返回图表" : "查看原始数据"}
            </Button>
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}
