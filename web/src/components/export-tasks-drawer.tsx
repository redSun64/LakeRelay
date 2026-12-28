import { useCallback, useEffect, useRef, useState } from "react";
import {
  Archive,
  ChevronDown,
  Download,
  FileUp,
  ListChecks,
  Loader2,
  RefreshCw,
  Table2,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  api,
  bundleDownloadUrl,
  type BundleExportJobItem,
  type ImportJobItem,
} from "@/lib/api";
import { useStudio } from "@/lib/store";

export type BackgroundTaskTab = "all" | "import" | "export";

export const OPEN_EXPORTS_EVENT = "lakerelay:open-exports";
export const REFRESH_EXPORTS_EVENT = "lakerelay:refresh-exports";

export function openBackgroundTasksDrawer(tab: BackgroundTaskTab = "all") {
  window.dispatchEvent(new CustomEvent(OPEN_EXPORTS_EVENT, { detail: { tab } }));
}

export function notifyBackgroundTasksChanged() {
  window.dispatchEvent(new CustomEvent(REFRESH_EXPORTS_EVENT));
}

// Backward-compatible aliases for existing call sites.
export function openExportTasksDrawer() {
  openBackgroundTasksDrawer("export");
}

export function notifyExportTasksChanged() {
  notifyBackgroundTasksChanged();
}

function fmtBytes(n: number): string {
  if (!n || n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function importStageMeta(j: ImportJobItem): { label: string; pct: number } {
  switch (j.stage) {
    case "queued":
      return { label: "排队等待中", pct: 8 };
    case "parsing":
      return { label: "解析文件", pct: 25 };
    case "validating":
      return { label: "校验列类型", pct: 45 };
    case "staging":
      return { label: "写入暂存 Parquet", pct: 70 };
    case "publishing":
      return { label: "发布 DuckLake 快照", pct: 90 };
    case "completed":
      return { label: "已完成", pct: 100 };
    case "canceled":
      return { label: "已取消", pct: 0 };
    case "failed":
      return { label: "失败", pct: 0 };
    default:
      return { label: j.status === "running" ? "处理中" : j.stage || "等待中", pct: 20 };
  }
}

function importModeLabel(mode?: string): string {
  if (mode === "append") return "追加";
  if (mode === "replace") return "覆盖";
  if (mode === "new") return "新建";
  return "";
}

type UnifiedTask =
  | { kind: "import"; sortAt: string; item: ImportJobItem }
  | { kind: "export"; sortAt: string; item: BundleExportJobItem };

export function BackgroundTasksDrawer() {
  const { workspace, dispatch, production, refreshWorkspace } = useStudio();
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<BackgroundTaskTab>("all");
  const [imports, setImports] = useState<ImportJobItem[]>([]);
  const [exports, setExports] = useState<BundleExportJobItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [expandedErrs, setExpandedErrs] = useState<Record<string, boolean>>({});
  const activeImportIdsRef = useRef<Set<string>>(new Set());

  const loadTasks = useCallback(async () => {
    if (!production) return;
    try {
      const res = await api.listBackgroundTasks(workspace.id);
      const nextImports = res.imports || [];
      const nextExports = res.exports || [];
      setImports(nextImports);
      setExports(nextExports);

      // Detect imports that just finished in the background.
      const prevActive = activeImportIdsRef.current;
      const nextActive = new Set<string>();
      const justCompleted: ImportJobItem[] = [];
      for (const j of nextImports) {
        if (j.status === "queued" || j.status === "running") {
          nextActive.add(j.id);
        } else if (prevActive.has(j.id) && j.status === "completed") {
          justCompleted.push(j);
        }
      }
      activeImportIdsRef.current = nextActive;
      if (justCompleted.length > 0) {
        void refreshWorkspace(workspace.id);
        for (const j of justCompleted) {
          toast.success(`已导入 ${j.table}${j.rowCount ? `（${j.rowCount.toLocaleString()} 行）` : ""}`, {
            action: j.assetId
              ? {
                  label: "查看表",
                  onClick: () => {
                    setOpen(false);
                    dispatch({ type: "SET_PAGE", page: "catalog", focus: j.assetId });
                  },
                }
              : undefined,
          });
        }
      }
    } catch {
      // keep previous list on transient error
    }
  }, [production, workspace.id, refreshWorkspace, dispatch]);

  useEffect(() => {
    if (!production) return;
    activeImportIdsRef.current = new Set();
    void loadTasks();
  }, [production, loadTasks]);

  useEffect(() => {
    const onOpen = (ev: Event) => {
      const detail = (ev as CustomEvent<{ tab?: BackgroundTaskTab }>).detail;
      if (detail?.tab) setTab(detail.tab);
      setOpen(true);
      void loadTasks();
    };
    const onRefresh = () => {
      void loadTasks();
    };
    window.addEventListener(OPEN_EXPORTS_EVENT, onOpen);
    window.addEventListener(REFRESH_EXPORTS_EVENT, onRefresh);
    return () => {
      window.removeEventListener(OPEN_EXPORTS_EVENT, onOpen);
      window.removeEventListener(REFRESH_EXPORTS_EVENT, onRefresh);
    };
  }, [loadTasks]);

  const activeImports = imports.filter((j) => j.status === "queued" || j.status === "running").length;
  const activeExports = exports.filter((j) => j.status === "queued" || j.status === "running").length;
  const activeCount = activeImports + activeExports;

  useEffect(() => {
    if (!production || (!open && activeCount === 0)) return;
    const timer = window.setInterval(() => void loadTasks(), activeCount > 0 ? 1000 : 4000);
    return () => window.clearInterval(timer);
  }, [production, open, activeCount, loadTasks]);

  if (!production) return null;

  const merged: UnifiedTask[] = [
    ...imports.map((item) => ({ kind: "import" as const, sortAt: item.createdAt || "", item })),
    ...exports.map((item) => ({ kind: "export" as const, sortAt: item.createdAt || "", item })),
  ].sort((a, b) => b.sortAt.localeCompare(a.sortAt));

  const visible =
    tab === "all" ? merged : merged.filter((entry) => entry.kind === tab);

  return (
    <>
      <Button
        variant={activeCount > 0 ? "default" : "outline"}
        size="sm"
        className="h-7 gap-1.5 text-[12.5px] tabular-nums"
        onClick={() => {
          setOpen(true);
          void loadTasks();
        }}
        title="查看后台导入与导出任务"
      >
        {activeCount > 0 ? (
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
        ) : (
          <ListChecks className="h-3.5 w-3.5" />
        )}
        <span className="hidden sm:inline">后台任务</span>
        {activeCount > 0 && (
          <span className="rounded bg-background/20 px-1 font-mono text-3xs tabular-nums">
            {activeCount}
          </span>
        )}
      </Button>

      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="flex w-full flex-col p-0 sm:max-w-lg">
          <SheetHeader className="border-b px-6 py-4">
            <SheetTitle className="flex items-center gap-2">
              <ListChecks className="h-4 w-4" />
              后台任务
              <Badge variant={activeCount > 0 ? "default" : "secondary"} className="tabular-nums">
                {activeCount > 0 ? `${activeCount} 进行中` : `${merged.length} 条记录`}
              </Badge>
            </SheetTitle>
            <SheetDescription>
              统一追踪文件导入与数据导出任务（记录保留 24 小时），切换页面不影响后台执行。
            </SheetDescription>
          </SheetHeader>

          <div className="flex items-center justify-between gap-2 border-b px-6 py-2.5">
            <div className="flex items-center gap-1 rounded-md bg-muted/60 p-0.5 text-[12px]">
              {(
                [
                  ["all", "全部", merged.length],
                  ["import", "导入", imports.length],
                  ["export", "导出", exports.length],
                ] as const
              ).map(([k, label, count]) => (
                <button
                  key={k}
                  type="button"
                  onClick={() => setTab(k)}
                  className={`rounded px-2.5 py-1 transition-colors tabular-nums ${
                    tab === k
                      ? "bg-background font-medium text-foreground shadow-sm"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  {label} {count}
                </button>
              ))}
            </div>
            <Button
              size="xs"
              variant="ghost"
              disabled={loading}
              onClick={async () => {
                setLoading(true);
                await loadTasks();
                setLoading(false);
              }}
            >
              <RefreshCw className={loading ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} />
              刷新
            </Button>
          </div>

          <ScrollArea className="flex-1 px-6 py-4">
            {visible.length === 0 ? (
              <div className="rounded-lg border border-dashed p-8 text-center text-xs text-muted-foreground">
                暂无{tab === "import" ? "导入" : tab === "export" ? "导出" : "后台"}任务。
              </div>
            ) : (
              <div className="space-y-3">
                {visible.map((entry) => {
                  if (entry.kind === "import") {
                    const j = entry.item;
                    const meta = importStageMeta(j);
                    const isActive = j.status === "queued" || j.status === "running";
                    const modeText = importModeLabel(j.mode);
                    const expanded = !!expandedErrs[j.id];
                    return (
                      <div key={`imp-${j.id}`} className="space-y-2 rounded-lg border bg-card p-3.5 text-[12px]">
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0 space-y-1">
                            <div className="flex items-center gap-1.5">
                              <FileUp className="h-3.5 w-3.5 shrink-0 text-teal-600" />
                              <span className="truncate font-mono font-medium" title={j.table}>
                                {j.table || j.fileName}
                              </span>
                            </div>
                            <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground">
                              <Badge
                                variant={
                                  j.status === "completed"
                                    ? "default"
                                    : j.status === "failed"
                                      ? "destructive"
                                      : "outline"
                                }
                              >
                                {isActive ? meta.label : j.status === "completed" ? "已完成" : j.status === "canceled" ? "已取消" : "失败"}
                              </Badge>
                              <span>导入{modeText ? ` · ${modeText}` : ""}</span>
                              {j.rowCount && j.rowCount > 0 ? (
                                <span className="tabular-nums">{j.rowCount.toLocaleString()} 行</span>
                              ) : null}
                              {j.sizeBytes && j.sizeBytes > 0 ? (
                                <span className="tabular-nums">{fmtBytes(j.sizeBytes)}</span>
                              ) : null}
                              {j.version ? (
                                <span className="font-mono">v{j.version}</span>
                              ) : null}
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-1">
                            {j.status === "completed" && j.assetId && (
                              <Button
                                size="xs"
                                variant="outline"
                                onClick={() => {
                                  setOpen(false);
                                  dispatch({ type: "SET_PAGE", page: "catalog", focus: j.assetId });
                                }}
                              >
                                去数据目录
                              </Button>
                            )}
                            {j.status === "failed" && (
                              <Button
                                size="xs"
                                variant="outline"
                                onClick={() => {
                                  setOpen(false);
                                  dispatch({ type: "SET_PAGE", page: "import" });
                                }}
                              >
                                去导入页
                              </Button>
                            )}
                            <Button
                              size="icon-xs"
                              variant="ghost"
                              disabled={isActive && !j.canCancel}
                              title={
                                isActive
                                  ? j.canCancel
                                    ? "取消导入"
                                    : "正在提交快照，暂不支持取消"
                                  : "移除记录"
                              }
                              onClick={async () => {
                                try {
                                  await api.deleteImport(workspace.id, j.id);
                                  await loadTasks();
                                } catch (e) {
                                  toast.error(e instanceof Error ? e.message : "操作失败");
                                }
                              }}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
                        </div>

                        {isActive && (
                          <div className="space-y-1">
                            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                              <div
                                className="h-full bg-teal-600 transition-all duration-300"
                                style={{ width: `${meta.pct}%` }}
                              />
                            </div>
                            <div className="text-[11px] text-muted-foreground">
                              {j.fileName && j.fileName !== j.table ? `${j.fileName} · ` : ""}
                              {meta.label}
                              {j.stage === "publishing" ? "（提交期间不可取消）" : ""}
                            </div>
                          </div>
                        )}

                        {j.error && (
                          <div className="space-y-1">
                            <button
                              type="button"
                              onClick={() => setExpandedErrs((prev) => ({ ...prev, [j.id]: !prev[j.id] }))}
                              className="flex items-center gap-1 text-[11.5px] text-destructive"
                            >
                              <ChevronDown
                                className={`h-3 w-3 transition-transform ${expanded ? "" : "-rotate-90"}`}
                              />
                              <span className={expanded ? "" : "line-clamp-1"}>{j.error}</span>
                            </button>
                            {expanded && (
                              <div className="rounded bg-destructive/10 px-2.5 py-2 font-mono text-[11px] text-destructive whitespace-pre-wrap break-all">
                                {j.error}
                              </div>
                            )}
                          </div>
                        )}
                      </div>
                    );
                  }

                  const j = entry.item;
                  const pct =
                    j.status === "completed"
                      ? 100
                      : j.itemsTotal > 0
                        ? Math.min(100, Math.round((j.itemsDone / j.itemsTotal) * 100))
                        : 0;
                  const isZip = j.format === "zip";
                  return (
                    <div key={`exp-${j.id}`} className="space-y-2 rounded-lg border bg-card p-3.5 text-[12px]">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0 space-y-1">
                          <div className="flex items-center gap-1.5">
                            {isZip ? (
                              <Archive className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                            ) : (
                              <Table2 className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                            )}
                            <span className="truncate font-mono font-medium" title={j.fileName}>
                              {j.fileName}
                            </span>
                          </div>
                          <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground">
                            <Badge
                              variant={
                                j.status === "completed"
                                  ? "default"
                                  : j.status === "failed"
                                    ? "destructive"
                                    : "outline"
                              }
                            >
                              {j.status === "completed"
                                ? "已完成"
                                : j.status === "queued"
                                  ? "排队中"
                                  : j.status === "running"
                                    ? "导出中"
                                    : j.status === "canceled"
                                      ? "已取消"
                                      : "失败"}
                            </Badge>
                            <span>导出</span>
                            <span className="uppercase">{j.format}</span>
                            {j.bytesWritten > 0 && (
                              <span className="tabular-nums">{fmtBytes(j.bytesWritten)}</span>
                            )}
                          </div>
                        </div>

                        <div className="flex shrink-0 items-center gap-1">
                          {j.status === "completed" && (
                            <Button asChild size="xs" variant="outline">
                              <a href={bundleDownloadUrl(workspace.id, j.id)} download={j.fileName}>
                                <Download className="h-3 w-3" />
                                下载
                              </a>
                            </Button>
                          )}
                          <Button
                            size="icon-xs"
                            variant="ghost"
                            title={j.status === "running" || j.status === "queued" ? "取消导出" : "删除"}
                            onClick={async () => {
                              await api.deleteBundleExport(workspace.id, j.id);
                              await loadTasks();
                            }}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </Button>
                        </div>
                      </div>

                      {(j.status === "running" || j.status === "queued") && (
                        <div className="space-y-1">
                          <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                            <div
                              className="h-full bg-primary transition-all"
                              style={{ width: `${Math.max(pct, j.status === "running" ? 12 : 4)}%` }}
                            />
                          </div>
                          <div className="text-[11px] text-muted-foreground tabular-nums">
                            {j.status === "queued" ? "排队等待中 · " : ""}
                            {j.currentItem ? `${j.currentItem} · ` : ""}
                            {j.itemsDone}/{j.itemsTotal}
                          </div>
                        </div>
                      )}

                      {j.error && <div className="text-[11.5px] text-destructive">{j.error}</div>}
                    </div>
                  );
                })}
              </div>
            )}
          </ScrollArea>
        </SheetContent>
      </Sheet>
    </>
  );
}

// Backward-compatible component alias.
export const ExportTasksDrawer = BackgroundTasksDrawer;
