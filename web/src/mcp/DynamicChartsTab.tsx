import { useMemo, useState } from "react";
import {
  ArrowUpRight,
  ChartColumn,
  ChevronLeft,
  ChevronRight,
  Search,
  Wrench,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Collapsible, CollapsibleTrigger, CollapsibleContent } from "@/components/ui/collapsible";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useStudio } from "@/lib/store";
import { cn } from "@/lib/utils";
import type { ToolDef } from "@/types/studio";
import { toolDomain } from "./appMeta";

export type DynamicChartPublishStatus = "published" | "modified" | "draft";

export const DYNAMIC_STATUS_META: Record<
  DynamicChartPublishStatus,
  { label: string; badgeClass: string; dotClass: string; hint: string }
> = {
  published: {
    label: "已发布",
    badgeClass:
      "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
    dotClass: "bg-emerald-500",
    hint: "已发布，实际来源取决于端点授权和固定绑定",
  },
  modified: {
    label: "已修改",
    badgeClass:
      "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300",
    dotClass: "bg-amber-500",
    hint: "开关已开启，但存在未发布修改；发布后以线上版本为准",
  },
  draft: {
    label: "未发布",
    badgeClass: "border-border bg-muted/60 text-muted-foreground",
    dotClass: "bg-slate-400",
    hint: "开关已开启，发布后生效",
  },
};

import { toolHasDynamicChart } from "@/lib/dynamic-chart";

/** 仅依据已加载的工具状态判断，避免把未发布的开关误报为已发布。 */
export function dynamicChartPublishStatus(
  tool: ToolDef,
): DynamicChartPublishStatus {
  if (tool.status === "published") return "published";
  if (tool.status === "modified") return "modified";
  return "draft";
}

const PAGE_SIZE = 8;

export function DynamicChartsTab({
  toolFilterId = "",
}: {
  toolFilterId?: string;
}) {
  const { workspace: ws, dispatch } = useStudio();
  const [q, setQ] = useState("");
  const [statusFilter, setStatusFilter] = useState<
    "all" | DynamicChartPublishStatus
  >("all");
  const [domainFilter, setDomainFilter] = useState("all");
  const [page, setPage] = useState(1);

  const connectionMap = useMemo(
    () => new Map(ws.connections.map((c) => [c.id, c])),
    [ws.connections],
  );

  const scopedTools = useMemo(() => {
    const list = ws.tools.filter(toolHasDynamicChart);
    return toolFilterId ? list.filter((t) => t.id === toolFilterId) : list;
  }, [ws.tools, toolFilterId]);

  const statusCounts = useMemo(() => {
    const counts = {
      all: scopedTools.length,
      published: 0,
      modified: 0,
      draft: 0,
    };
    for (const t of scopedTools) counts[dynamicChartPublishStatus(t)]++;
    return counts;
  }, [scopedTools]);

  const domains = useMemo(() => {
    const set = new Set<string>();
    for (const t of scopedTools) set.add(toolDomain(t.name));
    return Array.from(set).sort();
  }, [scopedTools]);

  const visible = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return scopedTools.filter((t) => {
      const st = dynamicChartPublishStatus(t);
      if (statusFilter !== "all" && st !== statusFilter) return false;
      if (domainFilter !== "all" && toolDomain(t.name) !== domainFilter)
        return false;
      if (needle) {
        const conn = connectionMap.get(t.connectionId);
        const hay = [t.outputConfig?.displayName ?? "",
          t.name,
          t.description ?? "",
          conn?.name ?? "",
          conn?.database ?? "",
        ]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
  }, [scopedTools, connectionMap, q, statusFilter, domainFilter]);

  const totalPages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  const safePage = Math.min(page, totalPages);
  const pageItems = useMemo(
    () => visible.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE),
    [visible, safePage],
  );

  function jumpToTool(tool: ToolDef) {
    dispatch({
      type: "SET_TOOL_FILTER_CONN",
      connectionId: tool.connectionId || "all",
    });
    dispatch({ type: "SELECT_TOOL", id: tool.id });
    dispatch({ type: "SET_PAGE", page: "tools" });
  }

  function jumpToEndpoint(tool: ToolDef) {
    dispatch({ type: "SET_PAGE", page: "endpoints", focus: tool.id });
  }

  return (
    <Collapsible defaultOpen={Boolean(toolFilterId) || !scopedTools.length} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4">
        <div className="space-y-1.5">
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            <ChartColumn className="size-4 text-primary" />
            动态图表
          </h2>
          <p className="text-xs text-muted-foreground">
            每个端点共用一个 <code>generate_chart</code>。以下为候选来源，在工具返回配置开启并授权发布后生效。绑定固定应用的查询除外，无可用来源时隐藏。
          </p>
          <div className="flex flex-wrap items-center gap-3 text-xs tabular-nums">
            <strong className="font-medium">覆盖 {statusCounts.all} 个工具</strong>
            {Object.entries(DYNAMIC_STATUS_META).map(([status, meta]) => (
              <span key={status} className="inline-flex items-center gap-1.5" title={meta.hint}>
                <span className={cn("size-1.5 rounded-full", meta.dotClass)} />
                {meta.label} {statusCounts[status as DynamicChartPublishStatus]}
              </span>
            ))}
          </div>
        </div>
        <CollapsibleTrigger asChild>
          <Button variant="outline" size="sm" className="group">
            工具明细 <ChevronRight className="transition-transform group-data-[state=open]:rotate-90" />
          </Button>
        </CollapsibleTrigger>
      </div>
      <CollapsibleContent className="space-y-3">
        <div className="space-y-2 border-b pb-3">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-[180px] flex-1 sm:max-w-[260px]">
              <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                className="h-8 pl-8 text-xs"
                placeholder="搜索工具或数据源"
                value={q}
                onChange={(e) => {
                  setQ(e.target.value);
                  setPage(1);
                }}
              />
            </div>

            <Tabs
              value={statusFilter}
              onValueChange={(v) => {
                setStatusFilter(v as "all" | DynamicChartPublishStatus);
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
                {statusCounts.modified > 0 && (
                  <TabsTrigger value="modified" className="text-xs tabular-nums">
                    已修改 {statusCounts.modified}
                  </TabsTrigger>
                )}
                <TabsTrigger value="draft" className="text-xs tabular-nums">
                  未发布 {statusCounts.draft}
                </TabsTrigger>
              </TabsList>
            </Tabs>

            <div className="ml-auto flex items-center gap-2">
              <Select
                value={domainFilter}
                onValueChange={(v) => {
                  setDomainFilter(v);
                  setPage(1);
                }}
              >
                <SelectTrigger
                  aria-label="业务域筛选"
                  className="h-8 w-[132px] text-xs"
                >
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
            </div>
          </div>
        </div>

        {!visible.length ? (
          <div className="rounded-xl border border-dashed bg-card py-14 text-center text-muted-foreground">
            <ChartColumn className="mx-auto mb-3 size-6 opacity-60" />
            {scopedTools.length === 0 ? (
              <div className="space-y-3">
                <div>
                  暂无开启动态图表的 SQL 工具。请在「工具开发 → 返回配置」中打开「动态图表」开关。
                </div>
                <Button
                  size="xs"
                  onClick={() => dispatch({ type: "SET_PAGE", page: "tools" })}
                >
                  <Wrench />
                  前往工具开发
                </Button>
              </div>
            ) : (
              "没有匹配的动态图表工具，请调整筛选条件"
            )}
          </div>
        ) : (
          <ul className="divide-y rounded-xl border bg-card">
            {pageItems.map((t) => {
              const meta = DYNAMIC_STATUS_META[dynamicChartPublishStatus(t)];
              const conn = connectionMap.get(t.connectionId);
              const links = ws.endpoints.filter((ep) => ep.toolIds.includes(t.id) && !ws.charts?.some(c => c.toolId === t.id && ep.appIds.includes(c.id)));
              return (
                <li key={t.id} className="flex flex-wrap items-center gap-3 px-3 py-2">
                  <div className="min-w-0 flex-[1_1_14rem]">
                    <div className="truncate font-mono text-[13px] font-medium" title={t.name}>{t.outputConfig?.displayName} {t.name}</div>
                    <div className="truncate text-xs text-muted-foreground" title={t.description}>
                      {conn?.name ?? "未绑定数据源"} · {toolDomain(t.name)}
                    </div>
                  </div>
                  <Badge variant="outline" className={meta.badgeClass} title={meta.hint}>
                    {meta.label}
                  </Badge>
                  <div className="ml-auto flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="xs"
                      className="max-w-[120px] truncate px-1.5 text-muted-foreground"
                      onClick={() => jumpToEndpoint(t)}
                    >
                      {links.length ? `端点 ${links.length}` : "接入端点"}
                    </Button>
                    <Button
                      variant="secondary"
                      size="xs"
                      onClick={() => jumpToTool(t)}
                    >
                      配置工具
                      <ArrowUpRight />
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}

        {visible.length > PAGE_SIZE && (
          <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-3 text-xs">
            <div className="text-muted-foreground tabular-nums">
              显示{" "}
              <strong className="font-medium text-foreground">
                {(safePage - 1) * PAGE_SIZE + 1}–
                {Math.min(visible.length, safePage * PAGE_SIZE)}
              </strong>{" "}
              / 共{" "}
              <strong className="font-medium text-foreground">
                {visible.length}
              </strong>{" "}
              项
            </div>
            <div className="flex flex-wrap items-center gap-1">
              <Button
                variant="outline"
                size="xs"
                disabled={safePage <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                <ChevronLeft />
                上一页
              </Button>
              {Array.from({ length: totalPages }, (_, i) => i + 1).map((n) => (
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
      </CollapsibleContent>
    </Collapsible>
  );
}
