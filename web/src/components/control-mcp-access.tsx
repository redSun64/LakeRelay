import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Bot, Copy, KeyRound } from "lucide-react";
import { toast } from "sonner";
import { askConfirm } from "@/components/confirm-dialog";
import { CopyButton } from "@/components/studio-bits";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  buildControlMcpConfig,
  buildControlMcpPreview,
  controlApiKeyPrefix,
  isCompleteControlApiKey,
  matchWorkspaceApiKey,
} from "@/lib/control-mcp";
import { useStudio } from "@/lib/store";
import { cn } from "@/lib/utils";
import type { WorkspaceApiKey } from "@/types/studio";

const API_KEY_SCOPES = ["catalog:read", "pipeline:draft", "tool:draft", "dry_run"];

export function ControlMcpAccess() {
  const { workspace, dispatch, issuedApiKey, clearIssuedApiKey, issueApiKey } = useStudio();
  const [keysOpen, setKeysOpen] = useState(false);
  const [copyOpen, setCopyOpen] = useState(false);
  const [keyLabel, setKeyLabel] = useState("agent-key");
  const [copyLabel, setCopyLabel] = useState("agent-key");
  const [pastedKey, setPastedKey] = useState("");
  const [issuingKeys, setIssuingKeys] = useState(false);
  const [issuingCopy, setIssuingCopy] = useState(false);
  const workspaceRef = useRef(workspace);
  workspaceRef.current = workspace;

  const origin =
    typeof window !== "undefined" ? window.location.origin : "http://127.0.0.1:8080";
  const issuedForWs = issuedApiKey?.workspaceId === workspace.id ? issuedApiKey : null;
  const issuedFullConfig = useMemo(() => {
    if (!issuedForWs) return null;
    try {
      return buildControlMcpConfig(origin, workspace.slug, issuedForWs.token);
    } catch {
      return null;
    }
  }, [issuedForWs, origin, workspace.slug]);
  const previewMcpJson = useMemo(
    () => buildControlMcpPreview(origin, workspace.slug, issuedForWs?.token ?? null),
    [origin, workspace.slug, issuedForWs],
  );
  const pastedMatch = useMemo(
    () => matchWorkspaceApiKey(pastedKey, workspace.apiKeys),
    [pastedKey, workspace.apiKeys],
  );

  useEffect(() => {
    setKeysOpen(false);
    setCopyOpen(false);
    setKeyLabel("agent-key");
    setCopyLabel("agent-key");
    setPastedKey("");
    setIssuingKeys(false);
    setIssuingCopy(false);
  }, [workspace.id]);

  useEffect(() => {
    if (copyOpen) return;
    setPastedKey("");
    setCopyLabel("agent-key");
    setIssuingCopy(false);
  }, [copyOpen]);

  const openCopyDialog = () => {
    setPastedKey("");
    setCopyLabel("agent-key");
    setCopyOpen(true);
  };

  const handleCopyConfigClick = async () => {
    if (issuedForWs && isCompleteControlApiKey(issuedForWs.token)) {
      try {
        const full = buildControlMcpConfig(origin, workspace.slug, issuedForWs.token);
        await navigator.clipboard.writeText(full);
        toast.success("已复制完整 MCP 配置（含 Key）");
      } catch {
        toast.error("复制失败，请检查浏览器剪贴板权限");
      }
      return;
    }
    openCopyDialog();
  };

  const handleCopyPasted = async () => {
    if (pastedMatch.status !== "matched") return;
    const wsId = workspace.id;
    try {
      const full = buildControlMcpConfig(origin, workspace.slug, pastedKey.trim());
      await navigator.clipboard.writeText(full);
      if (workspaceRef.current.id !== wsId) return;
      toast.success("已复制完整 MCP 配置（含 Key）");
      setCopyOpen(false);
    } catch {
      toast.error("复制失败，请检查浏览器剪贴板权限");
    }
  };

  const handleIssueAndCopy = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (issuingCopy) return;
    const label = copyLabel.trim() || "agent-key";
    const wsId = workspace.id;
    const slug = workspace.slug;
    setIssuingCopy(true);
    try {
      const token = await issueApiKey(label, API_KEY_SCOPES);
      if (workspaceRef.current.id !== wsId) return;
      const full = buildControlMcpConfig(origin, slug, token);
      try {
        await navigator.clipboard.writeText(full);
      } catch {
        toast.error("已签发新 Key，但复制失败；请在「管理密钥」中复制完整配置");
        setCopyOpen(false);
        setKeysOpen(true);
        return;
      }
      toast.success("已签发并复制完整 MCP 配置（含 Key）");
      setCopyOpen(false);
    } catch {
      // issueApiKey 已通过 store 统一提示错误
    } finally {
      setIssuingCopy(false);
    }
  };

  const handleIssueKey = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (issuingKeys) return;
    const label = keyLabel.trim() || "agent-key";
    setIssuingKeys(true);
    try {
      await issueApiKey(label, API_KEY_SCOPES);
      setKeyLabel("agent-key");
    } catch {
      // issueApiKey 已通过 store 统一提示错误
    } finally {
      setIssuingKeys(false);
    }
  };

  const revokeApiKey = async (key: WorkspaceApiKey) => {
    const confirmed = await askConfirm({
      title: "撤销 Control API Key",
      description: `将撤销 Key「${key.label}」（${key.prefix}），使用该 Key 的客户端会立即失去访问权限，且无法恢复。`,
      confirmLabel: "确认撤销",
      destructive: true,
    });
    if (!confirmed) return;
    if (pastedMatch.status === "matched" && pastedMatch.key.id === key.id) {
      setPastedKey("");
    }
    dispatch({ type: "REVOKE_API_KEY", keyId: key.id });
  };

  const pastedErrorMessage =
    pastedMatch.status === "invalid" ||
    pastedMatch.status === "unmatched" ||
    pastedMatch.status === "revoked"
      ? pastedMatch.message
      : null;

  return (
    <section className="min-w-0 rounded-xl border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="flex items-center gap-1.5 text-[14px] font-semibold">
          <Bot className="h-4 w-4 text-muted-foreground" />
          Control MCP 接入
        </h2>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            type="button"
            size="xs"
            variant="outline"
            onClick={() => setKeysOpen(true)}
          >
            <KeyRound className="h-3.5 w-3.5" />
            管理密钥
          </Button>
          <Button
            type="button"
            size="xs"
            variant="outline"
            onClick={() => void handleCopyConfigClick()}
          >
            <Copy className="h-3.5 w-3.5" />
            复制配置
          </Button>
        </div>
      </div>

      <pre className="mt-3 min-w-0 overflow-x-auto rounded-lg border bg-muted/35 p-3 font-mono text-[11.5px] leading-relaxed whitespace-pre-wrap break-all">
        {previewMcpJson}
      </pre>

      <Dialog open={keysOpen} onOpenChange={setKeysOpen}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>管理 Control MCP 密钥</DialogTitle>
            <DialogDescription>
              完整 Key 仅在签发时返回一次，平台只保存哈希与前缀；已有 Key 无法恢复完整值。
            </DialogDescription>
          </DialogHeader>

          {issuedForWs && issuedFullConfig && (
            <div className="space-y-2 rounded-lg border border-teal-600/35 bg-teal-600/6 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2 text-[12px] font-medium">
                <span>
                  新签发 Key · {issuedForWs.label}（仅本次展示，20 秒后自动隐藏）
                </span>
                <div className="flex flex-wrap items-center gap-1.5">
                  <CopyButton
                    text={issuedFullConfig}
                    label="复制完整配置"
                    size="xs"
                    toastMessage="已复制完整 MCP 配置（含 Key）"
                  />
                  <CopyButton text={issuedForWs.token} label="复制 Key" size="xs" />
                  <Button type="button" size="xs" variant="ghost" onClick={clearIssuedApiKey}>
                    隐藏并清除
                  </Button>
                </div>
              </div>
              <code className="block break-all rounded border bg-background/80 px-2.5 py-2 font-mono text-[12px]">
                {issuedForWs.token}
              </code>
            </div>
          )}

          <form
            className="flex flex-wrap items-center gap-2"
            onSubmit={(e) => void handleIssueKey(e)}
          >
            <Input
              value={keyLabel}
              onChange={(e) => setKeyLabel(e.target.value)}
              className="h-8 min-w-0 flex-1 text-[12.5px]"
              placeholder="Key 备注"
              aria-label="Key 备注"
            />
            <Button type="submit" size="sm" className="shrink-0" disabled={issuingKeys}>
              {issuingKeys ? "签发中…" : "签发新 Key"}
            </Button>
          </form>

          <div className="divide-y rounded-lg border">
            {workspace.apiKeys.length === 0 ? (
              <div className="p-4 text-center text-[12px] text-muted-foreground">
                暂无 Control API Key
              </div>
            ) : (
              workspace.apiKeys.map((k) => {
                const isIssued = issuedForWs
                  ? controlApiKeyPrefix(issuedForWs.token) === k.prefix
                  : false;
                return (
                  <div
                    key={k.id}
                    className="flex flex-col gap-2 px-3 py-2.5 text-[12px] sm:flex-row sm:items-center sm:justify-between"
                  >
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={cn(
                            "break-all",
                            k.revoked
                              ? "line-through text-muted-foreground"
                              : "font-medium",
                          )}
                        >
                          {k.label}
                        </span>
                        <code className="font-mono text-[11px] text-muted-foreground">
                          {k.prefix}
                        </code>
                        {isIssued && !k.revoked && (
                          <Badge variant="secondary" className="text-[10.5px] font-normal">
                            本次新签发
                          </Badge>
                        )}
                        {k.revoked && (
                          <Badge variant="outline" className="text-[10.5px]">
                            已撤销
                          </Badge>
                        )}
                      </div>
                      <div className="mt-0.5 break-all font-mono text-[11px] text-muted-foreground">
                        {k.scopes.join(" · ")}
                      </div>
                    </div>
                    {!k.revoked && (
                      <Button
                        variant="ghost"
                        size="xs"
                        className="shrink-0 self-start text-muted-foreground hover:text-destructive sm:self-center"
                        onClick={() => void revokeApiKey(k)}
                      >
                        撤销
                      </Button>
                    )}
                  </div>
                );
              })
            )}
          </div>

          <p className="text-[11.5px] text-muted-foreground">
            已有 Key 无法恢复完整值；复制完整配置请使用「复制配置」粘贴原 Key，或签发新 Key 并复制。
          </p>
        </DialogContent>
      </Dialog>

      <Dialog open={copyOpen} onOpenChange={setCopyOpen}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-md">
          <DialogHeader>
            <DialogTitle>复制 MCP 配置</DialogTitle>
            <DialogDescription>
              平台不保存完整 Key。请粘贴已有 Key 关联，或显式签发新 Key 并复制完整 mcp.json。
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-4">
            <div className="space-y-1.5 rounded-lg border p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <label htmlFor="control-mcp-pasted-key" className="text-[12px] font-medium">
                  粘贴已有 Key
                </label>
                {pastedKey && (
                  <Button type="button" size="xs" variant="ghost" onClick={() => setPastedKey("")}>
                    清除
                  </Button>
                )}
              </div>
              <Input
                id="control-mcp-pasted-key"
                type="password"
                autoComplete="off"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                value={pastedKey}
                onChange={(e) => setPastedKey(e.target.value)}
                className="h-8 min-w-0 font-mono text-[12px]"
                placeholder="粘贴完整原 Key（ads_ctl_…）"
                aria-label="粘贴已有 Control API Key"
                aria-invalid={Boolean(pastedErrorMessage)}
              />
              <p className="text-[11.5px] text-muted-foreground">
                仅保存在当前弹窗内存，关闭即清除；粘贴后自动关联当前工作空间的 Key。
              </p>
              {pastedMatch.status === "matched" && (
                <p className="text-[11.5px] text-emerald-700 dark:text-emerald-300">
                  已关联：{pastedMatch.key.label}（{pastedMatch.key.prefix}）
                </p>
              )}
              {pastedErrorMessage && (
                <p className="text-[11.5px] text-destructive">{pastedErrorMessage}</p>
              )}
            </div>

            <div className="space-y-2 rounded-lg border p-3">
              <div className="text-[12px] font-medium">签发新 Key 并复制</div>
              <form
                className="flex flex-wrap items-center gap-2"
                onSubmit={(e) => void handleIssueAndCopy(e)}
              >
                <Input
                  value={copyLabel}
                  onChange={(e) => setCopyLabel(e.target.value)}
                  className="h-8 min-w-0 flex-1 text-[12.5px]"
                  placeholder="Key 备注"
                  aria-label="新 Key 备注"
                />
                <Button type="submit" size="sm" className="shrink-0" disabled={issuingCopy}>
                  {issuingCopy ? "签发中…" : "签发并复制完整配置"}
                </Button>
              </form>
            </div>
          </div>

          <DialogFooter>
            <Button type="button" size="sm" variant="outline" onClick={() => setCopyOpen(false)}>
              关闭
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={() => void handleCopyPasted()}
              disabled={pastedMatch.status !== "matched"}
            >
              复制完整 mcp.json
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
