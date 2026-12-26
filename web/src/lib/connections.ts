import type { Connection, ConnectorKind, SqlDialect } from "@/types/studio";

export type DialectFamily =
  | "postgresql"
  | "mysql"
  | "sqlserver"
  | "oracle"
  | "dm"
  | "clickhouse"
  | "sqlite"
  | "mongodb"
  | "kafka"
  | "s3"
  | "http"
  | "db2";

export const SUPPORTED_DIRECT_KINDS: ConnectorKind[] = [
  "postgres",
  "kingbase",
  "mysql",
  "oceanbase",
  "sqlserver",
];

export const SUPPORTED_KINDS: string[] = [
  "postgres",
  "kingbase",
  "mysql",
  "oceanbase",
  "sqlserver",
  "oracle",
  "dm",
  "clickhouse",
  "sqlite",
  "mongodb",
  "kafka",
  "s3",
  "http",
  "db2",
];

export function connectionFamily(
  c?: Pick<Connection, "kind" | "dialect"> | { kind?: string; dialect?: string } | null,
): DialectFamily | "" {
  if (!c) return "";
  switch (c.kind) {
    case "postgres":
    case "kingbase":
      return "postgresql";
    case "mysql":
    case "oceanbase":
    case "mariadb":
      return "mysql";
    case "sqlserver":
    case "mssql":
      return "sqlserver";
    case "oracle":
      return "oracle";
    case "dm":
      return "dm";
    case "clickhouse":
      return "clickhouse";
    case "sqlite":
      return "sqlite";
    case "mongodb":
      return "mongodb";
    case "kafka":
      return "kafka";
    case "s3":
      return "s3";
    case "http":
      return "http";
    case "db2":
      return "db2";
    default:
      if (c.dialect === "postgres") return "postgresql";
      if (c.dialect === "mysql") return "mysql";
      if (c.dialect === "sqlserver") return "sqlserver";
      return "";
  }
}

export function isSupportedConnectionKind(kind?: string): boolean {
  return Boolean(connectionFamily({ kind }));
}

export function familySupportsDirect(family: string): boolean {
  return family === "postgresql" || family === "mysql" || family === "sqlserver";
}

export function familySupportsDLT(family: string): boolean {
  return [
    "postgresql",
    "mysql",
    "sqlserver",
    "oracle",
    "dm",
    "clickhouse",
    "sqlite",
    "s3",
    "http",
  ].includes(family);
}

export function familySupportsOLake(family: string): boolean {
  return [
    "postgresql",
    "mysql",
    "sqlserver",
    "mongodb",
    "oracle",
    "kafka",
    "s3",
    "db2",
  ].includes(family);
}

export function isSupportedSyncConnection(
  c?: Pick<Connection, "kind" | "dialect" | "allowSync" | "allowDirectQuery"> | null,
): boolean {
  const family = connectionFamily(c);
  return Boolean(
    c &&
      c.allowSync === true &&
      c.allowDirectQuery !== true &&
      (familySupportsDLT(family) || familySupportsOLake(family)),
  );
}

export function familyLabel(family: string): string {
  switch (family) {
    case "postgresql":
      return "PostgreSQL";
    case "mysql":
      return "MySQL";
    case "sqlserver":
      return "SQL Server";
    case "oracle":
      return "Oracle";
    case "dm":
      return "达梦 DM";
    case "clickhouse":
      return "ClickHouse";
    case "sqlite":
      return "SQLite";
    case "mongodb":
      return "MongoDB";
    case "kafka":
      return "Kafka";
    case "s3":
      return "S3 对象存储";
    case "http":
      return "HTTP / REST API";
    case "db2":
      return "IBM DB2";
    default:
      return family || "未接入";
  }
}

export function defaultSchemaForConnection(
  c?: Pick<Connection, "kind" | "dialect" | "schema" | "database"> | null,
): string {
  if (!c) return "";
  const family = connectionFamily(c);
  if (c.schema?.trim()) return c.schema.trim();
  if (family === "postgresql") return "public";
  if (family === "sqlserver") return "dbo";
  if (family === "mysql") return c.database?.trim() || "";
  if (family === "clickhouse") return "default";
  if (family === "sqlite") return "main";
  return "";
}

export function quoteIdent(dialect: SqlDialect | string, name: string): string {
  if (dialect === "mysql") return "`" + name.replaceAll("`", "``") + "`";
  if (dialect === "sqlserver") return "[" + name.replaceAll("]", "]]") + "]";
  return '"' + name.replaceAll('"', '""') + '"';
}

export function defaultTlsForKind(kind?: string): string {
  const family = connectionFamily({ kind });
  return family === "sqlserver" || family === "s3" || family === "http" ? "require" : "prefer";
}

export function tlsModesForKind(kind?: string): string[] {
  return connectionFamily({ kind }) === "sqlserver"
    ? ["require", "verify-full", "disable"]
    : ["prefer", "require", "verify-ca", "verify-full", "disable"];
}

export function secretRefEnvName(kind?: string): string {
  switch (kind) {
    case "mysql":
      return "env:ADS_MYSQL_PASSWORD";
    case "oceanbase":
      return "env:ADS_OCEANBASE_PASSWORD";
    case "kingbase":
      return "env:ADS_KINGBASE_PASSWORD";
    case "sqlserver":
      return "env:ADS_MSSQL_PASSWORD";
    case "oracle":
      return "env:ADS_ORACLE_PASSWORD";
    case "dm":
      return "env:ADS_DM_PASSWORD";
    case "clickhouse":
      return "env:ADS_CLICKHOUSE_PASSWORD";
    case "mongodb":
      return "env:ADS_MONGODB_PASSWORD";
    case "kafka":
      return "env:ADS_KAFKA_PASSWORD";
    case "s3":
      return "env:ADS_S3_SECRET_KEY";
    case "http":
      return "env:ADS_HTTP_TOKEN";
    case "db2":
      return "env:ADS_DB2_PASSWORD";
    default:
      return "env:ADS_PG_PASSWORD";
  }
}
