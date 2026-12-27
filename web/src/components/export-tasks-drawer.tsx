import { useCallback, useEffect, useState } from "react";
import { Archive, Download, Loader2, RefreshCw, Table2, Trash2 } from "lucide-react";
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
import { api, bundleDownloadUrl, type BundleExportJobItem } from "@/lib/api";
import { useStudio } from "@/lib/store";

export const OPEN_EXPORTS_EVENT = "lakerelay:open-exports";
export const REFRESH_EXPORTS_EVENT = "lakerelay:refresh-exports";

export function openExportTasksDrawer() {
  window.dispatchEvent(new CustomEvent(OPEN_EXPORTS_EVENT));
}

export function notifyExportTasksChanged() {
  window.dispatchEvent(new CustomEvent(REFRESH_EXPORTS_EVENT));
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

export function ExportTasksDrawer() {
  const { workspace, dispatch, production } = useStudio();
  const [open, setOpen] = useState(false);
  const [jobs, setJobs] = useState<BundleExportJobItem[]>([]);
  const [loading, setLoading] = useState(false);

  const loadExports = useCallback(async () => {
    if (!production) return;
    try {
      const res = await api.listBundleExports(workspace.id);
      setJobs(res.exports || []);
    } catch {
      // keep previous list on transient error
    }
  }, [production, workspace.id]);

  useEffect(() => {
    if (!production) return;
    void loadExports();
  }, [production, loadExports]);

  useEffect(() => {
    const onOpen = () => {
      setOpen(true);
      void loadExports();
    };
    const onRefresh = () => {
      void loadExports();
    };
    window.addEventListener(OPEN_EXPORTS_EVENT, onOpen);
    window.addEventListener(REFRESH_EXPORTS_EVENT, onRefresh);
    return () => {
      window.removeEventListener(OPEN_EXPORTS_EVENT, onOpen);
      window.removeEventListener(REFRESH_EXPORTS_EVENT, onRefresh);
    };
  }, [loadExports]);

  const activeCount = jobs.filter((j) => j.status === "queued" || j.status === "running").length;

  useEffect(() => {
    if (!production || (!open && activeCount === 0)) return;
    const timer = window.setInterval(() => void loadExports(), activeCount > 0 ? 1200 : 4000);
    return () => window.clearInterval(timer);
  }, [production, open, activeCount, loadExports]);

  if (!production) return null;

  return (
    <>
      <Button
        variant={activeCount > 0 ? "default" : "outline"}
        size="sm"
        className="h-7 gap-1.5 text-[12.5px] tabular-nums"
        onClick={() => {
          setOpen(true);
          void loadExports();
        }}
        title="查看后台导出任务（单表 CSV/Parquet 与迁移包）"
      >
        {activeCount > 0 ? (
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
        ) : (
          <Download className="h-3.5 w-3.5" />
        )}
        <span className="hidden sm:inline">导出任务</span>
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
              <Download className="h-4 w-4" />
              导出任务
              <Badge variant={activeCount > 0 ? "default" : "secondary"} className="tabular-nums">
                {activeCount > 0 ? `${activeCount} 进行中` : `${jobs.length} 条记录`}
              </Badge>
            </SheetTitle>
            <SheetDescription>
              单表 CSV / Parquet 与工作空间迁移包导出均在后台队列执行，文件保留 24 小时。
            </SheetDescription>
          </SheetHeader>

          <div className="flex items-center justify-between border-b px-6 py-2.5">
            <Button
              size="xs"
              variant="ghost"
              disabled={loading}
              onClick={async () => {
                setLoading(true);
                await loadExports();
                setLoading(false);
              }}
            >
              <RefreshCw className={loading ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} />
              刷新
            </Button>
            <Button
              size="xs"
              variant="outline"
              onClick={() => {
                setOpen(false);
                dispatch({ type: "SET_PAGE", page: "yaml" });
              }}
            >
              前往导入与导出
            </Button>
          </div>

          <ScrollArea className="flex-1 px-6 py-4">
            {jobs.length === 0 ? (
              <div className="rounded-lg border border-dashed p-8 text-center text-xs text-muted-foreground">
                暂无导出任务。可在「数据目录」导出单表，或在「工作空间设置 → 导入与导出」打包迁移包。
              </div>
            ) : (
              <div className="space-y-3">
                {jobs.map((j) => {
                  const pct =
                    j.status === "completed"
                      ? 100
                      : j.itemsTotal > 0
                        ? Math.min(100, Math.round((j.itemsDone / j.itemsTotal) * 100))
                        : 0;
                  const isZip = j.format === "zip";
                  return (
                    <div key={j.id} className="space-y-2 rounded-lg border bg-card p-3.5 text-[12px]">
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
                              await loadExports();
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
