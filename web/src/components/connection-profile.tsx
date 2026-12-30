import { useState } from "react";
import { toast } from "sonner";
import { AlertCircle, Check, ChevronDown, Plus, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { DbIcon } from "@/components/db-icon";
import { driverName } from "@/components/connection-dialog";
import { api } from "@/lib/api";
import { connectionFamily, tlsModesForKind } from "@/lib/connections";
import {
  buildProfilePayload,
  DIRECT_INSTANCE_DRIVERS,
  findMergeCandidates,
  getDirectDriverMeta,
  nextDriverDefaults,
  profileCapabilityNote,
} from "@/lib/instance-profile";
import { cn } from "@/lib/utils";
import type { Connection, ConnectorKind, Workspace } from "@/types/studio";

export function ConnectionProfile({
  workspace,
  source,
  close,
  refresh,
}: {
  workspace: Workspace;
  source?: Connection;
  close: () => void;
  refresh: () => Promise<unknown>;
}) {
  const existing = workspace.connections.filter(
    (c) => source && (c.id === source.id || (source.profileId && c.profileId === source.profileId)),
  );
  const [kind, setKind] = useState<ConnectorKind>(source?.kind ?? "mysql");
  const driverMeta = getDirectDriverMeta(kind);
  const needsSchema = connectionFamily({ kind }) !== "mysql";

  const [name, setName] = useState(source?.profileName ?? (source ? `${source.name} 实例` : ""));
  const [host, setHost] = useState(source?.endpointLabel.replace(/:\d+$/, "") ?? "");
  const [port, setPort] = useState(() => {
    if (source) {
      const m = source.endpointLabel.match(/:(\d+)$/);
      if (m) return m[1];
    }
    return String(driverMeta.defaultPort);
  });
  const [username, setUser] = useState(source?.username ?? "");
  const [authMode, setAuthMode] = useState<"password" | "secret">(source?.secretRef ? "secret" : "password");
  const [password, setPassword] = useState("");
  const [secretRef, setSecretRef] = useState(source?.secretRef ?? "");
  const defaultTls = tlsModesForKind(kind)[0];
  const [sslMode, setTLS] = useState(source?.sslMode || defaultTls);
  const [probeDatabase, setProbeDatabase] = useState("");
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [manualOpen, setManualOpen] = useState(false);

  const [available, setAvailable] = useState<string[]>();
  const [discoverError, setDiscoverError] = useState("");
  const [discoveredAdd, setDiscoveredAdd] = useState<Record<string, string>>({});
  const [manualAdd, setManualAdd] = useState<Record<string, string>>({});
  const [manualInput, setManualInput] = useState("");
  const [manualSchemaInput, setManualSchemaInput] = useState("");
  const [schemas, setSchemas] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);

  const candidates = findMergeCandidates(workspace.connections, source, {
    kind,
    host,
    port,
    username,
    sslMode,
  });

  const existingDbs = new Set(existing.map((c) => c.database).filter(Boolean));
  const totalSelectedCount =
    existing.length + Object.keys(discoveredAdd).length + Object.keys(manualAdd).length;

  function resetDiscovered() {
    setAvailable(undefined);
    setDiscoverError("");
    setDiscoveredAdd({});
  }

  function handleKindChange(nextKind: ConnectorKind) {
    if (source || nextKind === kind) return;
    const defaults = nextDriverDefaults(kind, nextKind, port, sslMode);
    setKind(nextKind);
    setPort(defaults.port);
    setTLS(defaults.sslMode);
    setProbeDatabase("");
    setManualAdd({});
    setSchemas({});
    resetDiscovered();
  }

  function addManualDatabase() {
    const db = manualInput.trim();
    if (!db) return;
    if (existingDbs.has(db) || Object.hasOwn(manualAdd, db) || Object.hasOwn(discoveredAdd, db)) {
      toast.error(`数据库 ${db} 已在列表中`);
      return;
    }
    const matches = candidates.filter((c) => c.database === db);
    setManualAdd((prev) => ({ ...prev, [db]: matches.length === 1 ? matches[0].id : "new" }));
    if (needsSchema && manualSchemaInput.trim()) {
      setSchemas((prev) => ({ ...prev, [db]: manualSchemaInput.trim() }));
    }
    setManualInput("");
    setManualSchemaInput("");
  }

  async function submit(action: "discover" | "save") {
    setBusy(true);
    if (action === "discover") setDiscoverError("");
    try {
      const payload = buildProfilePayload({
        source,
        kind,
        name,
        host,
        port,
        username,
        authMode,
        password,
        secretRef,
        sslMode,
        probeDatabase,
        existingMembers: existing,
        candidates,
        discoveredSelections: discoveredAdd,
        manualSelections: manualAdd,
        schemas,
      });
      const result = await api.profile(workspace.id, action, payload);
      if (action === "discover") {
        setAvailable(result.databases ?? []);
        setDiscoveredAdd({});
      } else {
        await refresh();
        toast.success("共享实例配置已保存");
        close();
      }
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      if (action === "discover") {
        setDiscoverError(msg);
        setManualOpen(true);
      }
      toast.error(msg);
    } finally {
      setBusy(false);
    }
  }

  const canDiscover = Boolean(name.trim() && host.trim() && username.trim() && /^\d+$/.test(port.trim()));
  const canSave = canDiscover && totalSelectedCount > 0;
  const hasCustomAdvanced = sslMode !== defaultTls || Boolean(probeDatabase.trim());
  const manualCount = Object.keys(manualAdd).length;

  return (
    <Dialog open onOpenChange={(open) => { if (!open && !busy) close(); }}>
      <DialogContent className="max-h-[90vh] grid-cols-1 min-w-0 overflow-auto sm:max-w-2xl">
        <DialogHeader className="min-w-0 pr-6">
          <DialogTitle className="flex min-w-0 items-center gap-2">
            <DbIcon kind={kind} size="sm" className="shrink-0" />
            <span className="min-w-0 break-words leading-snug">
              {source ? `管理共享实例 · ${driverName(kind)}` : "添加直连数据源（按数据库实例）"}
            </span>
          </DialogTitle>
          <DialogDescription className="break-words">
            配置实例连接与凭据后，可自动发现或手动指定一个或多个数据库；各库独立维护 Schema 与隔离策略。
          </DialogDescription>
        </DialogHeader>

        {!source && (
          <div className="min-w-0 space-y-1.5">
            <span className="text-xs font-medium text-muted-foreground">1. 选择数据库类型</span>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              {DIRECT_INSTANCE_DRIVERS.map((d) => {
                const active = d.kind === kind;
                return (
                  <Button
                    key={d.kind}
                    type="button"
                    variant="outline"
                    disabled={busy}
                    onClick={() => handleKindChange(d.kind)}
                    className={cn(
                      "h-auto min-w-0 justify-start gap-2.5 px-3 py-2 text-left",
                      active && "border-teal-600 bg-teal-600/8 text-foreground shadow-[inset_0_0_0_1px_rgb(13_148_136/0.45)]",
                    )}
                  >
                    <DbIcon kind={d.kind} size="sm" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[12.5px] font-semibold">{d.label}</div>
                      <div className="font-mono text-[11px] text-muted-foreground tabular-nums">:{d.defaultPort}</div>
                    </div>
                    {active && <Check className="h-3.5 w-3.5 shrink-0 text-teal-600" />}
                  </Button>
                );
              })}
            </div>
          </div>
        )}

        <fieldset
          disabled={busy}
          className="grid min-w-0 grid-cols-1 gap-3 text-sm sm:grid-cols-2 [&_label]:grid [&_label]:min-w-0 [&_label]:gap-1"
          onChange={resetDiscovered}
        >
          <label className="sm:col-span-2">
            实例连接名称
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="如 业务主库" />
          </label>
          <label>
            主机
            <Input className="font-mono" value={host} onChange={(e) => setHost(e.target.value)} placeholder="如 10.0.0.10" />
          </label>
          <label>
            端口
            <Input className="font-mono" value={port} onChange={(e) => setPort(e.target.value)} />
          </label>
          <label className="sm:col-span-2">
            用户名
            <Input value={username} onChange={(e) => setUser(e.target.value)} placeholder="只读账号" />
          </label>

          <div className="min-w-0 space-y-2 sm:col-span-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-sm">访问凭据</span>
              <Tabs
                value={authMode}
                onValueChange={(v) => {
                  resetDiscovered();
                  setAuthMode(v as "password" | "secret");
                }}
              >
                <TabsList className="h-7 p-0.5">
                  <TabsTrigger value="password" className="h-6 px-2.5 text-xs">
                    密码
                  </TabsTrigger>
                  <TabsTrigger value="secret" className="h-6 px-2.5 text-xs">
                    凭据引用
                  </TabsTrigger>
                </TabsList>
              </Tabs>
            </div>
            {authMode === "password" ? (
              <Input
                type="password"
                autoComplete="new-password"
                placeholder={source ? "留空沿用原凭据" : "数据库只读密码（服务端加密保存）"}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            ) : (
              <Input
                className="font-mono text-xs"
                placeholder="env:DB_PASSWORD 或 secret://db_pass"
                value={secretRef}
                onChange={(e) => setSecretRef(e.target.value)}
              />
            )}
          </div>

          <Collapsible
            open={advancedOpen}
            onOpenChange={setAdvancedOpen}
            className="min-w-0 rounded-md border bg-muted/15 sm:col-span-2"
          >
            <CollapsibleTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="flex h-auto w-full min-w-0 items-center justify-between gap-2 whitespace-normal px-3 py-2 text-left text-xs font-medium"
              >
                <span className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
                  <span>高级连接选项（TLS / 探测库）</span>
                  {hasCustomAdvanced && (
                    <Badge variant="secondary" className="max-w-full truncate px-1.5 py-0 text-[11px] font-normal">
                      {[
                        sslMode !== defaultTls ? `TLS: ${sslMode}` : "",
                        probeDatabase.trim() ? `探测库: ${probeDatabase.trim()}` : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </Badge>
                  )}
                </span>
                <ChevronDown
                  className={cn(
                    "h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform",
                    advancedOpen && "rotate-180",
                  )}
                />
              </Button>
            </CollapsibleTrigger>
            <CollapsibleContent className="grid min-w-0 grid-cols-1 gap-3 border-t px-3 py-3 sm:grid-cols-2">
              <div className="grid min-w-0 gap-1">
                <span>TLS / SSL</span>
                <Select
                  value={sslMode}
                  disabled={busy}
                  onValueChange={(v) => {
                    resetDiscovered();
                    setTLS(v);
                  }}
                >
                  <SelectTrigger aria-label="TLS">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {tlsModesForKind(kind).map((v) => (
                      <SelectItem key={v} value={v}>
                        TLS · {v}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              {needsSchema && (
                <label>
                  发现探测库（选填）
                  <Input
                    className="font-mono"
                    value={probeDatabase}
                    onChange={(e) => setProbeDatabase(e.target.value)}
                    placeholder={`默认 ${driverMeta.probePlaceholder}，受限时填已授权库名`}
                  />
                </label>
              )}
            </CollapsibleContent>
          </Collapsible>
        </fieldset>

        <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
          <Button variant="outline" size="sm" disabled={busy || !canDiscover} onClick={() => void submit("discover")}>
            {busy ? "探测中…" : "测试并发现数据库"}
          </Button>
          {existing.length > 0 && (
            <p className="min-w-0 truncate text-xs text-muted-foreground">
              已绑定并保留 · {existing.map((c) => c.database).join("、")}
            </p>
          )}
        </div>

        {discoverError && (
          <div className="flex min-w-0 items-start gap-2 rounded-md border border-amber-500/35 bg-amber-500/10 px-3 py-2 text-xs text-amber-800 dark:text-amber-300">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span className="min-w-0 break-words">
              自动枚举数据库未成功（{discoverError}）。如果当前账号仅授权访问特定数据库，可在下方「手动添加数据库」直接输入库名保存。
            </span>
          </div>
        )}

        {available && (
          <div className="min-w-0 space-y-2">
            <div className="flex min-w-0 flex-wrap items-center justify-between gap-1.5 text-xs">
              <span className="font-medium">
                已发现 {available.length} 个数据库 · 当前实例共选 {totalSelectedCount} 个
              </span>
              {candidates.length > 0 && (
                <Badge variant="secondary" className="max-w-full whitespace-normal text-left">
                  发现 {candidates.length} 个同实例独立连接可合并
                </Badge>
              )}
            </div>
            <div className="max-h-56 divide-y overflow-auto rounded-md border">
              {available.map((db) => {
                const linked = existing.some((c) => c.database === db);
                const checked = linked || Object.hasOwn(discoveredAdd, db);
                const matches = candidates.filter((c) => c.database === db);
                const isNew = checked && !linked && discoveredAdd[db] === "new";
                return (
                  <div key={db} className="flex min-w-0 flex-wrap items-center gap-2 p-2 text-xs">
                    <Checkbox
                      aria-label={db}
                      disabled={linked || busy}
                      checked={checked}
                      onCheckedChange={(on) => {
                        const next: Record<string, string> = Object.assign(Object.create(null), discoveredAdd);
                        if (on) {
                          next[db] = matches.length === 1 ? matches[0].id : "new";
                          setManualAdd((prev) => {
                            if (!Object.hasOwn(prev, db)) return prev;
                            const copy = { ...prev };
                            delete copy[db];
                            return copy;
                          });
                        } else {
                          delete next[db];
                        }
                        setDiscoveredAdd(next);
                      }}
                    />
                    <span className="min-w-24 flex-1 truncate font-mono">{db}</span>
                    {linked ? (
                      <Badge variant="outline">已绑定</Badge>
                    ) : (
                      checked && (
                        <>
                          {matches.length > 0 && (
                            <Select
                              disabled={busy}
                              value={discoveredAdd[db]}
                              onValueChange={(id) => setDiscoveredAdd({ ...discoveredAdd, [db]: id })}
                            >
                              <SelectTrigger aria-label={"接入方式 " + db} className="h-7 w-44 max-w-full text-xs">
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                <SelectItem value="new">新建数据库绑定</SelectItem>
                                {matches.map((c) => (
                                  <SelectItem key={c.id} value={c.id}>
                                    合并 · {c.name}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                          )}
                          {needsSchema && isNew && (
                            <Input
                              aria-label={`${db} Schema`}
                              className="h-7 w-28 font-mono text-xs"
                              placeholder={driverMeta.defaultSchema || "Schema"}
                              value={schemas[db] ?? ""}
                              onChange={(e) => setSchemas({ ...schemas, [db]: e.target.value })}
                            />
                          )}
                        </>
                      )
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}

        <Collapsible
          open={manualOpen}
          onOpenChange={setManualOpen}
          className="min-w-0 rounded-md border bg-muted/20"
        >
          <CollapsibleTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="flex h-auto w-full min-w-0 items-center justify-between gap-2 whitespace-normal px-3 py-2 text-left text-xs font-medium"
            >
              <span className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
                <span>手动添加数据库（最小权限账号无法枚举全库时使用）</span>
                {manualCount > 0 && (
                  <Badge variant="secondary" className="px-1.5 py-0 text-[11px] tabular-nums">
                    {`已添 ${manualCount} 个`}
                  </Badge>
                )}
              </span>
              <ChevronDown
                className={cn(
                  "h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform",
                  manualOpen && "rotate-180",
                )}
              />
            </Button>
          </CollapsibleTrigger>
          <CollapsibleContent className="min-w-0 space-y-2 border-t p-3">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <Input
                aria-label="手动数据库名"
                className="h-8 min-w-0 flex-1 basis-36 font-mono text-xs"
                placeholder="输入已授权数据库名，如 app_db"
                value={manualInput}
                disabled={busy}
                onChange={(e) => setManualInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    addManualDatabase();
                  }
                }}
              />
              {needsSchema && (
                <Input
                  aria-label="手动数据库 Schema"
                  className="h-8 w-24 shrink-0 font-mono text-xs sm:w-28"
                  placeholder={driverMeta.defaultSchema || "Schema"}
                  value={manualSchemaInput}
                  disabled={busy}
                  onChange={(e) => setManualSchemaInput(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      addManualDatabase();
                    }
                  }}
                />
              )}
              <Button type="button" size="sm" variant="outline" disabled={busy || !manualInput.trim()} onClick={addManualDatabase}>
                <Plus className="h-3.5 w-3.5" />
                加入
              </Button>
            </div>
            {manualCount > 0 && (
              <div className="divide-y rounded-md border bg-background">
                {Object.entries(manualAdd).map(([db, mode]) => {
                  const matches = candidates.filter((c) => c.database === db);
                  return (
                    <div key={db} className="flex min-w-0 flex-wrap items-center gap-2 px-2.5 py-1.5 text-xs">
                      <span className="min-w-0 flex-1 truncate font-mono">{db}</span>
                      {matches.length > 0 && (
                        <Select
                          disabled={busy}
                          value={mode}
                          onValueChange={(id) => setManualAdd({ ...manualAdd, [db]: id })}
                        >
                          <SelectTrigger aria-label={"接入方式 " + db} className="h-7 w-44 max-w-full text-xs">
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="new">新建数据库绑定</SelectItem>
                            {matches.map((c) => (
                              <SelectItem key={c.id} value={c.id}>
                                合并 · {c.name}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      )}
                      {needsSchema && mode === "new" && (
                        <Input
                          aria-label={`${db} Schema`}
                          className="h-7 w-28 font-mono text-xs"
                          placeholder={driverMeta.defaultSchema || "Schema"}
                          value={schemas[db] ?? ""}
                          onChange={(e) => setSchemas({ ...schemas, [db]: e.target.value })}
                        />
                      )}
                      <Button
                        type="button"
                        size="icon-xs"
                        variant="ghost"
                        aria-label={`移除 ${db}`}
                        disabled={busy}
                        onClick={() => {
                          const next = { ...manualAdd };
                          delete next[db];
                          setManualAdd(next);
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  );
                })}
              </div>
            )}
          </CollapsibleContent>
        </Collapsible>

        <p className="min-w-0 break-words text-xs leading-5 text-muted-foreground">{profileCapabilityNote(kind)}</p>

        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={close}>
            取消
          </Button>
          <Button disabled={busy || !canSave} onClick={() => void submit("save")}>
            {busy ? "保存中…" : "保存实例与数据库"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
