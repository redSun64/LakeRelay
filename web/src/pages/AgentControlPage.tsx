import { useState } from "react";
import {
  ArrowRight,
  Bot,
  CheckCircle2,
  ChevronDown,
  KeyRound,
  ListChecks,
  Play,
  Shield,
  Sparkles,
  Wrench,
} from "lucide-react";
import { toast } from "sonner";
import { askConfirm } from "@/components/confirm-dialog";
import { CopyButton, PageHeader } from "@/components/studio-bits";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import { formatTimestamp } from "@/lib/schedule";
import { useStudio } from "@/lib/store";
import { cn } from "@/lib/utils";
import type { AutonomyPolicy } from "@/types/studio";

const POLICIES: { id: AutonomyPolicy; title: string; desc: string; tag: string }[] = [
  {
    id: "review_required",
    title: "草稿待审（推荐默认）",
    desc: "Agent 可探源、建草稿与试跑，所有变更进入审核队列，人工确认后应用。",
    tag: "生产推荐",
  },
  {
    id: "safe_auto_apply",
    title: "受控自动应用",
    desc: "非破坏性草稿可自动应用，删表、重置位点与发布仍需人工审核。",
    tag: "内部高效",
  },
  {
    id: "sandbox_auto",
    title: "沙箱全托管",
    desc: "仅限测试或 PoC 空间，Agent 可直接完成全链路建管道与发布。",
    tag: "仅限沙箱",
  },
];

const MCP_TOOLS = [
  {
    group: "发现与引导",
    items: [
      "get_workspace_context",
      "get_guide",
      "list_connections",
      "discover_catalog",
      "describe_table",
      "sample_rows",
    ],
  },
  {
    group: "工作流与模型草稿",
    items: [
      "validate_workflow",
      "dry_run_workflow",
      "upsert_workflow_draft",
      "validate_model",
      "upsert_model_draft",
      "upsert_tool_draft",
    ],
  },
  {
    group: "变更与审计",
    items: [
      "submit_change_request",
      "get_change_diff",
      "list_change_requests",
      "list_audit_events",
      "list_runs",
      "get_run",
    ],
  },
];

const RISK_META = {
  low: {
    label: "低风险",
    cls: "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
  },
  medium: {
    label: "中风险",
    cls: "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300",
  },
  high: {
    label: "高风险",
    cls: "border-destructive/30 bg-destructive/10 text-destructive",
  },
} as const;

export function AgentControlPage() {
  const {
    workspace,
    dispatch,
    production,
    refreshWorkspace,
    issuedApiKey,
    clearIssuedApiKey,
  } = useStudio();
  const [keyLabel, setKeyLabel] = useState("agent-key");
  const [keyFormOpen, setKeyFormOpen] = useState(false);
  const [simRunning, setSimRunning] = useState(false);
  const [simSteps, setSimSteps] = useState<{ label: string; detail: string }[]>([]);
  const [jsonOpen, setJsonOpen] = useState(false);
  const [policyOpen, setPolicyOpen] = useState(false);
  const [toolsOpen, setToolsOpen] = useState(false);

  const pending = workspace.changeRequests.filter((c) => c.status === "pending");
  const historyCount = workspace.changeRequests.length - pending.length;
  const activePolicy =
    POLICIES.find((p) => p.id === workspace.autonomyPolicy) ?? POLICIES[0];
  const totalToolsCount = MCP_TOOLS.reduce((sum, g) => sum + g.items.length, 0);

  const origin =
    typeof window !== "undefined" ? window.location.origin : "http://127.0.0.1:8080";
  const controlEndpoint = `${origin}/control-mcp/${workspace.slug}`;
  const controlMcpJson = JSON.stringify(
    {
      mcpServers: {
        [`ads-control-${workspace.slug}`]: {
          url: controlEndpoint,
          headers: { Authorization: "Bearer <WORKSPACE_API_KEY>" },
        },
      },
    },
    null,
    2,
  );

  const openReviewQueue = (targetId?: string) =>
    dispatch({ type: "SET_CHANGE_DRAWER", open: true, targetId: targetId ?? null });

  const runSimulation = async () => {
    if (simRunning) return;
    if (production) {
      const name = `agent_demo_${Date.now().toString(36)}`;
      if (
        !(await askConfirm({
          title: "提交测试变更申请",
          description: `将向工作空间「${workspace.slug}」的真实审核队列提交 1 条测试变更申请：\n\n• 目标类型：工作流（workflow）\n• 名称：${name}\n• 内容：只读查询节点 SELECT 1 AS ok（未启用调度）\n• 影响：不会自动创建或发布，需人工审核批准`,
          confirmLabel: "确定提交",
        }))
      ) {
        return;
      }
      setSimRunning(true);
      setSimSteps([]);
      void (async () => {
        try {
          const workflow = {
            name,
            description: "Agent 通过 Control MCP 提交的只读查询工作流草稿",
            steps: [
              {
                id: "query-1",
                kind: "query",
                ref: "query",
                label: "只读校验查询",
                parents: [],
                sql: "SELECT 1 AS ok",
              },
            ],
            cron: "0 3 * * *",
            time: "03:00",
            timezone: "Asia/Shanghai",
            enabled: false,
            revision: 0,
          };
          setSimSteps([
            {
              label: "get_workspace_context",
              detail: `工作空间 ${workspace.slug} · 自主权=${workspace.autonomyPolicy}`,
            },
            {
              label: "validate_workflow",
              detail: "ads.io/v1 DAG、cron、时区与资源引用校验通过",
            },
            {
              label: "dry_run_workflow",
              detail: "Dry-run 通过：1 个只读查询节点",
            },
          ]);
          const cr = await api.createChangeRequest(workspace.id, {
            title: `新增工作流 ${name}（Control MCP 草稿）`,
            summary: "Agent 提交的只读查询工作流草稿，等待人工审核后才会应用。",
            agentName: "ads-copilot",
            targetType: "workflow",
            action: "create",
            risk: "low",
            proposed: workflow,
          });
          setSimSteps((prev) => [
            ...prev,
            {
              label: "upsert_workflow_draft",
              detail: `已写入待审变更 ${String(cr.id || "")}（未发布）`,
            },
          ]);
          await refreshWorkspace(workspace.id);
          toast.success("Agent 草稿已提交至审核队列，批准前不会发布");
        } catch (e) {
          toast.error(e instanceof Error ? e.message : String(e));
        } finally {
          setSimRunning(false);
        }
      })();
      return;
    }
    const script = [
      {
        label: "get_workspace_context",
        detail: `识别引擎 dialect=duckdb · 自主权=${workspace.autonomyPolicy}`,
      },
      {
        label: "discover_catalog(local_duckdb)",
        detail: "发现 4 张表：raw_orders, raw_customers, dim_stores, mart_daily_sales",
      },
      {
        label: "preview_sql",
        detail: "生成按大区统计高等级会员复购 SQL 并验证 28 ms 通过",
      },
      {
        label: "upsert_tool_draft(query_vip_repurchase_summary)",
        detail: "已写入声明式 YAML 草稿（0 语法/方言冲突）",
      },
      {
        label: "submit_change_request",
        detail: "已提交至变更审核队列，等待管理员确认！",
      },
    ];
    script.forEach((step, idx) => {
      setTimeout(() => {
        setSimSteps((prev) => [...prev, step]);
        if (idx === script.length - 1) {
          dispatch({
            type: "ADD_CHANGE_REQUEST",
            cr: {
              id: `cr-sim-${Date.now()}`,
              title: "新增工具 query_vip_repurchase_summary（演练生成）",
              summary:
                "Agent 自动探测 DuckDB 资产并生成带参数绑定的会员复购汇总工具草稿，试跑通过。",
              agentName: "ads-copilot-sim",
              targetType: "tool",
              action: "create",
              risk: "low",
              status: "pending",
              createdAt: "刚刚",
              validationPassed: true,
              validationNotes: [
                "DuckDB 方言校验通过",
                "只读 SELECT 且已绑定 :region 参数",
                "未修改现有线上 Endpoint",
              ],
              dryRunReport: [
                { label: "Dry-run 耗时", value: "28 ms" },
                { label: "预览行数", value: "3 行" },
                { label: "风险等级", value: "低" },
              ],
              yamlBefore: "# (新增资源)",
              yamlAfter: `kind: Tool\nmetadata:\n  name: query_vip_repurchase_summary\n  sourceMode: warehouse\nspec:\n  connection: local_duckdb\n  dialect: duckdb\n  parameters:\n    - name: region\n      type: string\n      default: "华东"`,
              applyKind: "add_simulated_tool",
            },
          });
          setSimRunning(false);
          toast.success("演练完成！Agent 已提交新变更至审核队列");
        }
      }, (idx + 1) * 520);
    });
  };

  return (
    <div className="space-y-5">
      <PageHeader
        title="AI 协同与 Control MCP"
        description="待审任务经统一审核队列确认后应用；UI 与 Agent 共享同一份 Spec 与校验引擎。"
        actions={
          pending.length > 0 ? (
            <>
              <Button size="sm" variant="outline" onClick={runSimulation} disabled={simRunning}>
                <Play className="h-3.5 w-3.5" />
                {simRunning ? "提交中…" : production ? "发送连通性测试" : "演练建草稿"}
              </Button>
              <Button size="sm" onClick={() => openReviewQueue()}>
                <ListChecks className="h-3.5 w-3.5" />
                打开审核队列
                <Badge
                  variant="secondary"
                  className="ml-0.5 h-4.5 bg-background/25 px-1.5 text-[11px] text-primary-foreground tabular-nums"
                >
                  {pending.length}
                </Badge>
              </Button>
            </>
          ) : (
            <Button
              size="sm"
              variant={production ? "outline" : "default"}
              onClick={runSimulation}
              disabled={simRunning}
            >
              <Play className="h-3.5 w-3.5" />
              {simRunning
                ? "提交中…"
                : production
                  ? "发送连通性测试申请"
                  : "演练 Agent 自动建草稿"}
            </Button>
          )
        }
      />

      {simSteps.length > 0 && (
        <section className="rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="flex items-center gap-1.5 text-[13px] font-semibold">
              <Sparkles className="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
              Control MCP 执行回执
            </h2>
            {!simRunning && (
              <Button size="xs" variant="outline" onClick={() => openReviewQueue()}>
                打开审核队列
              </Button>
            )}
          </div>
          <div className="space-y-1.5">
            {simSteps.map((s) => (
              <div key={s.label} className="flex items-start gap-2 text-[12px]">
                <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-500" />
                <div className="min-w-0">
                  <span className="font-mono font-medium">{s.label}</span>
                  <span className="ml-2 text-muted-foreground">{s.detail}</span>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* 1. Pending Tasks First */}
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
          <div className="flex items-center gap-2">
            <ListChecks className="h-4 w-4 text-muted-foreground" />
            <h2 className="text-[14px] font-semibold">待审核任务</h2>
            <Badge variant={pending.length ? "default" : "secondary"} className="tabular-nums">
              {pending.length}
            </Badge>
          </div>
          {historyCount > 0 && (
            <Button size="xs" variant="ghost" onClick={() => openReviewQueue()}>
              已处理 ({historyCount})
            </Button>
          )}
        </div>

        {pending.length === 0 ? (
          <div className="px-4 py-6 text-center text-[12.5px] text-muted-foreground">
            当前没有待审核的 Agent 变更；Control MCP 提交的草稿将显示在此队列。
          </div>
        ) : (
          <div className="divide-y">
            {pending.map((cr) => {
              const risk = RISK_META[cr.risk] ?? RISK_META.medium;
              return (
                <div
                  key={cr.id}
                  className="flex flex-col gap-2.5 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Badge variant="outline" className="font-mono text-[11px]">
                        {cr.targetType}
                      </Badge>
                      <Badge variant="outline" className={cn("text-[11px]", risk.cls)}>
                        {risk.label}
                      </Badge>
                      <span className="truncate font-mono text-[11.5px] text-muted-foreground tabular-nums">
                        {cr.agentName} · {formatTimestamp(cr.createdAt)}
                      </span>
                    </div>
                    <div className="text-[13.5px] font-medium text-foreground">{cr.title}</div>
                    {cr.summary && (
                      <p className="line-clamp-2 text-[12px] text-muted-foreground">{cr.summary}</p>
                    )}
                  </div>
                  <Button
                    size="xs"
                    variant="outline"
                    className="shrink-0 self-start sm:self-center"
                    onClick={() => openReviewQueue(cr.id)}
                  >
                    去审核
                    <ArrowRight className="h-3 w-3" />
                  </Button>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* 2. Control MCP Connection + API Key */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="flex min-w-0 flex-col justify-between gap-3 rounded-xl border bg-card p-4">
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="min-w-0">
                <h2 className="flex items-center gap-1.5 text-[14px] font-semibold">
                  <Bot className="h-4 w-4 text-muted-foreground" />
                  Control MCP 接入
                </h2>
                <p className="text-[12px] text-muted-foreground">
                  供 Claude Code / Codex / 内部助手接入，自动附带{" "}
                  <code className="font-mono text-foreground/80">get_guide</code> 引导
                </p>
              </div>
              <CopyButton text={controlMcpJson} label="复制 JSON" size="xs" />
            </div>

            <code className="block overflow-x-auto rounded-lg border bg-muted/30 px-3 py-2 font-mono text-[12px] whitespace-nowrap">
              {controlEndpoint}
            </code>
          </div>

          <Collapsible open={jsonOpen} onOpenChange={setJsonOpen} className="border-t pt-2.5">
            <CollapsibleTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="xs"
                className="w-full justify-between px-1.5 text-muted-foreground hover:text-foreground"
              >
                <span>{jsonOpen ? "收起客户端配置 JSON" : "展开客户端配置 JSON"}</span>
                <ChevronDown
                  className={cn("h-3.5 w-3.5 transition-transform", jsonOpen && "rotate-180")}
                />
              </Button>
            </CollapsibleTrigger>
            <CollapsibleContent className="pt-2">
              <pre className="overflow-x-auto rounded-lg border bg-muted/35 p-3 font-mono text-[11.5px] leading-relaxed">
                {controlMcpJson}
              </pre>
            </CollapsibleContent>
          </Collapsible>
        </section>

        <section className="min-w-0 space-y-3 rounded-xl border bg-card p-4">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0">
              <h2 className="flex items-center gap-1.5 text-[14px] font-semibold">
                <KeyRound className="h-4 w-4 text-muted-foreground" />
                Control API Key
              </h2>
              <p className="text-[12px] text-muted-foreground">
                与业务 Endpoint Token 隔离，不暴露源库密码
              </p>
            </div>
            <Button
              type="button"
              size="xs"
              variant={keyFormOpen ? "ghost" : "outline"}
              onClick={() => setKeyFormOpen((v) => !v)}
            >
              {keyFormOpen ? "收起" : "签发新 Key"}
            </Button>
          </div>

          {keyFormOpen && (
            <form
              className="flex flex-wrap items-center gap-2 border-t pt-3"
              onSubmit={(e) => {
                e.preventDefault();
                const label = keyLabel.trim() || "agent-key";
                dispatch({
                  type: "ISSUE_API_KEY",
                  label,
                  scopes: ["catalog:read", "pipeline:draft", "tool:draft", "dry_run"],
                });
                if (!production) toast.success(`已签发 Control Key：${label}`);
              }}
            >
              <Input
                value={keyLabel}
                onChange={(e) => setKeyLabel(e.target.value)}
                className="h-8 min-w-0 flex-1 text-[12.5px]"
                placeholder="Key 备注"
                aria-label="Key 备注"
              />
              <Button type="submit" size="sm" className="shrink-0">
                生成 Key
              </Button>
            </form>
          )}

          {issuedApiKey?.workspaceId === workspace.id && (
            <div className="space-y-2 rounded-lg border border-teal-600/35 bg-teal-600/6 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2 text-[12px] font-medium">
                <span>
                  新签发 Key · {issuedApiKey.label}（仅显示一次，请立即保存）
                </span>
                <div className="flex items-center gap-1.5">
                  <CopyButton text={issuedApiKey.token} label="复制 Key" size="xs" />
                  <Button type="button" size="xs" variant="ghost" onClick={clearIssuedApiKey}>
                    隐藏
                  </Button>
                </div>
              </div>
              <code className="block break-all rounded border bg-background/80 px-2.5 py-2 font-mono text-[12px]">
                {issuedApiKey.token}
              </code>
            </div>
          )}

          <div className="divide-y rounded-lg border">
            {workspace.apiKeys.length === 0 ? (
              <div className="p-4 text-center text-[12px] text-muted-foreground">
                暂无 Control API Key
              </div>
            ) : (
              workspace.apiKeys.map((k) => (
                <div
                  key={k.id}
                  className="flex items-center justify-between gap-2 px-3 py-2 text-[12px]"
                >
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className={k.revoked ? "line-through text-muted-foreground" : "font-medium"}>
                        {k.label}
                      </span>
                      <code className="font-mono text-[11px] text-muted-foreground">{k.prefix}</code>
                    </div>
                    <div className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">
                      {k.scopes.join(" · ")}
                    </div>
                  </div>
                  {k.revoked ? (
                    <Badge variant="outline" className="shrink-0 text-[11px]">
                      已撤销
                    </Badge>
                  ) : (
                    <Button
                      variant="ghost"
                      size="xs"
                      className="shrink-0 text-muted-foreground hover:text-destructive"
                      onClick={() => dispatch({ type: "REVOKE_API_KEY", keyId: k.id })}
                    >
                      撤销
                    </Button>
                  )}
                </div>
              ))
            )}
          </div>
        </section>
      </div>

      {/* 3. Autonomy Policy (Expandable on demand) */}
      <Collapsible open={policyOpen} onOpenChange={setPolicyOpen} className="rounded-xl border bg-card">
        <CollapsibleTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            className="flex h-auto w-full items-center justify-between gap-3 rounded-xl px-4 py-3 text-left"
          >
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <Shield className="h-4 w-4 shrink-0 text-muted-foreground" />
              <span className="text-[13.5px] font-semibold">自主权策略</span>
              <Badge variant="secondary" className="font-normal">
                {activePolicy.title}
              </Badge>
              <Badge variant="outline" className="text-[11px] font-normal">
                {activePolicy.tag}
              </Badge>
            </div>
            <ChevronDown
              className={cn(
                "h-4 w-4 shrink-0 text-muted-foreground transition-transform",
                policyOpen && "rotate-180",
              )}
            />
          </Button>
        </CollapsibleTrigger>
        <CollapsibleContent className="border-t p-4">
          <div className="grid gap-2.5 md:grid-cols-3">
            {POLICIES.map((p) => {
              const active = workspace.autonomyPolicy === p.id;
              return (
                <Button
                  key={p.id}
                  type="button"
                  variant="surface"
                  size="fit"
                  onClick={() => {
                    dispatch({ type: "SET_AUTONOMY_POLICY", policy: p.id });
                    if (!production) toast.success(`自主权策略已切换为：${p.title}`);
                  }}
                  className={cn(
                    "flex-col items-stretch rounded-lg border p-3.5 text-left transition-colors",
                    active
                      ? "border-teal-600/40 bg-teal-600/8 hover:bg-teal-600/10"
                      : "hover:bg-muted/35",
                  )}
                >
                  <div className="flex w-full items-center justify-between gap-2">
                    <span className="text-[13px] font-semibold text-foreground">{p.title}</span>
                    <Badge variant={active ? "default" : "outline"} className="shrink-0 text-[11px]">
                      {active ? "当前" : p.tag}
                    </Badge>
                  </div>
                  <p className="mt-1.5 text-[12px] leading-relaxed text-muted-foreground">
                    {p.desc}
                  </p>
                </Button>
              );
            })}
          </div>
        </CollapsibleContent>
      </Collapsible>

      {/* 4. Tool Catalog (Expandable on demand) */}
      <Collapsible open={toolsOpen} onOpenChange={setToolsOpen} className="rounded-xl border bg-card">
        <CollapsibleTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            className="flex h-auto w-full items-center justify-between gap-3 rounded-xl px-4 py-3 text-left"
          >
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <Wrench className="h-4 w-4 shrink-0 text-muted-foreground" />
              <span className="text-[13.5px] font-semibold">Control MCP 工具面清单</span>
              <Badge variant="outline" className="font-normal tabular-nums">
                {totalToolsCount} 个工具 · {MCP_TOOLS.length} 组
              </Badge>
            </div>
            <ChevronDown
              className={cn(
                "h-4 w-4 shrink-0 text-muted-foreground transition-transform",
                toolsOpen && "rotate-180",
              )}
            />
          </Button>
        </CollapsibleTrigger>
        <CollapsibleContent className="border-t p-4">
          <div className="grid gap-3 md:grid-cols-3">
            {MCP_TOOLS.map((g) => (
              <div key={g.group} className="space-y-2 rounded-lg border p-3">
                <div className="text-[12px] font-semibold">{g.group}</div>
                <div className="flex flex-wrap gap-1.5">
                  {g.items.map((name) => (
                    <Badge key={name} variant="secondary" className="font-mono text-[11px] font-normal">
                      {name}
                    </Badge>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </CollapsibleContent>
      </Collapsible>
    </div>
  );
}
