import { useEffect, useMemo, useRef, useState } from "react";
import {
  ChevronDown,
  History,
  KeyRound,
  Link2,
  Plus,
  Radio,
  Rocket,
  RotateCcw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import { askConfirm } from "@/components/confirm-dialog";
import { DbIcon } from "@/components/db-icon";
import {
  EndpointIdentityPanel,
  mappingSummary,
  tenantScope,
} from "@/components/endpoint-identity";
import { CopyButton, PageHeader, StatusDot } from "@/components/studio-bits";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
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
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PREBUILT_TOOL_OPTIONS } from "@/data/seed";
import { api } from "@/lib/api";
import { useStudio } from "@/lib/store";
import { cn } from "@/lib/utils";
import { msg } from "@/lib/i18n";
import type { EndpointDef } from "@/types/studio";

function pickEndpointForAppFocus(
  ws: { endpoints: EndpointDef[]; charts?: Array<{ id: string; toolId: string }> },
  appId: string,
): string {
  const eps = ws.endpoints;
  if (!eps.length) return "";
  const bound = eps.find((e) => e.appIds.includes(appId));
  if (bound) return bound.id;
  const chart = (ws.charts ?? []).find((c) => c.id === appId);
  if (chart) {
    const byTool = eps.find((e) => e.toolIds.includes(chart.toolId));
    if (byTool) return byTool.id;
  }
  return eps[0].id;
}

export function EndpointsPage() {
  const {
    state,
    workspace,
    dispatch,
    production,
    issuedToken,
    clearIssuedToken,
    refreshWorkspace,
  } = useStudio();
  const focusedAppId = state.focus?.startsWith("apps:")
    ? state.focus.slice("apps:".length).trim()
    : "";
  const isAppsFocus = state.focus === "apps" || Boolean(focusedAppId);
  const focusedApp = focusedAppId
    ? (workspace.charts ?? []).find((c) => c.id === focusedAppId)
    : undefined;
  const [activeId, setActiveId] = useState<string>(() =>
    focusedAppId
      ? pickEndpointForAppFocus(workspace, focusedAppId)
      : (workspace.endpoints[0]?.id ?? ""),
  );
  const appliedFocusRef = useRef<string>(
    focusedAppId && workspace.endpoints.length > 0 ? (state.focus ?? "") : "",
  );

  useEffect(() => {
    const rawFocus = state.focus ?? "";
    if (!rawFocus.startsWith("apps:")) {
      appliedFocusRef.current = rawFocus;
      return;
    }
    if (!workspace.endpoints.length) return;
    if (appliedFocusRef.current === rawFocus) return;
    appliedFocusRef.current = rawFocus;
    const appId = rawFocus.slice("apps:".length).trim();
    if (!appId) return;
    const targetId = pickEndpointForAppFocus(workspace, appId);
    if (targetId) setActiveId(targetId);
  }, [state.focus, workspace]);
  const [toolSearch, setToolSearch] = useState("");
  const [toolFilter, setToolFilter] = useState<"all" | "selected">("all");
  const [connSearch, setConnSearch] = useState("");
  const [selectedConnId, setSelectedConnId] = useState("");
  const [releaseNote, setReleaseNote] = useState(() =>
    msg(production ? "同步最新草稿工具" : "同步最新草稿工具、预置工具包与 MCP App 资源"),
  );
  const [publishOpen, setPublishOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [tokenLabel, setTokenLabel] = useState("default-client");
  const [createOpen, setCreateOpen] = useState(false);
  const [newSlug, setNewSlug] = useState("");
  const [newName, setNewName] = useState("");
  const [newDesc, setNewDesc] = useState("");
  const [publishing, setPublishing] = useState(false);
  const [metaName, setMetaName] = useState("");
  const [metaDesc, setMetaDesc] = useState("");
  const [metaSaving, setMetaSaving] = useState(false);
  const [metaOpen, setMetaOpen] = useState(false);
  const [bindAppOpen, setBindAppOpen] = useState(false);
  const [bindToolId, setBindToolId] = useState("");
  const [bindChartId, setBindChartId] = useState("");
  const [bindSaving, setBindSaving] = useState(false);

  const ep =
    workspace.endpoints.find((e) => e.id === activeId) ??
    workspace.endpoints[0] ??
    null;

  useEffect(() => {
    setMetaName(ep?.name ?? "");
    setMetaDesc(ep?.description ?? "");
    setMetaOpen(false);
  }, [ep?.id, ep?.name, ep?.description]);

  const draftOrModCount = workspace.tools.filter(
    (t) =>
      t.status !== "published" &&
      workspace.endpoints.some((e) => e.toolIds.includes(t.id)),
  ).length;

  const connectionGroups = useMemo(() => {
    return workspace.connections
      .filter(
        (conn) => conn.role === "destination" || conn.allowDirectQuery === true,
      )
      .map((conn) => ({
        conn,
        customTools: workspace.tools.filter((t) => t.connectionId === conn.id),
        prebuilt: PREBUILT_TOOL_OPTIONS.filter(pt => pt.sourceKind === conn.kind &&
          (!production || (conn.purpose === "direct" && ["mysql","postgres"].includes(conn.kind)))),
      }))
      .filter((g) => g.customTools.length + g.prebuilt.length > 0);
  }, [production, workspace.connections, workspace.tools]);

  const selectedInGroup = (g: (typeof connectionGroups)[number]) =>
    ep
      ? g.customTools.filter((t) => ep.toolIds.includes(t.id)).length +
        g.prebuilt.filter((pt) =>
          ep.prebuiltToolKeys.includes(`${g.conn.id}::${pt.key}`),
        ).length
      : 0;

  const visibleGroups = useMemo(() => {
    const q = connSearch.trim().toLowerCase();
    return connectionGroups.filter((g) => {
      if (toolFilter === "selected" && selectedInGroup(g) === 0) return false;
      if (!q) return true;
      return `${g.conn.name} ${g.conn.kind} ${g.conn.endpointLabel} ${g.conn.database ?? ""}`
        .toLowerCase()
        .includes(q);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connectionGroups, connSearch, toolFilter, ep]);

  const effectiveConnId = useMemo(() => {
    if (visibleGroups.some((g) => g.conn.id === selectedConnId)) {
      return selectedConnId;
    }
    if (toolFilter === "selected") {
      return visibleGroups[0]?.conn.id ?? "";
    }
    const withSelected = visibleGroups.find((g) => selectedInGroup(g) > 0);
    return withSelected?.conn.id ?? visibleGroups[0]?.conn.id ?? "";
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visibleGroups, selectedConnId, toolFilter, ep]);

  const activeGroup =
    connectionGroups.find((g) => g.conn.id === effectiveConnId) ?? null;
  const activeConn = activeGroup?.conn;
  const toolKeyword = toolSearch.trim().toLowerCase();

  const activeCustomTools = useMemo(() => {
    if (!activeGroup || !ep) return [];
    return activeGroup.customTools.filter((t) => {
      if (toolFilter === "selected" && !ep.toolIds.includes(t.id)) return false;
      if (!toolKeyword) return true;
      return `${t.name} ${t.description} ${t.sourceMode}`
        .toLowerCase()
        .includes(toolKeyword);
    });
  }, [activeGroup, toolKeyword, toolFilter, ep]);

  const activePrebuilt = useMemo(() => {
    if (!activeGroup || !ep) return [];
    return activeGroup.prebuilt.filter((pt) => {
      const scopedKey = `${activeGroup.conn.id}::${pt.key}`;
      if (toolFilter === "selected" && !ep.prebuiltToolKeys.includes(scopedKey))
        return false;
      if (!toolKeyword) return true;
      return `${pt.name} ${pt.description} ${pt.sourceKind}`
        .toLowerCase()
        .includes(toolKeyword);
    });
  }, [activeGroup, toolKeyword, toolFilter, ep]);

  const activePrebuiltDb =
    activeConn?.role === "destination"
      ? activeConn.schema || "main"
      : activeConn?.database || "";

  const handleCreateEndpoint = () => {
    const slug = newSlug.trim().toLowerCase();
    if (!/^[a-z0-9][a-z0-9-_]{0,62}$/.test(slug)) {
      toast.error("标识仅支持小写字母、数字、下划线和短横线");
      return;
    }
    if (workspace.endpoints.some((e) => e.slug === slug)) {
      toast.error(`端点标识「${slug}」已存在`);
      return;
    }
    const created: EndpointDef = {
      id: `ep-${Date.now()}`,
      slug,
      name: newName.trim() || slug,
      description: newDesc.trim() || "按工具组白名单暴露给 Agent 的 MCP 端点",
      authMode: "token",
      toolIds: [],
      prebuiltToolKeys: [],
      appIds: [],
      tokens: [],
      callsToday: 0,
      avgLatencyMs: 0,
      publishedVersion: "未发布",
    };
    if (production) {
      void (async () => {
        try {
          const saved = await api.createEndpoint(workspace.id, {
            slug,
            name: created.name,
            description: created.description,
            authMode: "token",
            toolIds: [],
          });
          await refreshWorkspace(workspace.id);
          setActiveId(String(saved.id || ""));
          setNewSlug("");
          setNewName("");
          setNewDesc("");
          setCreateOpen(false);
          toast.success(`已新建端点「${saved.name || created.name}」`);
        } catch (e) {
          toast.error(e instanceof Error ? e.message : String(e));
        }
      })();
      return;
    }
    dispatch({ type: "UPSERT_ENDPOINT", endpoint: created });
    setActiveId(created.id);
    setNewSlug("");
    setNewName("");
    setNewDesc("");
    setCreateOpen(false);
    toast.success(`已新建端点「${created.name}」`);
  };

  const handleSaveMeta = async () => {
    if (!ep) return;
    const name = metaName.trim();
    if (!name) {
      toast.error("展示名称不能为空");
      return;
    }
    if (!production) {
      dispatch({
        type: "UPSERT_ENDPOINT",
        endpoint: { ...ep, name, description: metaDesc },
      });
      toast.success("已更新端点信息");
      return;
    }
    setMetaSaving(true);
    try {
      await api.updateEndpoint(workspace.id, ep.id, {
        name,
        description: metaDesc,
      });
      await refreshWorkspace(workspace.id);
      toast.success("已保存端点基本信息");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setMetaSaving(false);
    }
  };

  const handlePublish = async () => {
    if (publishing) return;
    const summary = releaseNote.trim() || "手动发布更新";
    setPublishing(true);
    try {
      dispatch({ type: "PUBLISH_RELEASE", summary });
      setPublishOpen(false);
      if (!production) toast.success("已发布本地模拟版本");
    } finally {
      window.setTimeout(() => setPublishing(false), 600);
    }
  };

  const origin =
    production && typeof window !== "undefined"
      ? window.location.origin
      : "http://studio.example.com:8080";
  const url = ep ? `${origin}/mcp/${workspace.slug}/${ep.slug}` : "";
  const totalToolCount = ep
    ? ep.toolIds.length + ep.prebuiltToolKeys.length
    : 0;
  const estTokens = totalToolCount * 145;
  const totalAuthTools = workspace.endpoints.reduce(
    (sum, item) => sum + item.toolIds.length + item.prebuiltToolKeys.length,
    0,
  );
  const protectedEndpoints = production
    ? workspace.endpoints.filter((e) => tenantScope(workspace, e).length > 0)
    : [];
  const canPublish =
    workspace.endpoints.length > 0 &&
    (draftOrModCount > 0 ||
      workspace.releases.length === 0 ||
      totalAuthTools > 0);
  const metaDirty =
    ep !== null && (metaName !== ep.name || metaDesc !== ep.description);
  const activeTokenCount = ep
    ? ep.tokens.filter((t) => !t.revoked).length
    : 0;
  const epIsDraft = !ep?.publishedVersion || ep.publishedVersion === "未发布";

  const bindableTools = useMemo(() => {
    if (!ep || !production) return [];
    const charts = workspace.charts ?? [];
    return ep.toolIds
      .map((id) => ({
        id,
        name: workspace.tools.find((t) => t.id === id)?.name ?? id,
        choices: charts.filter((c) => c.toolId === id),
      }))
      .filter((item) => item.choices.length > 0);
  }, [ep, production, workspace.charts, workspace.tools]);

  const boundAppRows = useMemo(() => {
    if (!ep || !production) return [];
    const charts = workspace.charts ?? [];
    return ep.appIds
      .map((appId) => {
        const chart = charts.find((c) => c.id === appId);
        if (!chart) return null;
        return {
          appId,
          appName: chart.name,
          toolId: chart.toolId,
          toolName: workspace.tools.find((t) => t.id === chart.toolId)?.name ?? chart.toolId,
        };
      })
      .filter((row): row is NonNullable<typeof row> => row !== null);
  }, [ep, production, workspace.charts, workspace.tools]);

  const openBindDialog = () => {
    if (
      focusedAppId &&
      ep &&
      !ep.appIds.includes(focusedAppId) &&
      focusedApp &&
      ep.toolIds.includes(focusedApp.toolId)
    ) {
      const targetTool = bindableTools.find((t) => t.id === focusedApp.toolId);
      if (targetTool && targetTool.choices.some((c) => c.id === focusedAppId)) {
        setBindToolId(targetTool.id);
        setBindChartId(focusedAppId);
        setBindAppOpen(true);
        return;
      }
    }
    const firstTool = bindableTools[0];
    if (firstTool) {
      setBindToolId(firstTool.id);
      const current = firstTool.choices.find((c) => ep?.appIds.includes(c.id));
      setBindChartId(current?.id ?? firstTool.choices[0]?.id ?? "");
    } else {
      setBindToolId("");
      setBindChartId("");
    }
    setBindAppOpen(true);
  };

  const handleBindApp = async () => {
    if (!ep || !bindToolId || !bindChartId || bindSaving) return;
    const choices = (workspace.charts ?? []).filter((c) => c.toolId === bindToolId);
    const others = ep.appIds.filter((a) => !choices.some((c) => c.id === a));
    setBindSaving(true);
    try {
      await api.updateEndpoint(workspace.id, ep.id, {
        appIds: [...others, bindChartId],
      });
      await refreshWorkspace(workspace.id);
      toast.success("已更新应用绑定，发布后生效");
      setBindAppOpen(false);
    } catch (err) {
      toast.error(String(err));
    } finally {
      setBindSaving(false);
    }
  };

  const handleUnbindApp = async (appId: string) => {
    if (!ep) return;
    try {
      await api.updateEndpoint(workspace.id, ep.id, {
        appIds: ep.appIds.filter((a) => a !== appId),
      });
      await refreshWorkspace(workspace.id);
      toast.success("已解绑应用，发布后生效");
    } catch (err) {
      toast.error(String(err));
    }
  };

  return (
    <>
      <PageHeader
        title="MCP 端点"
        description="工具授权、接入凭据与快照发布"
        actions={
          workspace.endpoints.length > 0 ? (
            <>
              <Button
                variant="outline"
                size="sm"
                onClick={() => setHistoryOpen(true)}
              >
                <History className="h-3.5 w-3.5" />
                历史版本
                <Badge
                  variant="secondary"
                  className="ml-0.5 h-4.5 px-1.5 text-[11px] tabular-nums"
                >
                  {workspace.releases.length}
                </Badge>
              </Button>
              <Button
                size="sm"
                disabled={!canPublish}
                onClick={() => setPublishOpen(true)}
              >
                <Rocket className="h-3.5 w-3.5" />
                发布新版本
                {draftOrModCount > 0 && (
                  <Badge
                    variant="secondary"
                    className="ml-0.5 h-4.5 bg-background/25 px-1.5 text-[11px] text-primary-foreground tabular-nums"
                  >
                    {draftOrModCount}
                  </Badge>
                )}
              </Button>
            </>
          ) : null
        }
      />

      {state.focus && workspace.tools.some((t) => t.id === state.focus) && (
        <div className="mb-4 flex flex-wrap items-center gap-2 rounded-lg border bg-muted/25 px-3.5 py-2 text-[12px]">
          <span className="font-medium">
            快速授权：{workspace.tools.find((t) => t.id === state.focus)?.name}
          </span>
          {workspace.endpoints.map((item) => {
            const added = item.toolIds.includes(state.focus!);
            return (
              <Button
                key={item.id}
                size="xs"
                variant="outline"
                disabled={added}
                onClick={() => {
                  dispatch({
                    type: "TOGGLE_ENDPOINT_TOOL",
                    endpointId: item.id,
                    toolId: state.focus!,
                  });
                  setActiveId(item.id);
                }}
              >
                {added ? "已加入 " : "加入 "}
                {item.name}
              </Button>
            );
          })}
        </div>
      )}

      {workspace.endpoints.length === 0 ? (
        <div className="flex min-h-[260px] flex-col items-center justify-center rounded-xl border bg-card px-6 py-10 text-center">
          <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Radio className="h-5 w-5" />
          </div>
          <h2 className="text-[15px] font-semibold text-foreground">
            还没有 MCP 端点
          </h2>
          <p className="mt-1 max-w-md text-[13px] leading-[20px] text-muted-foreground">
            创建第一个端点分组后，可按数据源授权工具、签发访问凭据并发布不可变快照供
            MCP 客户端与 Agent 网关等调用方接入。
          </p>
          <div className="mt-4">
            <Button size="sm" onClick={() => setCreateOpen(true)}>
              <Plus />
              新建第一个端点
            </Button>
          </div>
        </div>
      ) : (
        <div className="grid min-h-[620px] min-w-0 gap-4 xl:grid-cols-[248px_minmax(0,1fr)]">
          {/* Left: Endpoint Group List */}
          <aside className="flex flex-col overflow-hidden rounded-xl border bg-card xl:self-start">
            <div className="flex items-center justify-between border-b px-3 py-2">
              <span className="text-[12.5px] font-semibold tabular-nums">
                端点 ({workspace.endpoints.length})
              </span>
              <Button
                variant="ghost"
                size="icon-xs"
                onClick={() => setCreateOpen(true)}
                title="新建端点"
                aria-label="新建端点"
              >
                <Plus className="h-3.5 w-3.5" />
              </Button>
            </div>
            <div className="grid max-h-64 grid-cols-1 content-start gap-0.5 overflow-y-auto p-1.5 sm:grid-cols-2 xl:max-h-none xl:grid-cols-1">
              {workspace.endpoints.map((item) => {
                const selected = ep?.id === item.id;
                const isDraft = !item.publishedVersion || item.publishedVersion === "未发布";
                return (
                  <Button
                    key={item.id}
                    variant="surface"
                    size="fit"
                    onClick={() => setActiveId(item.id)}
                    className={cn(
                      "h-auto w-full items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-left transition-colors",
                      selected
                        ? "border-teal-600/35 bg-teal-600/8 hover:bg-teal-600/10 dark:border-teal-400/40 dark:bg-teal-400/12 dark:hover:bg-teal-400/15"
                        : "border-transparent bg-transparent hover:bg-muted/60",
                    )}
                  >
                    <span className="flex min-w-0 flex-1 items-center gap-1.5">
                      <Radio
                        className={cn(
                          "h-3.5 w-3.5 shrink-0",
                          selected
                            ? "text-teal-600 dark:text-teal-400"
                            : "text-muted-foreground",
                        )}
                      />
                      <span className="min-w-0 flex-1 truncate text-[13px] font-medium tracking-[-0.01em] text-foreground">
                        {item.name}
                      </span>
                    </span>
                    <StatusDot
                      status={isDraft ? "draft" : "published"}
                      label={isDraft ? "草稿" : "已发布"}
                    />
                  </Button>
                );
              })}
            </div>
          </aside>

          {/* Right: Active Endpoint Full-Width Workspace */}
          {ep ? (
            <section className="flex min-w-0 flex-col overflow-hidden rounded-xl border bg-card">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-3">
                <div className="min-w-0 space-y-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="truncate text-[16px] font-semibold tracking-[-0.01em]">
                      {ep.name}
                    </h2>
                    {epIsDraft ? (
                      <Badge variant="outline" className="text-muted-foreground">
                        <StatusDot status="draft" label="草稿" />
                      </Badge>
                    ) : (
                      <Badge
                        variant="outline"
                        className="border-emerald-500/35 bg-emerald-500/8 font-mono text-[11.5px] tabular-nums"
                      >
                        <StatusDot status="published" label={`已发布 ${ep.publishedVersion}`} />
                      </Badge>
                    )}
                    {production && activeTokenCount === 0 && ep.authMode === "token" && (
                      <Badge
                        variant="outline"
                        className="border-amber-500/40 text-amber-700 dark:text-amber-300"
                      >
                        未签发凭据
                      </Badge>
                    )}
                  </div>
                  {ep.description && (
                    <p className="truncate text-[12px] text-muted-foreground">
                      {ep.description}
                    </p>
                  )}
                </div>
              </div>

              <Tabs
                key={ep.id}
                defaultValue={isAppsFocus ? "apps" : "tools"}
                className="flex min-w-0 flex-1 flex-col"
              >
                <div className="border-b px-3 sm:px-5">
                  <TabsList
                    variant="line"
                    className="min-h-10 max-w-full flex-wrap justify-start gap-x-3 gap-y-1 group-data-horizontal/tabs:h-auto sm:gap-5 sm:flex-nowrap sm:group-data-horizontal/tabs:h-10"
                  >
                    <TabsTrigger value="tools">
                      工具授权 ({totalToolCount})
                    </TabsTrigger>
                    <TabsTrigger value="access">接入与鉴权</TabsTrigger>
                    {production && (
                      <TabsTrigger value="apps">
                        MCP Apps ({ep.appIds.length})
                      </TabsTrigger>
                    )}
                  </TabsList>
                </div>

                {/* Tab 1: Tools Authorization (full-width 2-column picker) */}
                <TabsContent value="tools" className="space-y-4 p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center rounded-lg border bg-muted/25 p-0.5">
                      <Button
                        size="xs"
                        variant={toolFilter === "all" ? "secondary" : "ghost"}
                        onClick={() => setToolFilter("all")}
                      >
                        全部
                      </Button>
                      <Button
                        size="xs"
                        variant={
                          toolFilter === "selected" ? "secondary" : "ghost"
                        }
                        onClick={() => setToolFilter("selected")}
                      >
                        已授权 ({totalToolCount})
                      </Button>
                    </div>
                    <Badge
                      variant="outline"
                      className="font-normal tabular-nums"
                    >
                      ~{estTokens.toLocaleString()} tokens
                    </Badge>
                  </div>

                  <div className="grid min-h-[480px] gap-4 lg:grid-cols-[264px_minmax(0,1fr)]">
                    {/* Datasource List */}
                    <aside className="flex min-h-0 flex-col overflow-hidden rounded-lg border bg-muted/10">
                      <div className="relative border-b p-2.5">
                        <Search className="pointer-events-none absolute top-1/2 left-5 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
                        <Input
                          className="h-8 pl-8 text-[12px]"
                          placeholder="搜索数据源"
                          value={connSearch}
                          onChange={(e) => setConnSearch(e.target.value)}
                        />
                      </div>
                      <div className="max-h-60 flex-1 space-y-1 overflow-y-auto p-2 lg:max-h-[520px]">
                        {visibleGroups.map((g) => {
                          const active = g.conn.id === effectiveConnId;
                          const selectedCount = selectedInGroup(g);
                          const total =
                            g.customTools.length + g.prebuilt.length;
                          return (
                            <Button
                              key={g.conn.id}
                              variant="surface"
                              size="fit"
                              onClick={() => {
                                setSelectedConnId(g.conn.id);
                                setToolSearch("");
                              }}
                              className={cn(
                                "flex w-full items-center gap-2 rounded-lg border px-2.5 py-2 text-left transition-colors",
                                active
                                  ? "border-teal-600/35 bg-teal-600/8 hover:bg-teal-600/10 dark:border-teal-400/40 dark:bg-teal-400/12 dark:hover:bg-teal-400/15"
                                  : "border-transparent hover:bg-muted/50",
                              )}
                            >
                              <DbIcon kind={g.conn.kind} size="xs" />
                              <span className="min-w-0 flex-1">
                                <span className="block truncate text-[12.5px] font-medium text-foreground">
                                  {g.conn.name}
                                </span>
                                <span className="block truncate font-mono text-[11px] text-muted-foreground">
                                  {g.conn.database ||
                                    (g.conn.role === "destination"
                                      ? "平台存储"
                                      : "直连数据源")}
                                </span>
                              </span>
                              <Badge
                                variant={
                                  selectedCount > 0 ? "secondary" : "outline"
                                }
                                className="h-5 min-w-5 shrink-0 justify-center px-1.5 text-[11px] tabular-nums"
                              >
                                {selectedCount}/{total}
                              </Badge>
                            </Button>
                          );
                        })}
                        {!visibleGroups.length && (
                          <p className="px-2 py-8 text-center text-[12px] text-muted-foreground">
                            {toolFilter === "selected"
                              ? "当前还没有已授权工具"
                              : "未匹配的数据源"}
                          </p>
                        )}
                      </div>
                    </aside>

                    {/* Active Datasource Tools */}
                    <section className="min-w-0 space-y-4 rounded-lg border bg-background p-4">
                      {activeGroup ? (
                        <>
                          <div className="flex flex-wrap items-center justify-between gap-3 border-b pb-3">
                            <div className="flex min-w-0 items-center gap-2.5">
                              <DbIcon kind={activeGroup.conn.kind} size="sm" />
                              <div className="min-w-0">
                                <div className="truncate text-[13.5px] font-semibold">
                                  {activeGroup.conn.name}
                                </div>
                                <div className="truncate font-mono text-[11.5px] text-muted-foreground tabular-nums">
                                  {activeGroup.conn.endpointLabel}
                                  {activeGroup.conn.database
                                    ? ` · ${activeGroup.conn.database}`
                                    : ""}
                                </div>
                              </div>
                            </div>
                            <div className="relative w-full max-w-64">
                              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
                              <Input
                                className="h-8 pl-8 text-[12px]"
                                placeholder="搜索当前数据源的工具"
                                value={toolSearch}
                                onChange={(e) => setToolSearch(e.target.value)}
                              />
                            </div>
                          </div>

                          <div className="space-y-2">
                            <span className="block text-[12px] font-semibold tabular-nums">
                              自定义工具 ({activeCustomTools.length})
                            </span>
                            {activeCustomTools.length ? (
                              <div className="divide-y overflow-hidden rounded-lg border">
                                {activeCustomTools.map((t) => {
                                  const checked = ep.toolIds.includes(t.id);
                                  const db = activeGroup.conn.database;
                                  return (
                                    <label
                                      key={t.id}
                                      className="flex cursor-pointer flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 hover:bg-muted/20 sm:flex-nowrap sm:gap-4"
                                    >
                                      <span className="flex min-w-0 items-start gap-2.5">
                                        <Checkbox
                                          className="mt-0.5"
                                          checked={checked}
                                          onCheckedChange={() =>
                                            dispatch({
                                              type: "TOGGLE_ENDPOINT_TOOL",
                                              endpointId: ep.id,
                                              toolId: t.id,
                                            })
                                          }
                                        />
                                        <span className="min-w-0">
                                          <span className="block truncate font-mono text-[12.5px] font-medium">
                                            {t.name}
                                          </span>
                                          <span className="block truncate text-[12px] text-muted-foreground">
                                            {t.description}
                                          </span>
                                        </span>
                                      </span>
                                      <span className="flex shrink-0 items-center gap-1.5">
                                        {t.kind === "sql" &&
                                          activeGroup.conn.role ===
                                            "source" && (
                                            <Badge
                                              variant="outline"
                                              className="font-mono text-[11px] font-normal"
                                            >
                                              落库 {db || "未配置"}
                                            </Badge>
                                          )}
                                      </span>
                                    </label>
                                  );
                                })}
                              </div>
                            ) : (
                              <p className="rounded-lg border border-dashed py-5 text-center text-[12px] text-muted-foreground">
                                {toolFilter === "selected"
                                  ? "无已授权工具"
                                  : "暂无匹配工具"}
                              </p>
                            )}
                          </div>

                          {activeGroup.prebuilt.length > 0 && (
                            <div className="space-y-2 border-t pt-3">
                              <div className="flex flex-wrap items-center justify-between gap-2">
                                <span className="text-[12px] font-semibold tabular-nums">
                                  预置只读工具 ({activePrebuilt.length})
                                </span>
                                {activePrebuiltDb && (
                                  <span className="font-mono text-[11.5px] text-muted-foreground">
                                    {activePrebuiltDb}
                                  </span>
                                )}
                              </div>
                              {production && (
                                <p className="text-[12px] leading-5 text-muted-foreground">
                                  发布后生效 · 单次最多 500 行 ·{" "}
                                  {activeGroup.conn.tenantPolicy?.enabled
                                    ? "已启用 MySQL 租户规则过滤"
                                    : "未启用行级隔离，请使用受限只读账号"}
                                </p>
                              )}
                              {activePrebuilt.length ? (
                                <div className="divide-y overflow-hidden rounded-lg border">
                                  {activePrebuilt.map((pt) => {
                                    const scopedKey = `${activeGroup.conn.id}::${pt.key}`;
                                    const checked =
                                      ep.prebuiltToolKeys.includes(scopedKey);
                                    return (
                                      <label
                                        key={scopedKey}
                                        className="flex cursor-pointer items-center justify-between gap-3 px-3.5 py-2.5 hover:bg-muted/20"
                                      >
                                        <span className="flex min-w-0 items-start gap-2.5">
                                          <Checkbox
                                            className="mt-0.5"
                                            checked={checked}
                                            onCheckedChange={() =>
                                              dispatch({
                                                type: "TOGGLE_ENDPOINT_PREBUILT",
                                                endpointId: ep.id,
                                                key: scopedKey,
                                              })
                                            }
                                          />
                                          <span className="min-w-0">
                                            <span className="block truncate font-mono text-[12.5px] font-medium">
                                              {pt.name}
                                            </span>
                                            <span className="block truncate text-[12px] text-muted-foreground">
                                              {pt.description}
                                            </span>
                                          </span>
                                        </span>
                                      </label>
                                    );
                                  })}
                                </div>
                              ) : (
                                <p className="rounded-lg border border-dashed py-4 text-center text-[12px] text-muted-foreground">
                                  暂无匹配预置工具
                                </p>
                              )}
                            </div>
                          )}
                        </>
                      ) : (
                        <p className="py-16 text-center text-[12.5px] text-muted-foreground">
                          {toolFilter === "selected"
                            ? "当前端点尚未授权任何工具"
                            : "暂无可授权的数据源"}
                        </p>
                      )}
                    </section>
                  </div>
                </TabsContent>

                {/* Tab 2: Unified Access, Auth, Tokens, Tenant Secret & Metadata */}
                <TabsContent value="access" className="divide-y">
                  {/* 1. Endpoint URL + Auth mode */}
                  <section className="space-y-3 p-5">
                    <h3 className="flex items-center gap-1.5 text-[13.5px] font-semibold">
                      <Link2 className="h-4 w-4 text-muted-foreground" />
                      接入地址与鉴权
                    </h3>
                    <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_280px]">
                      <div className="space-y-1.5">
                        <Label className="text-[12px]">MCP 端点地址</Label>
                        <div className="flex flex-wrap items-center gap-2 sm:flex-nowrap">
                          <code className="min-w-0 flex-1 overflow-x-auto rounded-lg border bg-muted/30 px-3 py-1.5 font-mono text-[12.5px] whitespace-nowrap">
                            {url}
                          </code>
                          <CopyButton text={url} label="复制地址" size="sm" />
                        </div>
                      </div>
                      <div className="space-y-1.5">
                        <Label className="text-[12px]">访问鉴权方式</Label>
                        <Select
                          value={ep.authMode}
                          onValueChange={(v) => {
                            dispatch({
                              type: "SET_ENDPOINT_AUTH",
                              endpointId: ep.id,
                              authMode: v as "token" | "none",
                            });
                            if (!production)
                              toast.info(
                                `鉴权已切换为：${v === "token" ? "Bearer Token" : "公开访问（无鉴权）"}`,
                              );
                          }}
                        >
                          <SelectTrigger className="h-8 w-full text-[13px]">
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="token">
                              Bearer Token 鉴权（推荐）
                            </SelectItem>
                            <SelectItem value="none">
                              公开访问（无需凭据）
                            </SelectItem>
                          </SelectContent>
                        </Select>
                      </div>
                    </div>
                    {ep.authMode === "none" && (
                      <div className="flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] text-amber-800 dark:text-amber-300">
                        <ShieldAlert className="h-4 w-4 shrink-0" />
                        当前为无鉴权模式（none），请仅在受信任内网或 VPC 边界内使用。
                      </div>
                    )}
                  </section>

                  {/* 2. Bearer Tokens */}
                  <section className="space-y-3 p-5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="space-y-0.5">
                        <h3 className="flex items-center gap-1.5 text-[14px] font-semibold">
                          <KeyRound className="h-4 w-4 text-muted-foreground" />
                          访问凭据
                          <Badge variant="secondary" className="tabular-nums">
                            {activeTokenCount} 个有效
                          </Badge>
                        </h3>
                        <p className="text-[12px] text-muted-foreground">
                          请求头使用{" "}
                          <code className="font-mono text-foreground/80">
                            Authorization: Bearer &lt;Token&gt;
                          </code>
                          ，仅对该端点有效。
                        </p>
                      </div>
                      <div className="flex w-full items-center gap-2 sm:w-auto">
                        <Input
                          value={tokenLabel}
                          onChange={(e) => setTokenLabel(e.target.value)}
                          placeholder="凭据备注（如 mcp-client）"
                          aria-label="凭据备注"
                          className="h-8 min-w-0 flex-1 text-[12.5px] sm:w-48"
                        />
                        <Button
                          size="sm"
                          className="shrink-0"
                          onClick={() => {
                            dispatch({
                              type: "ISSUE_ENDPOINT_TOKEN",
                              endpointId: ep.id,
                              label: tokenLabel.trim() || "token",
                            });
                            if (!production)
                              toast.success(`已签发新 Token：${tokenLabel}`);
                          }}
                        >
                          <KeyRound className="h-3.5 w-3.5" />
                          签发 Token
                        </Button>
                      </div>
                    </div>

                    {issuedToken?.endpointId === ep.id && (
                      <div className="space-y-2 rounded-lg border border-teal-600/35 bg-teal-600/6 p-3 dark:border-teal-400/40 dark:bg-teal-400/10">
                        <div className="flex flex-wrap items-center justify-between gap-2 text-[12px] font-medium">
                          <span>
                            新签发凭据 · {issuedToken.label}（仅显示一次，请立即保存）
                          </span>
                          <div className="flex items-center gap-1.5">
                            <CopyButton
                              text={issuedToken.token}
                              label="复制 Token"
                              size="xs"
                            />
                            <Button
                              size="xs"
                              variant="ghost"
                              onClick={clearIssuedToken}
                            >
                              隐藏
                            </Button>
                          </div>
                        </div>
                        <code className="block break-all rounded border bg-background/80 px-2.5 py-2 font-mono text-[12px]">
                          {issuedToken.token}
                        </code>
                      </div>
                    )}

                    <div className="overflow-x-auto rounded-lg border">
                      <Table>
                        <TableHeader className="bg-muted/30">
                          <TableRow className="hover:bg-muted/30">
                            <TableHead>名称 / 前缀</TableHead>
                            <TableHead>最近使用</TableHead>
                            <TableHead>状态</TableHead>
                            <TableHead className="text-right">操作</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {ep.tokens.map((tk) => (
                            <TableRow key={tk.id}>
                              <TableCell>
                                <div
                                  className={cn(
                                    "font-medium",
                                    tk.revoked &&
                                      "line-through text-muted-foreground",
                                  )}
                                >
                                  {tk.label}
                                </div>
                                <div className="font-mono text-[11.5px] text-muted-foreground tabular-nums">
                                  {tk.prefix}
                                </div>
                              </TableCell>
                              <TableCell className="text-[12px] text-muted-foreground">
                                {tk.lastUsedAt}
                              </TableCell>
                              <TableCell>
                                <Badge
                                  variant={
                                    tk.revoked ? "destructive" : "secondary"
                                  }
                                >
                                  {tk.revoked ? "已吊销" : "有效"}
                                </Badge>
                              </TableCell>
                              <TableCell className="text-right">
                                {!tk.revoked && (
                                  <Button
                                    size="xs"
                                    variant="ghost"
                                    onClick={() => {
                                      dispatch({
                                        type: "REVOKE_ENDPOINT_TOKEN",
                                        endpointId: ep.id,
                                        tokenId: tk.id,
                                      });
                                      if (!production)
                                        toast.info(`已吊销凭据「${tk.label}」`);
                                    }}
                                  >
                                    吊销
                                  </Button>
                                )}
                              </TableCell>
                            </TableRow>
                          ))}
                          {!ep.tokens.length && (
                            <TableRow>
                              <TableCell
                                colSpan={4}
                                className="py-5 text-center text-[12px] text-muted-foreground"
                              >
                                尚未签发访问凭据
                              </TableCell>
                            </TableRow>
                          )}
                        </TableBody>
                      </Table>
                    </div>
                  </section>

                  {/* 3. Tenant Identity Mapping & Endpoint Signing Secret */}
                  {production && (
                    <div className="p-5">
                      <EndpointIdentityPanel
                        key={ep.id}
                        ep={ep}
                        workspace={workspace}
                        refresh={refreshWorkspace}
                      />
                    </div>
                  )}

                  {/* Non-production MCP Apps checklist */}
                  {!production && (
                    <section className="space-y-2 p-5">
                      <div className="flex items-center justify-between">
                        <Label className="text-[13px] font-semibold">
                          关联 MCP Apps ({ep.appIds.length})
                        </Label>
                        <span className="text-[12px] text-muted-foreground">
                          随此端点暴露的交互界面资源
                        </span>
                      </div>
                      <div className="divide-y rounded-lg border">
                        {workspace.apps.map((app) => (
                          <label
                            key={app.id}
                            className="flex cursor-pointer items-center justify-between gap-3 px-3 py-2.5 text-[12px] hover:bg-muted/30"
                          >
                            <span className="flex min-w-0 items-center gap-2.5">
                              <Checkbox
                                checked={ep.appIds.includes(app.id)}
                                onCheckedChange={() =>
                                  dispatch({
                                    type: "TOGGLE_ENDPOINT_APP",
                                    endpointId: ep.id,
                                    appId: app.id,
                                  })
                                }
                              />
                              <span className="truncate font-medium">
                                {app.name}
                              </span>
                            </span>
                            <span className="truncate font-mono text-[11.5px] text-muted-foreground">
                              {app.uri}
                            </span>
                          </label>
                        ))}
                        {!workspace.apps.length && (
                          <div className="px-3 py-4 text-center text-[12px] text-muted-foreground">
                            暂无 MCP App 资源
                          </div>
                        )}
                      </div>
                    </section>
                  )}

                  {/* 4. Basic Metadata + Danger Zone */}
                  <div className="p-5">
                    <Collapsible
                      open={metaOpen || metaDirty}
                      onOpenChange={setMetaOpen}
                      className="rounded-lg border"
                    >
                      <CollapsibleTrigger asChild>
                        <Button
                          type="button"
                          variant="ghost"
                          className="flex h-auto w-full items-center justify-between gap-3 rounded-lg p-3.5 text-left"
                        >
                          <div className="flex min-w-0 flex-wrap items-center gap-2">
                            <h3 className="text-[14px] font-semibold">基本信息与端点管理</h3>
                            <Badge variant="outline" className="font-mono text-[11px] font-normal">
                              {ep.slug}
                            </Badge>
                            {metaDirty && (
                              <Badge variant="secondary" className="text-[11px]">
                                有未保存修改
                              </Badge>
                            )}
                          </div>
                          <ChevronDown
                            className={cn(
                              "h-4 w-4 shrink-0 text-muted-foreground transition-transform",
                              (metaOpen || metaDirty) && "rotate-180",
                            )}
                          />
                        </Button>
                      </CollapsibleTrigger>
                      <CollapsibleContent className="space-y-4 border-t p-4">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <span className="text-[12px] text-muted-foreground">
                            修改展示名称、说明或删除此端点
                          </span>
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={!metaDirty || metaSaving}
                            onClick={handleSaveMeta}
                          >
                            {metaSaving ? "保存中…" : "保存修改"}
                          </Button>
                        </div>
                        <div className="grid gap-4 sm:grid-cols-2">
                          <div className="space-y-1.5">
                            <Label className="text-[12px]">端点标识（Slug）</Label>
                            <Input value={ep.slug} className="h-8 font-mono text-[12.5px]" disabled />
                          </div>
                          <div className="space-y-1.5">
                            <Label className="text-[12px]">展示名称</Label>
                            <Input
                              value={metaName}
                              className="h-8 text-[12.5px]"
                              onChange={(e) => setMetaName(e.target.value)}
                            />
                          </div>
                        </div>
                        <div className="space-y-1.5">
                          <Label className="text-[12px]">服务说明</Label>
                          <Input
                            value={metaDesc}
                            className="h-8 text-[12.5px]"
                            onChange={(e) => setMetaDesc(e.target.value)}
                          />
                        </div>
                        {workspace.endpoints.length > 1 && (
                          <div className="border-t pt-3">
                            <Button
                              variant="destructive"
                              size="sm"
                              onClick={async () => {
                                if (
                                  !(await askConfirm({
                                    title: "删除端点",
                                    description: `确认删除端点「${ep.name}」？`,
                                    confirmLabel: "删除",
                                    destructive: true,
                                  }))
                                )
                                  return;
                                dispatch({
                                  type: "DELETE_ENDPOINT",
                                  endpointId: ep.id,
                                });
                                if (!production)
                                  toast.info(`已删除端点「${ep.name}」`);
                              }}
                            >
                              <Trash2 />
                              删除此端点
                            </Button>
                          </div>
                        )}
                      </CollapsibleContent>
                    </Collapsible>
                  </div>
                </TabsContent>

                {/* Tab 3: MCP Apps Binding */}
                {production && (
                  <TabsContent value="apps" className="space-y-4 p-5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-[13.5px] font-semibold tabular-nums">
                        已绑定应用 ({boundAppRows.length})
                      </span>
                      <div className="flex items-center gap-2">
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() =>
                            dispatch({ type: "SET_PAGE", page: "apps" })
                          }
                        >
                          管理应用
                        </Button>
                        <Button
                          size="sm"
                          disabled={!bindableTools.length}
                          onClick={openBindDialog}
                        >
                          <Plus className="h-3.5 w-3.5" />
                          绑定应用
                        </Button>
                      </div>
                    </div>

                    <div className="overflow-x-auto rounded-lg border">
                      <Table>
                        <TableHeader className="bg-muted/30">
                          <TableRow className="hover:bg-muted/30">
                            <TableHead>应用名</TableHead>
                            <TableHead>对应工具</TableHead>
                            <TableHead className="text-right">操作</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {boundAppRows.map((row) => {
                            const isFocusedRow =
                              Boolean(focusedAppId) && row.appId === focusedAppId;
                            return (
                              <TableRow
                                key={row.appId}
                                className={cn(
                                  isFocusedRow &&
                                    "bg-teal-600/8 hover:bg-teal-600/10 dark:bg-teal-400/12 dark:hover:bg-teal-400/15",
                                )}
                              >
                                <TableCell className="font-medium">
                                  {row.appName}
                                </TableCell>
                                <TableCell className="font-mono text-[12px] text-muted-foreground">
                                  {row.toolName}
                                </TableCell>
                                <TableCell className="text-right">
                                  <Button
                                    size="xs"
                                    variant="ghost"
                                    onClick={() => void handleUnbindApp(row.appId)}
                                  >
                                    解绑
                                  </Button>
                                </TableCell>
                              </TableRow>
                            );
                          })}
                          {!boundAppRows.length && (
                            <TableRow>
                              <TableCell
                                colSpan={3}
                                className="py-6 text-center text-[12px] text-muted-foreground"
                              >
                                {!ep.toolIds.length
                                  ? "请先在「工具授权」勾选工具"
                                  : bindableTools.length
                                    ? "尚未绑定应用，点击「绑定应用」添加"
                                    : "当前已授权工具暂无候选应用"}
                              </TableCell>
                            </TableRow>
                          )}
                        </TableBody>
                      </Table>
                    </div>

                    {focusedApp &&
                      !ep.appIds.includes(focusedApp.id) && (
                        <p className="text-[12px] text-muted-foreground">
                          待绑定：{focusedApp.name}
                          {ep.toolIds.includes(focusedApp.toolId)
                            ? "（点击「绑定应用」将默认预选）"
                            : "（请先在「工具授权」勾选对应工具）"}
                        </p>
                      )}

                    <div className="space-y-1.5 border-t pt-3">
                      <Label className="flex cursor-pointer items-center gap-2 text-[12.5px]">
                        <Checkbox
                          checked={!!ep.chartExport}
                          onCheckedChange={async (v) => {
                            try {
                              await api.updateEndpoint(workspace.id, ep.id, {
                                chartExport: v === true,
                              });
                              await refreshWorkspace(workspace.id);
                              toast.success("发布后生效");
                            } catch (err) {
                              toast.error(String(err));
                            }
                          }}
                        />
                        允许导出数据库名、SQL 和图表配置（发布后生效）
                      </Label>
                      {ep.chartExport && (
                        <p className="pl-6 text-[12px] text-amber-700 dark:text-amber-300">
                          导出的是不含租户条件的原始业务 SQL，下游重跑须自行附加租户过滤。
                        </p>
                      )}
                    </div>
                  </TabsContent>
                )}
              </Tabs>
            </section>
          ) : (
            <div className="flex items-center justify-center rounded-xl border bg-card p-12 text-[13px] text-muted-foreground">
              请新建或选择一个端点
            </div>
          )}
        </div>
      )}

      {/* Bind MCP App Dialog */}
      {production && (
        <Dialog open={bindAppOpen} onOpenChange={setBindAppOpen}>
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle>绑定应用</DialogTitle>
              <DialogDescription>
                绑定后该工具将退出 generate_chart 来源。同一工具仅可绑定一个应用，选择新应用将替换原有绑定，发布后生效。
              </DialogDescription>
            </DialogHeader>
            {(() => {
              const selectedTool = bindableTools.find((t) => t.id === bindToolId);
              const currentBound = selectedTool?.choices.find((c) =>
                ep?.appIds.includes(c.id),
              );
              return (
                <div className="space-y-3 py-1">
                  <div className="space-y-1.5">
                    <Label htmlFor="bind-app-tool" className="text-[12px]">
                      已授权工具
                    </Label>
                    <Select
                      value={bindToolId}
                      onValueChange={(nextToolId) => {
                        setBindToolId(nextToolId);
                        const tool = bindableTools.find((t) => t.id === nextToolId);
                        const bound = tool?.choices.find((c) =>
                          ep?.appIds.includes(c.id),
                        );
                        setBindChartId(bound?.id ?? tool?.choices[0]?.id ?? "");
                      }}
                    >
                      <SelectTrigger id="bind-app-tool" className="w-full min-w-0">
                        <SelectValue placeholder="选择工具" />
                      </SelectTrigger>
                      <SelectContent>
                        {bindableTools.map((t) => (
                          <SelectItem key={t.id} value={t.id}>
                            {t.name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="bind-app-chart" className="text-[12px]">
                      候选应用
                    </Label>
                    <Select
                      value={bindChartId}
                      onValueChange={setBindChartId}
                      disabled={!selectedTool}
                    >
                      <SelectTrigger id="bind-app-chart" className="w-full min-w-0">
                        <SelectValue placeholder="选择应用" />
                      </SelectTrigger>
                      <SelectContent>
                        {(selectedTool?.choices ?? []).map((c) => (
                          <SelectItem key={c.id} value={c.id}>
                            {c.name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    {currentBound && currentBound.id !== bindChartId && (
                      <p className="text-[11.5px] text-muted-foreground">
                        将替换当前绑定：{currentBound.name}
                      </p>
                    )}
                  </div>
                </div>
              );
            })()}
            <DialogFooter>
              <Button variant="outline" onClick={() => setBindAppOpen(false)}>
                取消
              </Button>
              <Button
                disabled={!bindToolId || !bindChartId || bindSaving}
                onClick={() => void handleBindApp()}
              >
                {bindSaving ? "保存中…" : "确认绑定"}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}

      {/* Publish Release Dialog */}
      <Dialog open={publishOpen} onOpenChange={setPublishOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Rocket className="h-4 w-4" />
              发布不可变快照
            </DialogTitle>
            <DialogDescription>
              {production
                ? "发布将固定工具和资产版本。每个端点有可出图的授权查询时自动提供一个 generate_chart，排除预置和固定应用。"
                : "发布前客户端将继续使用旧快照。"}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3 py-1">
            <div className="grid grid-cols-3 gap-2 rounded-lg border bg-muted/20 p-3 text-center">
              <div>
                <div className="text-[11.5px] text-muted-foreground">
                  影响端点
                </div>
                <div className="mt-0.5 text-[15px] font-semibold tabular-nums">
                  {workspace.endpoints.length}
                </div>
              </div>
              <div>
                <div className="text-[11.5px] text-muted-foreground">
                  授权工具总数
                </div>
                <div className="mt-0.5 text-[15px] font-semibold tabular-nums">
                  {totalAuthTools}
                </div>
              </div>
              <div>
                <div className="text-[11.5px] text-muted-foreground">
                  草稿 / 待发布修改
                </div>
                <div className="mt-0.5 text-[15px] font-semibold tabular-nums">
                  {draftOrModCount}
                </div>
              </div>
            </div>

            {protectedEndpoints.length > 0 && (
              <div className="space-y-1.5 rounded-lg border bg-muted/25 p-3 text-[12px]">
                <div className="font-medium">
                  租户隔离校验 · {protectedEndpoints.length} 个端点
                </div>
                {protectedEndpoints.map((e) => (
                  <div
                    key={e.id}
                    className="flex flex-wrap items-center justify-between gap-2"
                  >
                    <span>{e.name}</span>
                    <span className="font-mono text-[11.5px] text-muted-foreground">
                      {mappingSummary(e)}
                    </span>
                  </div>
                ))}
                <p className="pt-1 text-[11.5px] text-muted-foreground">
                  发布时会检查签名密钥、身份映射与关联表字段；检查失败将保留当前线上版本。
                </p>
              </div>
            )}

            <div className="space-y-1.5">
              <Label htmlFor="release-summary" className="text-[12px]">
                发布说明
              </Label>
              <Input
                id="release-summary"
                value={releaseNote}
                onChange={(e) => setReleaseNote(e.target.value)}
                placeholder="填写本次发布说明"
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setPublishOpen(false)}>
              取消
            </Button>
            <Button disabled={publishing || !canPublish} onClick={handlePublish}>
              <ShieldCheck className="h-3.5 w-3.5" />
              {publishing ? "发布中…" : "确认发布"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Release History Sheet */}
      <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
        <SheetContent className="flex w-full flex-col gap-4 sm:max-w-md">
          <SheetHeader>
            <SheetTitle className="flex items-center gap-2">
              <History className="h-4 w-4" />
              历史版本与回滚
            </SheetTitle>
            <SheetDescription>
              查看当前工作空间的不可变发布快照，必要时可一键回滚到历史版本。
            </SheetDescription>
          </SheetHeader>
          <div className="flex-1 space-y-2.5 overflow-y-auto px-4 pb-4">
            {workspace.releases.length === 0 && (
              <p className="py-6 text-center text-[12.5px] text-muted-foreground">
                暂无已发布版本
              </p>
            )}
            {workspace.releases.map((r) => (
              <div key={r.id} className="space-y-1.5 rounded-lg border p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-[13px] font-semibold tabular-nums">
                    {r.version}
                  </span>
                  {r.isCurrent ? (
                    <Badge>当前线上</Badge>
                  ) : (
                    <Button
                      size="xs"
                      variant="outline"
                      onClick={async () => {
                        if (!production && !r.snapshot) {
                          toast.info("历史演示版本无数据快照");
                          return;
                        }
                        if (
                          !(await askConfirm({
                            title: "回滚版本快照",
                            description:
                              "回滚将恢复当时的工具、端点与视图配置，确认继续？",
                            confirmLabel: "确认回滚",
                            destructive: true,
                          }))
                        )
                          return;
                        dispatch({ type: "ROLLBACK_RELEASE", releaseId: r.id });
                        if (!production)
                          toast.info(`已回滚至快照 ${r.version}`);
                      }}
                    >
                      <RotateCcw className="h-3 w-3" />
                      回滚
                    </Button>
                  )}
                </div>
                <p className="text-[12.5px] text-muted-foreground">
                  {r.summary}
                </p>
                <div className="text-[11.5px] text-muted-foreground tabular-nums">
                  {r.author} · {r.createdAt} · {r.toolCount} 个工具
                </div>
              </div>
            ))}
          </div>
        </SheetContent>
      </Sheet>

      {/* Create Endpoint Dialog */}
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>新建 MCP 端点分组</DialogTitle>
            <DialogDescription>
              为不同 Agent 或业务场景创建独立端点与工具白名单。
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3 py-1">
            <div className="space-y-1.5">
              <Label className="text-[12px]">端点标识（Slug）</Label>
              <Input
                className="font-mono"
                value={newSlug}
                onChange={(e) => setNewSlug(e.target.value)}
                placeholder="如 inventory-ro"
              />
            </div>
            <div className="space-y-1.5">
              <Label className="text-[12px]">展示名称</Label>
              <Input
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="如 库存查询助手端点"
              />
            </div>
            <div className="space-y-1.5">
              <Label className="text-[12px]">说明</Label>
              <Input
                value={newDesc}
                onChange={(e) => setNewDesc(e.target.value)}
                placeholder="说明该端点服务的客户端或业务场景"
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button onClick={handleCreateEndpoint}>创建端点</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
