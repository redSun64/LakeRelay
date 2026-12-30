import type { Connection, TableSchema, TenantPolicy } from "../types/studio";

export const statuses = ["已生效", "待保存", "未配置"] as const;

function resolve(t: TableSchema, p: TenantPolicy) {
  const matches = t.columns.filter((c) =>
    [p.defaultColumn, ...(p.columnAliases ?? [])].some((a) => a?.toLowerCase() === c.name.toLowerCase()),
  );
  const manual = Object.hasOwn(p.tableOverrides ?? {}, t.name) ? p.tableOverrides[t.name] : undefined;
  const pub = p.publicTables?.includes(t.name);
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
    rule: pub ? "public" : manual ? "col:" + manual : active ? "auto:" + active.name : null,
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
}

export function tenantRows(tables: TableSchema[], draft: TenantPolicy, saved?: Connection) {
  const policy = saved?.tenantPolicy;
  const previous = new Map((saved?.tables ?? []).map(t => [t.name, t]));
  return tables.map(t => {
    const current = resolve(t, draft);
    const original = previous.get(t.name);
    const before = policy?.enabled && original && original.schema === t.schema
      ? resolve(original, policy).rule : undefined;
    const valid = current.state === "公共表" || current.state === "已识别";
    const status = !valid ? "未配置" : before === current.rule ? "已生效" : "待保存";
    return { ...current, status };
  });
}
