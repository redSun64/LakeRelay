import { useEffect, useState } from "react";
import { ChevronDown, KeyRound, RefreshCw, ShieldAlert, ShieldCheck, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { askConfirm } from "@/components/confirm-dialog";
import { CopyButton } from "@/components/studio-bits";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import type { EndpointDef, TenantMapping, Workspace } from "@/types/studio";

export function tenantScope(workspace: Workspace, ep: EndpointDef) {
  const tools = workspace.tools.filter(
    (t) => ep.toolIds.includes(t.id) && t.sourceMode === "direct",
  );
  return workspace.connections
    .filter(
      (c) =>
        c.tenantPolicy?.enabled && (tools.some((t) => t.connectionId === c.id) || ep.prebuiltToolKeys.some(k=>k.startsWith(c.id+"::"))),
    )
    .map((c) => ({
      connection: c,
      names: [...tools.filter((t) => t.connectionId === c.id).map((t) => t.name), ...ep.prebuiltToolKeys.filter(k=>k.startsWith(c.id+"::")).map(k=>k.split("::")[1])],
    }));
}

export function mappingSummary(ep: EndpointDef) {
  const m = ep.tenantMapping;
  return m?.mode === "fixed"
    ? "固定租户 " + m.fixedTenant
    : (m?.tenantHeader || "X-Tenant-Id") + " · 签名验证";
}

export function EndpointIdentityPanel({
  ep,
  workspace,
  refresh,
}: {
  ep: EndpointDef;
  workspace: Workspace;
  refresh: (id: string) => Promise<unknown>;
}) {
  const scope = tenantScope(workspace, ep);
  const [busy, setBusy] = useState(false);
  const [secretBusy, setSecretBusy] = useState(false);
  const [manualOpen, setManualOpen] = useState(false);
  const [manualSecret, setManualSecret] = useState("");
  const [revealedSecret, setRevealedSecret] = useState("");
  const [feedback, report] = useState<{ ok: boolean; text: string }>();

  const initial = () => ({
    mode: ep.tenantMapping?.mode || "header",
    tenantHeader: ep.tenantMapping?.tenantHeader || "X-Tenant-Id",
    signatureHeader:
      ep.tenantMapping?.signatureHeader || "X-Identity-Assertion",
    fixedTenant: ep.tenantMapping?.fixedTenant || "",
  });
  const [form, setForm] = useState(initial);

  useEffect(() => {
    setForm({
      mode:
        ep.tenantMapping?.mode === "fixed" && ep.authMode === "token"
          ? "fixed"
          : "header",
      tenantHeader: ep.tenantMapping?.tenantHeader || "X-Tenant-Id",
      signatureHeader:
        ep.tenantMapping?.signatureHeader || "X-Identity-Assertion",
      fixedTenant: ep.tenantMapping?.fixedTenant || "",
    });
  }, [
    ep.id,
    ep.authMode,
    ep.tenantMapping?.mode,
    ep.tenantMapping?.tenantHeader,
    ep.tenantMapping?.signatureHeader,
    ep.tenantMapping?.fixedTenant,
  ]);

  const fixed = form.mode === "fixed";
  const mapping: TenantMapping = fixed
    ? { mode: "fixed", fixedTenant: form.fixedTenant.trim() }
    : {
        mode: "header",
        tenantHeader: form.tenantHeader.trim(),
        signatureHeader: form.signatureHeader.trim(),
      };

  const secretSource =
    ep.identitySecretSource || (ep.hasIdentitySecret ? "endpoint" : "");

  const hasCustomOrActive =
    scope.length > 0 ||
    Boolean(ep.hasIdentitySecret) ||
    Boolean(revealedSecret) ||
    form.mode === "fixed" ||
    form.tenantHeader !== "X-Tenant-Id" ||
    form.signatureHeader !== "X-Identity-Assertion";

  const [panelOpen, setPanelOpen] = useState(hasCustomOrActive);

  useEffect(() => {
    setPanelOpen(hasCustomOrActive);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ep.id]);

  useEffect(() => {
    if (feedback) setPanelOpen(true);
  }, [feedback]);

  function change(next: Partial<typeof form>) {
    setForm((prev) => ({ ...prev, ...next }));
    report(undefined);
  }

  async function runMapping(save: boolean) {
    setBusy(true);
    report(undefined);
    try {
      if (save) {
        await api.updateEndpoint(workspace.id, ep.id, {
          tenantMapping: mapping,
        });
        await refresh(workspace.id);
        toast.success("已保存租户映射草稿，发布后生效");
      } else {
        await api.checkMapping(workspace.id, ep.id, mapping);
        report({
          ok: true,
          text:
            scope.length > 0
              ? "配置和关联表检查通过。实际调用方的请求头需另行联调。"
              : "映射格式合法；当前端点尚未绑定启用行级隔离的直连数据源。",
        });
      }
    } catch (e) {
      report({ ok: false, text: e instanceof Error ? e.message : String(e) });
    } finally {
      setBusy(false);
    }
  }

  async function handleGenerateSecret() {
    if (ep.hasIdentitySecret) {
      const ok = await askConfirm({
        title: "轮换端点签名密钥",
        description:
          "生成新密钥后将立即生效，旧密钥签发的动态身份头会验证失败。确认继续并同步更新调用方配置？",
        confirmLabel: "生成新密钥",
        destructive: true,
      });
      if (!ok) return;
    }
    setSecretBusy(true);
    report(undefined);
    try {
      const res = await api.generateEndpointIdentitySecret(workspace.id, ep.id);
      setRevealedSecret(res.secret);
      setManualOpen(false);
      setManualSecret("");
      await refresh(workspace.id);
      toast.success("已生成新签名密钥，请立即复制并同步到调用方");
    } catch (e) {
      report({ ok: false, text: e instanceof Error ? e.message : String(e) });
    } finally {
      setSecretBusy(false);
    }
  }

  async function handleSaveManualSecret() {
    const trimmed = manualSecret.trim();
    const byteLen = new TextEncoder().encode(trimmed).length;
    if (byteLen < 32) {
      const msg = "签名密钥长度至少需要 32 字节（UTF-8）";
      report({ ok: false, text: msg });
      toast.error(msg);
      return;
    }
    if (ep.hasIdentitySecret) {
      const ok = await askConfirm({
        title: "覆盖端点签名密钥",
        description:
          "保存新密钥后将立即生效，旧密钥签发的动态身份头会验证失败。确认覆盖并同步更新调用方配置？",
        confirmLabel: "确认覆盖",
        destructive: true,
      });
      if (!ok) return;
    }
    setSecretBusy(true);
    report(undefined);
    try {
      await api.updateEndpoint(workspace.id, ep.id, { identitySecret: trimmed });
      setRevealedSecret("");
      setManualOpen(false);
      setManualSecret("");
      await refresh(workspace.id);
      toast.success("已加密保存端点签名密钥（立即生效）");
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      report({ ok: false, text: msg });
      toast.error(msg);
    } finally {
      setSecretBusy(false);
    }
  }

  async function handleClearSecret() {
    const ok = await askConfirm({
      title: "清除端点签名密钥",
      description:
        "清除后将回退到服务端环境变量 ADS_MCP_IDENTITY_SECRET（若未设置，动态签名请求将被拒绝）。确认清除？",
      confirmLabel: "清除",
      destructive: true,
    });
    if (!ok) return;
    setSecretBusy(true);
    report(undefined);
    try {
      await api.updateEndpoint(workspace.id, ep.id, { clearIdentitySecret: true });
      setRevealedSecret("");
      await refresh(workspace.id);
      toast.success("已清除端点签名密钥");
    } catch (e) {
      report({ ok: false, text: e instanceof Error ? e.message : String(e) });
    } finally {
      setSecretBusy(false);
    }
  }

  return (
    <Collapsible open={panelOpen} onOpenChange={setPanelOpen} className="rounded-xl border bg-card">
      <CollapsibleTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          className="flex h-auto w-full items-start justify-between gap-3 rounded-xl p-4 text-left"
        >
          <div className="min-w-0 flex-1 space-y-0.5">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="flex items-center gap-1.5 text-[14px] font-semibold">
                <ShieldCheck className="h-4 w-4 text-teal-600" />
                租户身份映射与签名密钥
              </h3>
              {scope.length > 0 ? (
                <Badge variant="secondary" className="tabular-nums">
                  已关联 {scope.length} 个隔离数据源
                </Badge>
              ) : (
                <Badge variant="outline" className="font-normal text-muted-foreground">
                  未启用行级隔离
                </Badge>
              )}
              {!panelOpen && hasCustomOrActive && (
                <Badge variant="outline" className="font-mono text-[11px] font-normal">
                  {mappingSummary(ep)}
                  {ep.hasIdentitySecret ? " · 已配密钥" : ""}
                </Badge>
              )}
            </div>
            <p className="text-[12px] font-normal whitespace-normal text-muted-foreground">
              {scope.length > 0
                ? `检测到 ${scope.reduce((n, s) => n + s.names.length, 0)} 个隔离工具；映射变更需重新发布后生效，签名密钥轮换立即生效。`
                : "当绑定的直连数据源开启行级隔离后自动生效；可按需展开预配置。"}
            </p>
          </div>
          <ChevronDown
            className={cn(
              "mt-0.5 h-4 w-4 shrink-0 text-muted-foreground transition-transform",
              panelOpen && "rotate-180",
            )}
          />
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="space-y-4 border-t p-4">

      <div className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label className="text-[12px]">身份来源</Label>
          <Select
            value={form.mode}
            onValueChange={(v) =>
              change({ mode: v === "fixed" ? "fixed" : "header" })
            }
          >
            <SelectTrigger className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="header">HTTP Header · 签名验证</SelectItem>
              <SelectItem value="fixed" disabled={ep.authMode !== "token"}>
                固定租户 · 需端点令牌
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      {fixed ? (
        <div className="space-y-2">
          <div className="max-w-sm space-y-1.5">
            <Label htmlFor={`fixedTenant-${ep.id}`} className="text-[12px]">
              固定租户 ID
            </Label>
            <Input
              id={`fixedTenant-${ep.id}`}
              className="font-mono"
              value={form.fixedTenant}
              onChange={(e) => change({ fixedTenant: e.target.value })}
              placeholder="如 1000"
            />
          </div>
          <div className="flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] text-amber-800 dark:text-amber-300">
            <ShieldAlert className="h-4 w-4 shrink-0" />
            所有持有此端点有效令牌的调用方都将访问该租户，请求头不能覆盖此值。
          </div>
        </div>
      ) : (
        <div className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor={`tenantHeader-${ep.id}`} className="text-[12px]">
                租户 ID 请求头
              </Label>
              <Input
                id={`tenantHeader-${ep.id}`}
                className="font-mono"
                value={form.tenantHeader}
                onChange={(e) => change({ tenantHeader: e.target.value })}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor={`signatureHeader-${ep.id}`} className="text-[12px]">
                签名请求头
              </Label>
              <Input
                id={`signatureHeader-${ep.id}`}
                className="font-mono"
                value={form.signatureHeader}
                onChange={(e) => change({ signatureHeader: e.target.value })}
              />
            </div>
          </div>

          {/* 端点级 HMAC-SHA256 签名密钥 */}
          <div className="space-y-3 rounded-lg border bg-muted/15 p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <KeyRound className="h-3.5 w-3.5 text-muted-foreground" />
                <span className="text-[13px] font-medium">端点签名密钥（HMAC-SHA256）</span>
                {secretSource === "endpoint" ? (
                  <Badge variant="secondary" className="bg-emerald-500/12 text-emerald-700 dark:text-emerald-300">
                    已配置端点密钥
                  </Badge>
                ) : secretSource === "env" ? (
                  <Badge variant="outline">使用全局环境变量</Badge>
                ) : (
                  <Badge variant="destructive">未配置密钥</Badge>
                )}
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                <Button
                  size="xs"
                  variant={ep.hasIdentitySecret ? "outline" : "default"}
                  disabled={secretBusy}
                  onClick={handleGenerateSecret}
                >
                  <RefreshCw className="h-3 w-3" />
                  {ep.hasIdentitySecret ? "轮换密钥" : "一键生成"}
                </Button>
                <Button
                  size="xs"
                  variant="outline"
                  disabled={secretBusy}
                  onClick={() => {
                    setManualOpen((v) => {
                      if (v) setManualSecret("");
                      return !v;
                    });
                  }}
                >
                  {manualOpen ? "取消手动填写" : "手动填写"}
                </Button>
                {ep.hasIdentitySecret && (
                  <Button
                    size="xs"
                    variant="ghost"
                    disabled={secretBusy}
                    onClick={handleClearSecret}
                    title="清除端点密钥"
                  >
                    <Trash2 className="h-3 w-3" />
                    清除
                  </Button>
                )}
              </div>
            </div>

            <p className="text-[12px] leading-5 text-muted-foreground">
              密钥使用 AES-256-GCM 加密存库且不回显，保存后立即生效。在调用方的动态身份请求头配置中填写完全一致的签名密钥即可；未配置时回退环境变量{" "}
              <code className="font-mono text-foreground/80">ADS_MCP_IDENTITY_SECRET</code>。
            </p>

            {manualOpen && (
              <div className="flex flex-wrap items-center gap-2">
                <Input
                  type="password"
                  autoComplete="new-password"
                  className="min-w-0 flex-1 font-mono sm:min-w-60"
                  placeholder="输入至少 32 字节的签名密钥（与调用方保持一致）"
                  value={manualSecret}
                  onChange={(e) => setManualSecret(e.target.value)}
                />
                <Button
                  size="sm"
                  disabled={secretBusy}
                  onClick={handleSaveManualSecret}
                >
                  保存密钥
                </Button>
              </div>
            )}

            {revealedSecret && (
              <div className="space-y-2 rounded-lg border border-teal-600/35 bg-teal-600/6 p-3">
                <div className="flex flex-wrap items-center justify-between gap-2 text-[12px] font-medium">
                  <span>新签名密钥（仅显示一次，请立即复制到调用方）</span>
                  <div className="flex items-center gap-1.5">
                    <CopyButton text={revealedSecret} label="复制密钥" size="xs" />
                    <Button
                      size="xs"
                      variant="ghost"
                      onClick={() => setRevealedSecret("")}
                    >
                      隐藏
                    </Button>
                  </div>
                </div>
                <code className="block break-all rounded border bg-background/80 px-2.5 py-2 font-mono text-[12px]">
                  {revealedSecret}
                </code>
              </div>
            )}
          </div>
        </div>
      )}

      {scope.length > 0 && (
        <div className="overflow-hidden rounded-lg border divide-y">
          <div className="hidden grid-cols-2 gap-3 bg-muted/40 px-3.5 py-2 text-[12px] font-medium text-muted-foreground sm:grid">
            <span>隔离数据源 / 工具</span>
            <span>身份来源 → 默认租户字段</span>
          </div>
          {scope.map(({ connection: c, names }) => (
            <div
              key={c.id}
              className="grid grid-cols-1 items-center gap-2 px-3.5 py-2.5 text-[12.5px] sm:grid-cols-2 sm:gap-3"
            >
              <div className="min-w-0">
                <div className="truncate font-medium">{c.name}</div>
                <p className="break-all font-mono text-[11.5px] text-muted-foreground">
                  {names.join(", ")}
                </p>
              </div>
              <div className="break-all font-mono text-[11.5px]">
                {(fixed ? form.fixedTenant : form.tenantHeader) || "—"} →{" "}
                {c.tenantPolicy?.defaultColumn || "按表配置"}
                {!!c.tenantPolicy?.columnAliases?.length && (
                  <p className="text-muted-foreground">
                    别名 {c.tenantPolicy.columnAliases.join(", ")}
                  </p>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-3">
        <div className="min-w-0 flex-1 text-[12.5px]">
          {feedback && (
            <p
              role={feedback.ok ? "status" : "alert"}
              className={
                feedback.ok
                  ? "text-emerald-600 dark:text-emerald-400"
                  : "text-destructive"
              }
            >
              {feedback.text}
            </p>
          )}
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={() => runMapping(false)}
          >
            测试映射
          </Button>
          <Button size="sm" disabled={busy} onClick={() => runMapping(true)}>
            保存映射
          </Button>
        </div>
      </div>
      </CollapsibleContent>
    </Collapsible>
  );
}
