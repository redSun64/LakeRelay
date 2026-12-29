import { useState } from "react";
import { ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogHeader,
  DialogContent,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@/components/ui/select";
import { api } from "@/lib/api";
import type { EndpointDef, Workspace, TenantMapping } from "@/types/studio";

export function tenantScope(workspace: Workspace, ep: EndpointDef) {
  const tools = workspace.tools.filter(
    (t) => ep.toolIds.includes(t.id) && t.sourceMode === "direct",
  );
  return workspace.connections
    .filter(
      (c) =>
        c.tenantPolicy?.enabled && tools.some((t) => t.connectionId === c.id),
    )
    .map((c) => ({
      connection: c,
      names: tools.filter((t) => t.connectionId === c.id).map((t) => t.name),
    }));
}

export function mappingSummary(ep: EndpointDef) {
  const m = ep.tenantMapping;
  return m?.mode === "fixed"
    ? "固定租户 " + m.fixedTenant
    : (m?.tenantHeader || "X-Tenant-Id") + " · 签名验证";
}

export function EndpointIdentity({
  ep,
  workspace,
  refresh,
}: {
  ep: EndpointDef;
  workspace: Workspace;
  refresh: (id: string) => Promise<unknown>;
}) {
  const scope = tenantScope(workspace, ep);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, report] = useState<{ ok: boolean; text: string }>();
  const initial = () => ({
    mode: ep.tenantMapping?.mode || "header",
    tenantHeader: ep.tenantMapping?.tenantHeader || "X-Tenant-Id",
    signatureHeader:
      ep.tenantMapping?.signatureHeader || "X-Identity-Assertion",
    fixedTenant: ep.tenantMapping?.fixedTenant || "",
  });
  const [form, setForm] = useState(initial);
  if (!scope.length) return null;
  const fixed = form.mode === "fixed";
  const mapping: TenantMapping = fixed
    ? { mode: "fixed", fixedTenant: form.fixedTenant.trim() }
    : {
        mode: "header",
        tenantHeader: form.tenantHeader.trim(),
        signatureHeader: form.signatureHeader.trim(),
      };
  function change(next: Partial<typeof form>) {
    setForm({ ...form, ...next });
    report(undefined);
  }
  async function run(save: boolean) {
    setBusy(true);
    report(undefined);
    try {
      if (save) {
        await api.updateEndpoint(workspace.id, ep.id, {
          tenantMapping: mapping,
        });
        await refresh(workspace.id);
        setOpen(false);
        toast.success("已保存租户映射草稿，发布后生效");
      } else {
        await api.checkMapping(workspace.id, ep.id, mapping);
        report({
          ok: true,
          text: "配置和关联表检查通过。实际调用方的请求头需另行联调。",
        });
      }
    } catch (e) {
      report({ ok: false, text: e instanceof Error ? e.message : String(e) });
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <Button
        variant="outline"
        size="sm"
        onClick={() => {
          setForm(initial());
          report(undefined);
          setOpen(true);
        }}
      >
        <ShieldCheck />
        租户身份映射 · {scope.length} 个数据源
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-2xl max-h-[92dvh] overflow-y-auto p-6 gap-5">
          <DialogHeader>
            <DialogTitle>租户身份映射</DialogTitle>
            <DialogDescription>
              {ep.name} · 检测到 {scope.length} 个隔离数据源，涉及{" "}
              {scope.reduce((n, s) => n + s.names.length, 0)}{" "}
              个工具。保存后需重新发布。
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label>身份来源</Label>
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
          {fixed ? (
            <div className="space-y-2">
              <Label htmlFor="fixedTenant">租户 ID</Label>
              <Input
                id="fixedTenant"
                className="font-mono"
                value={form.fixedTenant}
                onChange={(e) => change({ fixedTenant: e.target.value })}
              />
              <p className="text-xs text-amber-700 dark:text-amber-300">
                所有持有此端点有效令牌的调用方都将访问该租户。请求头不能覆盖此值。
              </p>
            </div>
          ) : (
            <div className="grid sm:grid-cols-2 gap-3">
              <div className="space-y-2">
                <Label htmlFor="tenantHeader">租户 ID 请求头</Label>
                <Input
                  id="tenantHeader"
                  className="font-mono"
                  value={form.tenantHeader}
                  onChange={(e) => change({ tenantHeader: e.target.value })}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="signatureHeader">签名请求头</Label>
                <Input
                  id="signatureHeader"
                  className="font-mono"
                  value={form.signatureHeader}
                  onChange={(e) => change({ signatureHeader: e.target.value })}
                />
              </div>
              <p className="sm:col-span-2 text-xs leading-5 text-muted-foreground">
                请与调用方的请求头名称保持一致。缺少租户 ID
                或签名无效时，隔离工具会拒绝查询。
              </p>
            </div>
          )}
          <div className="rounded-lg border divide-y overflow-hidden">
            <div className="grid grid-cols-2 gap-3 bg-muted/50 px-4 py-2 text-xs text-muted-foreground">
              <span>数据源 / 工具</span>
              <span>身份来源 → 默认租户字段</span>
            </div>
            {scope.map(({ connection: c, names }) => (
              <div
                key={c.id}
                className="grid grid-cols-2 items-center gap-3 px-4 py-3 text-sm break-words"
              >
                <div>
                  {c.name}
                  <p className="font-mono text-xs text-muted-foreground">
                    {names.join(", ")}
                  </p>
                </div>
                <div className="font-mono text-xs break-all">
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
          {feedback && (
            <p
              role="status"
              className={
                feedback.ok
                  ? "text-sm text-emerald-600"
                  : "text-sm text-destructive"
              }
            >
              {feedback.text}
            </p>
          )}
          <DialogFooter className="-mx-6 -mb-6 px-6">
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => run(false)}
            >
              测试映射
            </Button>
            <Button disabled={busy} onClick={() => run(true)}>
              保存映射
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
