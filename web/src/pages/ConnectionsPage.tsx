import { ConnectionProfile } from "@/components/connection-profile";
import { Fragment, useEffect, useState } from "react";
import { ArrowRightLeft, ChevronDown, ChevronRight, CornerDownRight, Database, MoreHorizontal, Plus, Pencil, Search } from "lucide-react";
import { toast } from "sonner";
import { askConfirm } from "@/components/confirm-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Sheet, SheetHeader, SheetContent, SheetTitle, SheetDescription } from "@/components/ui/sheet";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Table, TableRow, TableBody, TableCell, TableHead, TableHeader } from "@/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ConnectionDialog, driverName } from "@/components/connection-dialog";
import { DbIcon } from "@/components/db-icon";
import { Head, useDesk } from "@/components/workbench";
import { SpecDrawer, StatusDot } from "@/components/studio-bits";
import { toConnectionSpec } from "@/lib/spec";
import { catalog, makeTool } from "@/lib/query";
import { connectionFamily, defaultSchemaForConnection, quoteIdent } from "@/lib/connections";
import { api } from "@/lib/api";
import { useStudio } from "@/lib/store";
import type { Connection } from "@/types/studio";

type SourceGroup = "analytics" | "sync";

function childScopeSubtitle(c: Connection): string {
  if (connectionFamily(c) === "mysql") {
    return c.tenantPolicy?.enabled
      ? `租户隔离 · ${c.tenantPolicy.defaultColumn || "tenant_id"}`
      : "未开启租户隔离";
  }
  return `Schema · ${c.schema || defaultSchemaForConnection(c) || "public"}`;
}

function groupStatus(members: Connection[]): {
  status: "connected" | "warning" | "error" | "standby";
  label: string;
} {
  const connected = members.filter((m) => m.status === "connected").length;
  const label = `${connected}/${members.length} 已连接`;
  if (members.some((m) => m.status === "error")) return { status: "error", label };
  if (members.some((m) => m.status === "warning")) return { status: "warning", label };
  if (connected === members.length) return { status: "connected", label };
  return { status: "standby", label };
}

function scopeLabel(c: Connection, group: SourceGroup): string {
  if (group === "analytics") return c.database || "未指定数据库";
  if (c.kind === "kafka") return c.database || "按 Topic 采集";
  if (c.kind === "s3") return c.database || "按 Bucket / 前缀采集";
  if (c.kind === "http") return c.database || "按接口路径采集";
  if (c.kind === "mongodb") return c.database || "全部库 / Collection";
  return c.database || "全部库（未设默认库）";
}

export function ConnectionsPage() {
  const { w: workspace, go, dispatch, state } = useDesk();
  const { production, refreshWorkspace } = useStudio();
  const allSources = workspace.connections.filter((c) => c.role === "source");
  const [profile, setProfile] = useState<Connection | "new">();
  const [expanded, expand] = useState<string[]>([]);
  const all = catalog(workspace);
  const analyticsSources = allSources.filter((c) => c.allowDirectQuery === true);
  const analyticsCount = new Set(analyticsSources.map(c => c.profileId || c.id)).size;
  const syncSources = allSources.filter((c) => c.allowDirectQuery !== true && c.allowSync === true);
  const [activeGroup, setActiveGroup] = useState<SourceGroup>(() => {
    const target = workspace.connections.find((c) => c.id === state.focus);
    if (target?.role === "source") return target.allowDirectQuery ? "analytics" : "sync";
    if (analyticsSources.length === 0 && syncSources.length > 0) return "sync";
    return "analytics";
  });
  const [editor, setEditor] = useState<{ target: Connection | "new"; usage: SourceGroup } | null>(
    state.focus === "new" && (!production || activeGroup !== "analytics") ? { target: "new", usage: activeGroup } : null,
  );
  const [selected, view] = useState(state.focus),
    [q, search] = useState(""),
    [tableQuery, setTableQuery] = useState(""),
    [spec, inspect] = useState<Connection>();
  const conn = allSources.find((c) => c.id === selected);

  useEffect(() => {
    const target = workspace.connections.find((c) => c.id === state.focus);
    if (target?.role === "source") {
      setActiveGroup(target.allowDirectQuery ? "analytics" : "sync");
      view(target.id);
    }
    if (state.focus === "new") {
      if (production && activeGroup === "analytics") {
        setProfile("new");
      } else {
        setEditor({ target: "new", usage: activeGroup });
      }
    }
  }, [state.focus]);

  const filterByQuery = (list: Connection[]) => {
    const kw = q.trim().toLowerCase();
    if (!kw) return list;
    return list.filter((c) =>
      [c.profileName, c.name, c.endpointLabel, driverName(c.kind), c.database]
        .join(" ")
        .toLowerCase()
        .includes(kw),
    );
  };
  const analyticsMatches = filterByQuery(analyticsSources);
  const syncMatches = filterByQuery(syncSources);
  const quickCreateTool = (conn: Connection, tableName?: string, tableSchema?: string) => {
    const external = all.find(
      (a) => a.connectionId === conn.id && a.name === tableName && a.schema === tableSchema,
    );
    if (external) {
      dispatch({ type: "CREATE_TOOL_AND_OPEN", tool: makeTool(external) });
      return;
    }
    const schemaName = tableSchema || conn.schema || defaultSchemaForConnection(conn) || (conn.dialect === "postgres" ? "public" : conn.dialect === "sqlserver" ? "dbo" : "");
    const tblRef = tableName ? `${schemaName ? schemaName + "." : ""}${tableName}` : "your_table";
    const sqlTblRef = tableName
      ? [schemaName, tableName].filter(Boolean).map((part) => quoteIdent(conn.dialect, part)).join(".")
      : "your_table";
    const isRedis = conn.kind === "redis";
    const isHttp = conn.kind === "http";
    const sqlTemplate =
      conn.dialect === "sqlserver"
        ? `SELECT TOP (:limit) *\nFROM ${sqlTblRef};`
        : `SELECT *\nFROM ${sqlTblRef}\nLIMIT :limit;`;
    dispatch({
      type: "CREATE_TOOL_AND_OPEN",
      tool: {
        id: `tool-${Date.now()}`,
        name: isRedis
          ? `${conn.name}_lookup`
          : isHttp
            ? `${conn.name}_fetch`
            : tableName
              ? `query_${tableName}`
              : `query_${conn.name}`,
        description: tableName
          ? `${conn.role === "source" ? "直连只读" : "分析库"}查询 ${tblRef}`
          : `基于 ${conn.name} 的自定义工具`,
        sourceMode: isHttp ? "http" : isRedis ? "redis" : conn.role === "source" ? "direct" : "warehouse",
        connectionId: conn.id,
        dialect: conn.dialect,
        kind: isHttp ? "http" : isRedis ? "redis" : "sql",
        readOnlyGuard: true,
        content: isRedis
          ? `HGETALL key:{{id}}`
          : isHttp
            ? `GET /resources/{{id}}\nAccept: application/json`
            : sqlTemplate,
        params: [
          isRedis || isHttp
            ? { name: "id", type: "string", required: true, defaultValue: "1001", description: "标识 ID" }
            : {
                name: "limit",
                type: "number",
                required: false,
                defaultValue: "20",
                description: "最大返回条数",
              },
        ],
        hasApp: false,
        status: "draft",
        revision: 1,
        callsToday: 0,
        avgLatencyMs: 0,
        createdBy: "human",
      },
    });
    if (!production) toast.success(`已基于 ${conn.name}${tableName ? `.${tableName}` : ""} 创建工具草稿`);
  };

  const renderSection = (group: SourceGroup, matches: Connection[], totalCount: number) => {
    const isAnalytics = group === "analytics";
    const groups = new Map<string,Connection[]>();
    for (const c of matches) {
      const key = c.profileId || c.id;
      if (!groups.has(key)) groups.set(key, []);
      groups.get(key)!.push(c);
    }
    return (
      <Card className="overflow-hidden py-0 gap-0">
        <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3 border-b bg-muted/20 px-5 py-4">
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              {isAnalytics ? (
                <Database className="h-4 w-4 text-sky-600 dark:text-sky-400" />
              ) : (
                <ArrowRightLeft className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
              )}
              <CardTitle className="text-[14.5px] leading-5">
                {isAnalytics ? "分析直连数据源（SQL & MCP）" : "同步数据源（数据集成 / CDC）"}
              </CardTitle>
              <Badge
                variant="outline"
                className={
                  isAnalytics
                    ? "border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300"
                    : "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                }
              >
                {isAnalytics ? "直连只读" : "入仓专用"}
              </Badge>
              <Badge variant="secondary" className="tabular-nums">
                {totalCount}
              </Badge>
            </div>
            <CardDescription className="text-[12px] leading-[18px]">
              {isAnalytics
                ? "按数据库实例统一管理连接与凭据、勾选多个数据库。MySQL 支持工具级跨库授权，PG / 金仓 / SQL Server 按单库独立执行。"
                : "数据库可留空，支持 dlt / OLake CDC 抽取与 Kafka / S3 / MongoDB / HTTP 等接入源；不直接暴露为 MCP 工具。"}
            </CardDescription>
          </div>
          <div className="flex items-center gap-2">
            <div className="relative w-56 max-w-full">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                className="h-8 pl-8 text-[12.5px]"
                placeholder={isAnalytics ? "搜索直连数据源..." : "搜索同步数据源..."}
                value={q}
                onChange={(e) => search(e.target.value)}
              />
            </div>
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {matches.length > 0 ? (
            <Table>
              <TableHeader className="bg-muted/30">
                <TableRow className="hover:bg-muted/30">
                  <TableHead>连接</TableHead>
                  <TableHead>{isAnalytics ? "地址 / 绑定数据库" : "地址 / 采集范围"}</TableHead>
                  <TableHead>{isAnalytics ? "去向" : "接入能力"}</TableHead>
                  <TableHead>{isAnalytics ? "下游引用" : "同步任务"}</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead className="text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {[...groups.entries()].map(([key, members]) => {
                  const first = members[0];
                  const isGroup = Boolean(first.profileId);
                  const open = !isGroup || expanded.includes(key) || !!q.trim();
                  const toggleGroup = () => {
                    if (q.trim()) return;
                    expand(open ? expanded.filter((id) => id !== key) : [...expanded, key]);
                  };
                  const groupTools = workspace.tools.filter((t) =>
                    members.some((m) => m.id === t.connectionId),
                  ).length;
                  const groupQueries =
                    workspace.queries?.filter((x) =>
                      members.some((m) => m.id === x.connectionId),
                    ).length ?? 0;
                  const dbPreview =
                    members.length === 1
                      ? members[0]?.database || ""
                      : `${members[0]?.database || ""} 等 ${members.length} 个库`;
                  const aggStatus = groupStatus(members);
                  return (
                    <Fragment key={key}>
                      {isGroup && (
                        <TableRow className="bg-muted/25 hover:bg-muted/40">
                          <TableCell>
                            <div className="flex items-center gap-2">
                              <Button
                                type="button"
                                variant="ghost"
                                size="icon-xs"
                                aria-expanded={open}
                                aria-label={
                                  (open ? "收起 " : "展开 ") + (first.profileName || first.name)
                                }
                                disabled={!!q.trim()}
                                onClick={toggleGroup}
                              >
                                {open ? (
                                  <ChevronDown className="h-4 w-4 text-muted-foreground" />
                                ) : (
                                  <ChevronRight className="h-4 w-4 text-muted-foreground" />
                                )}
                              </Button>
                              <button
                                type="button"
                                disabled={!!q.trim()}
                                onClick={toggleGroup}
                                className="flex min-w-0 items-center gap-2.5 text-left"
                              >
                                <DbIcon kind={first.kind} size="md" />
                                <div className="min-w-0">
                                  <div className="flex items-center gap-1.5">
                                    <span className="truncate text-[13.5px] leading-[20px] font-semibold tracking-[-0.01em] text-foreground">
                                      {first.profileName}
                                    </span>
                                    <Badge
                                      variant="secondary"
                                      className="px-1.5 py-0 text-[11px] font-medium tabular-nums"
                                    >
                                      {members.length} 库
                                    </Badge>
                                  </div>
                                  <div className="text-[12px] leading-[16px] text-muted-foreground">
                                    {driverName(first.kind)}
                                  </div>
                                </div>
                              </button>
                            </div>
                          </TableCell>
                          <TableCell>
                            <div
                              className="max-w-56 truncate font-mono text-[12.5px] leading-[18px] text-foreground/90 tabular-nums"
                              title={first.endpointLabel}
                            >
                              {first.endpointLabel}
                            </div>
                            <div
                              className="max-w-56 truncate font-mono text-[11.5px] leading-[16px] text-muted-foreground tabular-nums"
                              title={members.map((m) => m.database).join("、")}
                            >
                              {dbPreview}
                            </div>
                          </TableCell>
                          <TableCell>
                            <div className="flex flex-wrap gap-1">
                              <Badge variant="outline" className="text-[11px]">
                                SQL
                              </Badge>
                              <Badge variant="outline" className="text-[11px]">
                                MCP
                              </Badge>
                            </div>
                          </TableCell>
                          <TableCell className="text-[12.5px] leading-[18px] text-muted-foreground tabular-nums">
                            {`${groupTools} 工具 · ${groupQueries} 查询`}
                          </TableCell>
                          <TableCell>
                            <StatusDot status={aggStatus.status} label={aggStatus.label} />
                          </TableCell>
                          <TableCell className="text-right">
                            <Button
                              variant="outline"
                              size="xs"
                              onClick={() => setProfile(first)}
                            >
                              管理实例
                            </Button>
                          </TableCell>
                        </TableRow>
                      )}
                      {open &&
                        members.map((c) => {
                          const syncJobs = (workspace.syncJobs ?? []).filter(
                            (j) => j.connectionId === c.id,
                          ).length;
                          const pipes =
                              workspace.pipelines.filter((p) => p.sourceId === c.id).length +
                              syncJobs,
                            tools = workspace.tools.filter((t) => t.connectionId === c.id).length,
                            queries =
                              workspace.queries?.filter((x) => x.connectionId === c.id).length ?? 0;
                          const used = pipes || tools || queries;
                          return (
                            <TableRow
                              key={c.id}
                              className={isGroup ? "bg-background hover:bg-muted/20" : undefined}
                            >
                              <TableCell className={isGroup ? "pl-9" : undefined}>
                                {isGroup ? (
                                  <button
                                    type="button"
                                    onClick={() => view(c.id)}
                                    className="flex items-center gap-2 text-left"
                                  >
                                    <CornerDownRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground/55" />
                                    <div className="min-w-0">
                                      <div className="text-[13px] leading-[19px] font-medium text-foreground hover:underline">
                                        {c.name}
                                      </div>
                                    </div>
                                  </button>
                                ) : (
                                  <button
                                    type="button"
                                    onClick={() => view(c.id)}
                                    className="flex items-center gap-2.5 text-left"
                                  >
                                    <DbIcon kind={c.kind} size="md" />
                                    <div>
                                      <div className="text-[13.5px] leading-[20px] font-semibold tracking-[-0.01em] text-foreground hover:underline">
                                        {c.name}
                                      </div>
                                      <div className="text-[12px] leading-[16px] text-muted-foreground">
                                        {driverName(c.kind)}
                                      </div>
                                    </div>
                                  </button>
                                )}
                              </TableCell>
                              <TableCell>
                                {isGroup ? (
                                  <>
                                    <div className="max-w-56 truncate font-mono text-[12.5px] leading-[18px] text-foreground/90 tabular-nums">
                                      {c.database}
                                    </div>
                                    <div className="text-[11.5px] leading-[16px] text-muted-foreground">
                                      {childScopeSubtitle(c)}
                                    </div>
                                  </>
                                ) : (
                                  <>
                                    <div
                                      className="max-w-56 truncate font-mono text-[12.5px] leading-[18px] text-foreground/90 tabular-nums"
                                      title={c.endpointLabel}
                                    >
                                      {c.endpointLabel}
                                    </div>
                                    <div className="font-mono text-[11.5px] leading-[16px] text-muted-foreground tabular-nums">
                                      {scopeLabel(c, group)}
                                    </div>
                                  </>
                                )}
                              </TableCell>
                              <TableCell>
                                {isAnalytics ? (
                                  <div
                                    className={
                                      isGroup
                                        ? "flex flex-wrap gap-1 opacity-70"
                                        : "flex flex-wrap gap-1"
                                    }
                                  >
                                    <Badge variant="outline" className="text-[11px]">
                                      SQL
                                    </Badge>
                                    <Badge variant="outline" className="text-[11px]">
                                      MCP
                                    </Badge>
                                  </div>
                                ) : (
                                  <div className="flex flex-wrap gap-1">
                                    <Badge variant="outline" className="text-[11px]">
                                      批同步
                                    </Badge>
                                    {c.cdcSupported && (
                                      <Badge
                                        variant="outline"
                                        className="border-emerald-500/30 bg-emerald-500/10 text-[11px] text-emerald-700 dark:text-emerald-300"
                                      >
                                        CDC
                                      </Badge>
                                    )}
                                  </div>
                                )}
                              </TableCell>
                              <TableCell className="text-[12.5px] leading-[18px] text-muted-foreground tabular-nums">
                                {isAnalytics
                                  ? `${tools} 工具 · ${queries} 查询`
                                  : `${pipes} 同步任务`}
                              </TableCell>
                              <TableCell>
                                <StatusDot
                                  status={c.status}
                                  label={c.status === "standby" ? "未测试" : undefined}
                                />
                              </TableCell>
                              <TableCell className="text-right">
                        <div className="inline-flex items-center justify-end gap-1">
                          <Button
                            variant="outline"
                            size="xs"
                            onClick={() => setEditor({ target: c, usage: group })}
                          >
                            <Pencil />
                            {c.profileId ? "配置数据库" : "编辑"}
                          </Button>
                          {production && isAnalytics && !c.profileId && (
                            <Button size="xs" variant="ghost" onClick={() => setProfile(c)}>
                              归入共享实例
                            </Button>
                          )}
                          {!isAnalytics && c.allowSync && (
                            <Button variant="ghost" size="xs" onClick={() => go("pipelines", "sync/" + c.id)}>
                              同步
                            </Button>
                          )}
                          {isAnalytics && c.allowDirectQuery && (
                            <Button
                              variant="ghost"
                              size="xs"
                              onClick={() => quickCreateTool(c, c.tables[0]?.name, c.tables[0]?.schema)}
                            >
                              建工具
                            </Button>
                          )}
                          <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                              <Button variant="ghost" size="icon-xs" aria-label={c.name + " 更多"}>
                                <MoreHorizontal />
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end">
                              <DropdownMenuItem onClick={() => view(c.id)}>连接详情</DropdownMenuItem>
                              <DropdownMenuItem
                                onClick={() => {
                                  if (production) {
                                    void (async () => {
                                      try {
                                        const res = await api.testSavedConnection(workspace.id, c.id);
                                        await refreshWorkspace(workspace.id);
                                        toast.success(res.message || "连接测试通过");
                                      } catch (e) {
                                        toast.error(e instanceof Error ? e.message : String(e));
                                        await refreshWorkspace(workspace.id).catch(() => undefined);
                                      }
                                    })();
                                    return;
                                  }
                                  dispatch({
                                    type: "UPDATE_CONNECTION",
                                    connection: { ...c, status: "connected", lastCheckedAt: "刚刚" },
                                  });
                                  toast.success("模拟测试通过");
                                }}
                              >
                                测试连接
                              </DropdownMenuItem>
                              <DropdownMenuItem onClick={() => inspect(c)}>查看 YAML</DropdownMenuItem>
                              <DropdownMenuItem
                                onClick={async () => {
                                  if (used) return toast.error("请先移除关联的任务、工具或保存查询");
                                  if (!(await askConfirm({ title: "删除连接", description: `删除连接「${c.name}」？`, confirmLabel: "删除", destructive: true }))) return;
                                  if (production) {
                                    void (async () => {
                                      try {
                                        await api.deleteConnection(workspace.id, c.id);
                                        await refreshWorkspace(workspace.id);
                                        toast.success("连接已删除");
                                      } catch (e) {
                                        toast.error(e instanceof Error ? e.message : String(e));
                                      }
                                    })();
                                    return;
                                  }
                                  dispatch({ type: "DELETE_CONNECTION", id: c.id });
                                }}
                              >
                                删除连接
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>
                      </TableCell>
                    </TableRow>
                  );
                })}
                    </Fragment>
                  );
                })}
              </TableBody>
            </Table>
          ) : (
            <div className="px-5 py-6 text-center text-[12.5px] text-muted-foreground">
              {q.trim()
                ? `未找到匹配「${q.trim()}」的${isAnalytics ? "分析直连" : "同步"}数据源`
                : isAnalytics
                  ? "暂无分析直连数据源，点击右上角「添加直连数据源」创建。"
                  : "暂无同步数据源，点击右上角「添加同步数据源」创建。"}
            </div>
          )}
        </CardContent>
      </Card>
    );
  };

  return (
    <>
      <Head
        title="数据源"
        description="两类连接用途互斥，不共用同一条连接记录；同一业务库如需同时直连查询与同步入仓，请分别创建（便于隔离只读查询与同步账号/备库）。"
      >
        <Button
          size="sm"
          onClick={() => {
            if (production && activeGroup === "analytics") {
              setProfile("new");
              return;
            }
            setEditor({ target: "new", usage: activeGroup });
          }}
        >
          <Plus />
          {activeGroup === "analytics" ? "添加直连数据源" : "添加同步数据源"}
        </Button>
      </Head>

      <div className="space-y-4">
        <Tabs
          value={activeGroup}
          onValueChange={(v) => {
            setActiveGroup(v as SourceGroup);
            search("");
          }}
        >
          <TabsList className="grid w-full grid-cols-1 gap-3 bg-transparent p-0 group-data-horizontal/tabs:h-auto sm:grid-cols-2" aria-label="数据源用途">
            <TabsTrigger
              value="analytics"
              className="group h-auto flex-col items-stretch justify-start gap-2 rounded-xl border border-border bg-card p-4 text-left whitespace-normal shadow-none transition-all hover:border-sky-500/40 hover:bg-muted/30 data-[state=active]:border-sky-500/60 data-[state=active]:bg-sky-500/5 data-[state=active]:shadow-xs dark:data-[state=active]:bg-sky-500/10"
            >
              <div className="flex w-full items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-sky-500/12 text-sky-700 dark:text-sky-300">
                    <Database className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-[13.5px] font-semibold text-foreground">分析直连数据源</span>
                      <Badge
                        variant="outline"
                        className="border-sky-500/30 bg-sky-500/10 text-[11px] text-sky-700 dark:text-sky-300"
                      >
                        SQL &amp; MCP
                      </Badge>
                    </div>
                    <div className="text-[11.5px] font-normal text-muted-foreground">
                      按库绑定 · 只读查询 · SQL 与 MCP
                    </div>
                  </div>
                </div>
                <span className="text-[22px] font-semibold tracking-tight text-foreground tabular-nums">
                  {analyticsCount}
                </span>
              </div>
            </TabsTrigger>

            <TabsTrigger
              value="sync"
              className="group h-auto flex-col items-stretch justify-start gap-2 rounded-xl border border-border bg-card p-4 text-left whitespace-normal shadow-none transition-all hover:border-emerald-500/40 hover:bg-muted/30 data-[state=active]:border-emerald-500/60 data-[state=active]:bg-emerald-500/5 data-[state=active]:shadow-xs dark:data-[state=active]:bg-emerald-500/10"
            >
              <div className="flex w-full items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-500/12 text-emerald-700 dark:text-emerald-300">
                    <ArrowRightLeft className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-[13.5px] font-semibold text-foreground">同步数据源</span>
                      <Badge
                        variant="outline"
                        className="border-emerald-500/30 bg-emerald-500/10 text-[11px] text-emerald-700 dark:text-emerald-300"
                      >
                        数据集成 / CDC
                      </Badge>
                    </div>
                    <div className="text-[11.5px] font-normal text-muted-foreground">
                      库可留空 · 支持 14 种源 · 不暴露为 MCP
                    </div>
                  </div>
                </div>
                <span className="text-[22px] font-semibold tracking-tight text-foreground tabular-nums">
                  {syncSources.length}
                </span>
              </div>
            </TabsTrigger>
          </TabsList>
        </Tabs>

        {renderSection(
          activeGroup,
          activeGroup === "analytics" ? analyticsMatches : syncMatches,
          activeGroup === "analytics" ? analyticsCount : syncSources.length,
        )}
      </div>

      {profile && <ConnectionProfile workspace={workspace} source={profile==="new"?undefined:profile} close={()=>setProfile(undefined)} refresh={()=>refreshWorkspace(workspace.id)} />}
      {editor && (
        <ConnectionDialog
          existing={editor.target === "new" ? undefined : editor.target}
          usage={editor.usage}
          onClose={() => setEditor(null)}
          onSaved={() => search("")}
        />
      )}
      <Sheet open={!!conn} onOpenChange={(o) => { if (!o) { view(undefined); setTableQuery(""); } }}>
        <SheetContent className="sm:max-w-xl overflow-auto">
          {conn && (
            <>
              <SheetHeader>
                <SheetTitle>{conn.name}</SheetTitle>
                <SheetDescription className="text-[12.5px]">
                  {driverName(conn.kind)} ·{" "}
                  <span className="font-mono tabular-nums">{conn.endpointLabel}</span> · {conn.lastCheckedAt}
                </SheetDescription>
              </SheetHeader>
              <div className="px-5 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Input
                    className="h-8 max-w-xs text-[12.5px]"
                    placeholder="搜索表名或 Schema..."
                    value={tableQuery}
                    onChange={(e) => setTableQuery(e.target.value)}
                  />
                  <span className="text-[12px] text-muted-foreground tabular-nums">
                    {conn.tables.filter((t) => {
                      const kw = tableQuery.trim().toLowerCase();
                      return !kw || `${t.schema}.${t.name}`.toLowerCase().includes(kw);
                    }).length}{" "}
                    / {conn.tables.length} 张表
                  </span>
                </div>
                {conn.tables
                  .filter((t) => {
                    const kw = tableQuery.trim().toLowerCase();
                    return !kw || `${t.schema}.${t.name}`.toLowerCase().includes(kw);
                  })
                  .map((t) => (
                  <section key={t.schema + t.name}>
                    <div className="line">
                      <strong className="mr-auto font-mono text-[13px]">
                        {t.schema}.{t.name}
                      </strong>
                      {conn.allowDirectQuery && (
                        <>
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => go("sql", conn.id + "/" + t.schema + "/" + t.name)}
                          >
                            只读查询
                          </Button>
                          <Button size="sm" onClick={() => quickCreateTool(conn, t.name, t.schema)}>
                            建工具
                          </Button>
                        </>
                      )}
                    </div>
                    <p className="sub mt-2">{t.columns.map((k) => k.name).join(" · ")}</p>
                  </section>
                ))}
                {conn.allowSync && (
                  <Button size="sm" onClick={() => go("pipelines", "sync/" + conn.id)}>
                    新建同步任务
                  </Button>
                )}
                {workspace.pipelines
                  .filter((p) => p.sourceId === conn.id)
                  .map((p) => (
                    <div key={p.id}>
                      <Button
                        variant="link"
                        onClick={() => {
                          dispatch({ type: "SELECT_PIPELINE", id: p.id });
                          go("pipelines");
                        }}
                      >
                        任务 · {p.name}
                      </Button>
                    </div>
                  ))}
                {(workspace.syncJobs ?? [])
                  .filter((j) => j.connectionId === conn.id)
                  .map((j) => (
                    <div key={j.id}>
                      <Button variant="link" onClick={() => go("pipelines", "sync/" + j.id)}>
                        同步任务 · {j.name}
                      </Button>
                    </div>
                  ))}
                {workspace.tools
                  .filter((t) => t.connectionId === conn.id)
                  .map((t) => (
                    <div key={t.id}>
                      <Button
                        variant="link"
                        onClick={() => {
                          dispatch({ type: "SET_TOOL_FILTER_CONN", connectionId: conn.id });
                          dispatch({ type: "SELECT_TOOL", id: t.id });
                          go("tools");
                        }}
                      >
                        工具 · {t.name}
                      </Button>
                    </div>
                  ))}
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>
      <SpecDrawer
        open={!!spec}
        onOpenChange={(o) => !o && inspect(undefined)}
        title={spec?.name ?? ""}
        yaml={spec ? toConnectionSpec(spec) : ""}
      />
    </>
  );
}
