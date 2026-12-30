import { Bot, CheckCircle2, ShieldAlert, XCircle, Check, ArrowLeft } from "lucide-react";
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
import { formatTimestamp } from "@/lib/schedule";
import { useStudio } from "@/lib/store";

const RISK_META = {
  low: {
    label: "低风险",
    cls: "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300 text-3xs",
  },
  medium: {
    label: "中风险",
    cls: "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300 text-3xs",
  },
  high: {
    label: "高风险",
    cls: "border-destructive/30 bg-destructive/10 text-destructive text-3xs",
  },
} as const;

export function ChangeRequestsDrawer() {
  const { state, workspace, dispatch, production } = useStudio();
  const targetId = state.changeDrawerTargetId;
  const targetCr = targetId
    ? workspace.changeRequests.find((c) => c.id === targetId)
    : undefined;
  const pending = workspace.changeRequests.filter((c) => c.status === "pending");
  const history = workspace.changeRequests.filter((c) => c.status !== "pending");
  const visiblePending = targetId
    ? targetCr && targetCr.status === "pending"
      ? [targetCr]
      : []
    : pending;
  const visibleHistory = targetId ? [] : history;

  const handleDecision = (id: string, decision: "approved" | "rejected", title: string) => {
    dispatch({ type: "REVIEW_CHANGE_REQUEST", id, decision });
    if (!production) {
      if (decision === "approved") {
        toast.success(`已批准并应用：${title}`);
      } else {
        toast.info(`已驳回：${title}`);
      }
    }
  };

  return (
    <Sheet
      open={state.changeDrawerOpen}
      onOpenChange={(open) => dispatch({ type: "SET_CHANGE_DRAWER", open })}
    >
      <SheetContent className="w-full sm:max-w-2xl flex flex-col p-0">
        <SheetHeader className="border-b px-6 py-4 pr-12">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <SheetTitle className="flex items-center gap-2">
              <Bot className="h-4 w-4" />
              {targetId ? "单条变更审核" : "Agent 变更审核队列"}
              {!targetId && (
                <Badge variant={pending.length ? "default" : "secondary"} className="tabular-nums">
                  {pending.length} 待审
                </Badge>
              )}
            </SheetTitle>
            {targetId && (
              <Button
                size="xs"
                variant="outline"
                onClick={() => dispatch({ type: "SET_CHANGE_DRAWER", open: true, targetId: null })}
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                查看全部 ({pending.length})
              </Button>
            )}
          </div>
          <SheetDescription>
            {targetId
              ? "核对 Diff、Dry-run 校验与预检结论后决定批准或驳回。"
              : "Control MCP 提交的草稿经 Diff、Dry-run 校验与人工确认后应用。"}
          </SheetDescription>
        </SheetHeader>
        <ScrollArea className="flex-1 px-6 py-4">
          <div className="space-y-4">
            {targetId && !targetCr && (
              <div className="rounded-lg border border-dashed p-6 text-center space-y-3">
                <div className="text-xs text-muted-foreground">
                  该变更记录已不存在或已被移除，无法继续审核。
                </div>
                <Button
                  size="xs"
                  variant="outline"
                  onClick={() => dispatch({ type: "SET_CHANGE_DRAWER", open: true, targetId: null })}
                >
                  查看全部队列 ({pending.length})
                </Button>
              </div>
            )}

            {targetId && targetCr && targetCr.status !== "pending" && (
              <div className="rounded-lg border bg-card p-4 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Badge variant="outline" className="font-mono text-3xs">
                      {targetCr.targetType}
                    </Badge>
                    <Badge variant={targetCr.status === "approved" ? "secondary" : "outline"}>
                      {targetCr.status === "approved" ? "已批准" : "已驳回"}
                    </Badge>
                    <span className="font-mono text-3xs text-muted-foreground">
                      {targetCr.agentName} · {formatTimestamp(targetCr.createdAt)}
                    </span>
                  </div>
                  <Button
                    size="xs"
                    variant="outline"
                    onClick={() => dispatch({ type: "SET_CHANGE_DRAWER", open: true, targetId: null })}
                  >
                    查看全部队列
                  </Button>
                </div>
                <h3 className="text-sm font-semibold">{targetCr.title}</h3>
                {targetCr.summary && (
                  <p className="text-xs text-muted-foreground leading-relaxed">{targetCr.summary}</p>
                )}
              </div>
            )}

            {!targetId && pending.length === 0 && (
              <div className="rounded-lg border border-dashed p-8 text-center text-xs text-muted-foreground">
                {production
                  ? "当前没有待审核的 Agent 变更。可前往「AI 协同」页提交 Agent 草稿，或通过 Control MCP 提交变更申请。"
                  : "当前没有待审核的 Agent 变更。可前往「AI 协同」页点击「演练 Agent 流程」生成一条示例变更。"}
              </div>
            )}
            {visiblePending.map((cr) => {
              const risk = RISK_META[cr.risk] ?? RISK_META.medium;
              return (
                <div key={cr.id} className="rounded-lg border bg-card p-4 space-y-3">
                  <div className="flex items-start justify-between gap-3">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="outline" className="font-mono text-3xs">{cr.targetType}</Badge>
                        <Badge variant="outline" className={risk.cls}>
                          {risk.label}
                        </Badge>
                        <span className="font-mono text-3xs text-muted-foreground">
                          {cr.agentName} · {formatTimestamp(cr.createdAt)}
                        </span>
                      </div>
                      <h3 className="text-sm font-semibold">{cr.title}</h3>
                      <p className="text-xs text-muted-foreground leading-relaxed">{cr.summary}</p>
                    </div>
                  </div>

                  {cr.dryRunReport.length > 0 && (
                    <div className="grid gap-2 sm:grid-cols-3">
                      {cr.dryRunReport.map((item) => (
                        <div key={item.label} className="rounded-md border bg-muted/40 px-2.5 py-2">
                          <div className="text-3xs text-muted-foreground">{item.label}</div>
                          <div className="font-mono text-xs font-medium tabular-nums">{item.value}</div>
                        </div>
                      ))}
                    </div>
                  )}

                  {cr.validationNotes.length > 0 && (
                    <div className="space-y-1">
                      <div className="text-3xs font-medium text-muted-foreground">预检结果</div>
                      <div className="flex flex-wrap gap-x-4 gap-y-1">
                        {cr.validationNotes.map((n) => (
                          <span key={n} className="inline-flex items-center gap-1 text-2xs text-foreground">
                            {cr.validationPassed ? (
                              <CheckCircle2 className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                            ) : (
                              <ShieldAlert className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                            )}
                            {n}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}

                  <div className="grid gap-2 sm:grid-cols-2">
                    <div className="rounded-md border bg-muted/30 p-2.5">
                      <div className="mb-1 font-mono text-3xs text-muted-foreground">- 变更前</div>
                      <pre className="overflow-x-auto font-mono text-3xs leading-relaxed text-muted-foreground">{cr.yamlBefore}</pre>
                    </div>
                    <div className="rounded-md border border-emerald-500/25 bg-emerald-500/5 p-2.5">
                      <div className="mb-1 font-mono text-3xs text-emerald-700 dark:text-emerald-300">+ 变更后</div>
                      <pre className="overflow-x-auto font-mono text-3xs leading-relaxed text-foreground">{cr.yamlAfter}</pre>
                    </div>
                  </div>

                  <div className="flex items-center justify-end gap-2 pt-1">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => handleDecision(cr.id, "rejected", cr.title)}
                    >
                      <XCircle className="mr-1.5 h-3.5 w-3.5" />
                      驳回
                    </Button>
                    <Button
                      size="sm"
                      onClick={() => handleDecision(cr.id, "approved", cr.title)}
                    >
                      <Check className="mr-1.5 h-3.5 w-3.5" />
                      批准并应用草稿
                    </Button>
                  </div>
                </div>
              );
            })}

            {visibleHistory.length > 0 && (
              <div className="space-y-2 pt-2">
                <div className="text-2xs font-medium text-muted-foreground">已处理记录</div>
                {visibleHistory.map((cr) => (
                  <div key={cr.id} className="flex items-center justify-between gap-2 rounded-md border px-3 py-2 text-xs">
                    <div className="min-w-0 space-y-0.5">
                      <div className="truncate font-medium">{cr.title}</div>
                      <div className="font-mono text-3xs text-muted-foreground">
                        {cr.agentName} · {formatTimestamp(cr.createdAt)}
                      </div>
                    </div>
                    <Badge variant={cr.status === "approved" ? "secondary" : "outline"} className="shrink-0">
                      {cr.status === "approved" ? "已批准" : "已驳回"}
                    </Badge>
                  </div>
                ))}
              </div>
            )}
          </div>
        </ScrollArea>
      </SheetContent>
    </Sheet>
  );
}
