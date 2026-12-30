import { connectionFamily, defaultTlsForKind, tlsModesForKind } from "./connections.ts";
import type { Connection, ConnectorKind } from "../types/studio.ts";

export type DirectInstanceDriver = {
  kind: ConnectorKind;
  label: string;
  defaultPort: number;
  defaultSchema: string;
  probePlaceholder: string;
  supportsCrossDb: boolean;
};

export const DIRECT_INSTANCE_DRIVERS: DirectInstanceDriver[] = [
  { kind: "mysql", label: "MySQL / MariaDB", defaultPort: 3306, defaultSchema: "", probePlaceholder: "", supportsCrossDb: true },
  { kind: "postgres", label: "PostgreSQL", defaultPort: 5432, defaultSchema: "public", probePlaceholder: "postgres", supportsCrossDb: false },
  { kind: "kingbase", label: "Kingbase / 人大金仓", defaultPort: 54321, defaultSchema: "public", probePlaceholder: "test", supportsCrossDb: false },
  { kind: "oceanbase", label: "OceanBase（MySQL）", defaultPort: 2881, defaultSchema: "", probePlaceholder: "", supportsCrossDb: true },
  { kind: "sqlserver", label: "SQL Server", defaultPort: 1433, defaultSchema: "dbo", probePlaceholder: "master", supportsCrossDb: false },
];

export function getDirectDriverMeta(kind: ConnectorKind): DirectInstanceDriver {
  return DIRECT_INSTANCE_DRIVERS.find((d) => d.kind === kind) ?? DIRECT_INSTANCE_DRIVERS[0];
}

export function nextDriverDefaults(prevKind: ConnectorKind, nextKind: ConnectorKind, port: string, sslMode: string) {
  const prev = getDirectDriverMeta(prevKind);
  const next = getDirectDriverMeta(nextKind);
  const nextPort = !port.trim() || port.trim() === String(prev.defaultPort) ? String(next.defaultPort) : port;
  const supportedTLS = tlsModesForKind(nextKind);
  const nextTLS =
    !sslMode || sslMode === defaultTlsForKind(prevKind) || !supportedTLS.includes(sslMode)
      ? defaultTlsForKind(nextKind)
      : sslMode;
  return { port: nextPort, sslMode: nextTLS };
}

export function findMergeCandidates(
  connections: Connection[],
  source: Connection | undefined,
  params: { kind: ConnectorKind; host: string; port: string; username: string; sslMode: string },
): Connection[] {
  const targetEndpoint = `${params.host.trim()}:${Number(params.port)}`;
  const targetUser = params.username.trim();
  return connections.filter(
    (c) =>
      c.kind === params.kind &&
      c.purpose === "direct" &&
      !c.profileId &&
      c.id !== source?.id &&
      c.endpointLabel === targetEndpoint &&
      (c.username ?? "") === targetUser &&
      c.sslMode === params.sslMode,
  );
}

export function buildProfilePayload(input: {
  source?: Connection;
  kind: ConnectorKind;
  name: string;
  host: string;
  port: string;
  username: string;
  authMode: "password" | "secret";
  password: string;
  secretRef: string;
  sslMode: string;
  probeDatabase: string;
  existingMembers: Connection[];
  candidates: Connection[];
  discoveredSelections: Record<string, string>;
  manualSelections: Record<string, string>;
  schemas: Record<string, string>;
}) {
  const mergedIds = new Set([
    ...Object.values(input.discoveredSelections).filter((v) => v && v !== "new"),
    ...Object.values(input.manualSelections).filter((v) => v && v !== "new"),
  ]);
  const selectedMembers = [
    ...input.existingMembers,
    ...input.candidates.filter((c) => mergedIds.has(c.id)),
  ];
  const databases = Object.entries(input.discoveredSelections)
    .filter(([, mode]) => mode === "new")
    .map(([db]) => db);
  const manualDatabases = Object.entries(input.manualSelections)
    .filter(([, mode]) => mode === "new")
    .map(([db]) => db);

  const schemaMap: Record<string, string> = {};
  if (connectionFamily({ kind: input.kind }) !== "mysql") {
    for (const db of [...databases, ...manualDatabases]) {
      const val = input.schemas[db]?.trim();
      if (val) schemaMap[db] = val;
    }
  }

  return {
    connection: {
      id: input.source?.id,
      kind: input.kind,
      name: input.name.trim(),
      host: input.host.trim(),
      port: Number(input.port),
      database: input.probeDatabase.trim(),
      username: input.username.trim(),
      password: input.authMode === "password" ? input.password : "",
      secretRef: input.authMode === "secret" && input.secretRef.trim() ? input.secretRef.trim() : undefined,
      sslMode: input.sslMode,
    },
    members: Object.fromEntries(selectedMembers.map((c) => [c.id, c.revision])),
    databases,
    manualDatabases,
    schemas: schemaMap,
  };
}

export function profileCapabilityNote(kind: ConnectorKind): string {
  const meta = getDirectDriverMeta(kind);
  if (meta.supportsCrossDb) {
    return `${meta.label} 新库默认开启 MCP 租户隔离。保存后请逐库核对租户字段；支持在工具中按库授权跨库查询。`;
  }
  return `${meta.label} 同实例多库共享连接凭据；各库独立执行查询（不支持跨库 JOIN），应用层租户隔离默认关闭，由数据库自身权限控制。`;
}
