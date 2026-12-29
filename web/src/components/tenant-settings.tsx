import { useState } from "react";
import { Switch } from "@/components/ui/switch";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from "@/components/ui/select";
import type { TableSchema, TenantPolicy } from "@/types/studio";

export function detect(tables: TableSchema[], p: TenantPolicy) {
  const counts = new Map<string, number>();
  const candidates = tables.map((t) => t.columns.filter((c) => /^tenant_?id$/i.test(c.name)));
  for (const cols of candidates) for (const c of cols) counts.set(c.name, (counts.get(c.name) ?? 0) + 1);
  const ranked = [...counts].sort((a, b) => b[1] - a[1]);
  const primary = ranked[0]?.[0] ?? p.defaultColumn;
  return {
    ...p,
    defaultColumn: primary,
    columnAliases: [...new Set([...p.columnAliases, p.defaultColumn, ...counts.keys()])].filter(
      (x) => x && x !== primary,
    ),
  };
}
export function TenantSettings({
  tables,
  p,
  set,
}: {
  tables: TableSchema[];
  p: TenantPolicy;
  set: (next: TenantPolicy) => void;
}) {
  const [search, filter] = useState("");
  const [selected, select] = useState<string[]>([]);
  const [batch, field] = useState("");
  const [status, show] = useState("all");
  const [limit, setLimit] = useState(30);
  const rows = tables.map((t) => {
    const matches = t.columns.filter((c) =>
      [p.defaultColumn, ...p.columnAliases].some((a) => a.toLowerCase() === c.name.toLowerCase()),
    );
    const manual = p.tableOverrides[t.name];
    const pub = p.publicTables.includes(t.name);
    const active = manual
      ? t.columns.find((c) => c.name === manual)
      : matches.length === 1
        ? matches[0]
        : undefined;
    const hint = t.columns
      .filter((c) => /tenant|租户/i.test(c.name + " " + (c.comment ?? "")))
      .map((c) => c.name);
    return {
      t,
      value: pub ? "public" : manual && active ? "col:" + manual : "auto",
      state: pub
        ? "公共表"
        : active
          ? "已识别"
          : manual || matches.length || hint.length
            ? "待确认"
            : "未识别",
      suggestion: !manual && !pub && !matches.length && hint.length === 1 ? hint[0] : undefined,
      label: active?.name ?? (hint.join(", ") || "无匹配字段"),
    };
  });
  const visible = rows.filter(
    (r) => (status === "all" || status === r.state) && r.t.name.toLowerCase().includes(search.toLowerCase()),
  );
  const recognized = visible.filter((r) => r.state === "已识别");
  const suggested = visible.filter((r) => r.suggestion);
  const picked = new Set(selected);
  const checked = visible.filter((r) => picked.has(r.t.name));
  const targets = checked.map((r) => r.t.name);
  function confirmSuggestions() {
    const overrides = { ...p.tableOverrides };
    for (const row of checked) if (row.suggestion) overrides[row.t.name] = row.suggestion;
    set({ ...p, tableOverrides: overrides });
    select([]);
  }
  function apply(names: string[], value: string) {
    const overrides = { ...p.tableOverrides };
    const pubs = new Set(p.publicTables);
    for (const name of names) {
      delete overrides[name];
      pubs.delete(name);
      if (value === "public") pubs.add(name);
      if (value.startsWith("col:")) overrides[name] = value.slice(4);
    }
    set({ ...p, tableOverrides: overrides, publicTables: [...pubs] });
    select([]);
  }
  return (
    <section data-isolation={p.enabled ? "on" : "off"} className="min-w-0 space-y-3 border-t bg-muted/20 px-6 py-5 text-xs data-[isolation=on]:lg:overflow-y-auto data-[isolation=on]:lg:border-t-0 data-[isolation=on]:lg:border-l">
      <label className="flex items-center justify-between text-sm font-semibold">
        MCP 租户隔离
        <Switch checked={p.enabled} onCheckedChange={(enabled) => set({ ...p, enabled })} />
      </label>
      {p.enabled && (
        <>
          <p className="text-muted-foreground leading-5">
            仅对 MCP 调用生效。已识别的表保存后自动隔离，待确认和未识别的表禁止查询。
          </p>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 [&_label]:grid [&_label]:gap-1">
            <label>
              默认租户字段（{tables.filter((t) => t.columns.some((c) => c.name === p.defaultColumn)).length}{" "}
              张表）
              <Input
                className="font-mono"
                value={p.defaultColumn}
                onChange={(e) => set({ ...p, defaultColumn: e.target.value })}
              />
            </label>
            <label>
              候选字段（逗号分隔）
              <Input
                className="font-mono"
                key={p.columnAliases.join(",")}
                defaultValue={p.columnAliases.join(",")}
                onBlur={(e) =>
                  set({
                    ...p,
                    columnAliases: e.target.value
                      .split(/[,，]/)
                      .map((x) => x.trim())
                      .filter(Boolean),
                  })
                }
              />
            </label>
          </div>
          <div className="flex items-center justify-between gap-3 border-t pt-4">
            <h3 className="shrink-0 text-sm font-semibold">数据表</h3>
            <Input className="ml-auto max-w-56"
              placeholder="搜索数据表"
              value={search}
              onChange={(e) => {
                filter(e.target.value);
                select([]);
                setLimit(30);
              }}
            />
            <Select
              value={status}
              onValueChange={(s) => {
                show(s);
                select([]);
                setLimit(30);
              }}
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {["all", "已识别", "公共表", "待确认", "未识别"].map((x) => (
                  <SelectItem key={x} value={x}>
                    {x === "all" ? "全部" : x} ({rows.filter((r) => x === "all" || r.state === x).length})
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="flex flex-wrap items-center gap-2 tabular-nums">
            <label className="flex cursor-pointer items-center gap-2">
              <Checkbox
                aria-label="选择筛选结果"
                disabled={!visible.length}
                checked={
                  checked.length === 0 ? false : checked.length === visible.length ? true : "indeterminate"
                }
                onCheckedChange={(v) => select(v ? visible.map((r) => r.t.name) : [])}
              />
              全选 ({visible.length})
            </label>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={!recognized.length}
              onClick={() => select(recognized.map((r) => r.t.name))}
            >
              全选已识别 ({recognized.length})
            </Button>
            {suggested.length > 0 && (
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => select(suggested.map((r) => r.t.name))}
              >
                选中单一候选 ({suggested.length})
              </Button>
            )}
            <span className="ml-auto text-muted-foreground" aria-live="polite">
              已选 {checked.length} 张
            </span>
            {!!checked.length && (
              <Button type="button" variant="ghost" size="sm" onClick={() => select([])}>
                清空
              </Button>
            )}
          </div>
          {checked.length > 0 && checked.every((r) => r.suggestion) && (
            <Button type="button" size="sm" onClick={confirmSuggestions}>
              按各表候选字段确认 ({checked.length})
            </Button>
          )}
          {checked.length > 0 && (
            <div className="flex gap-2 items-center">
              <Input placeholder="批量字段名" value={batch} onChange={(e) => field(e.target.value)} />
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={
                  !targets.length ||
                  !batch ||
                  targets.some(
                    (n) => !tables.find((t) => t.name === n)?.columns.some((c) => c.name === batch),
                  )
                }
                onClick={() => apply(targets, "col:" + batch)}
              >
                指定字段
              </Button>
            </div>
          )}
          <div className="max-h-80 overflow-auto divide-y rounded-lg border bg-background">
            {visible.slice(0, limit).map(({ t, state, value, label }) => (
              <div
                key={t.name}
                className={`flex gap-3 items-center px-3 py-1.5 hover:bg-muted/50 ${picked.has(t.name) ? "bg-accent" : ""}`}
              >
                <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 py-2">
                  <Checkbox
                    aria-label={t.name}
                    checked={picked.has(t.name)}
                    onCheckedChange={(v) =>
                      select(v ? [...selected, t.name] : selected.filter((x) => x !== t.name))
                    }
                  />
                  <span className="flex-1 truncate font-mono" title={t.name}>
                    {t.name}
                  </span>
                  <span className={`shrink-0 rounded-md px-2 py-0.5 text-xs ${state === "已识别" ? "bg-emerald-500/10 text-emerald-700 dark:text-emerald-300" : state === "待确认" ? "bg-amber-500/10 text-amber-800 dark:text-amber-300" : "bg-muted text-muted-foreground"}`}>{state}</span>
                </label>
                <Select value={value} onValueChange={(v) => apply([t.name], v)}>
                  <SelectTrigger className="w-52 max-w-[44%] font-mono">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="auto">
                      {state === "待确认" ? "候选" : "自动"} · {label}
                    </SelectItem>
                    <SelectItem value="public">公共表</SelectItem>
                    {t.columns.map((c) => (
                      <SelectItem key={c.name} value={"col:" + c.name}>
                        {c.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            ))}
            {visible.length > limit && (
              <Button type="button" variant="ghost" onClick={() => setLimit(limit + 30)}>
                加载更多（已显示 {limit} / {visible.length}）
              </Button>
            )}
          </div>
        </>
      )}
    </section>
  );
}
