import { useMemo, useRef, useState } from "react";
import { ChevronDown, Check, Grid2X2, List, Search } from "lucide-react";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { toast } from "sonner";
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
import {TenantSettings,detect} from "./tenant-settings";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Pick } from "@/components/workbench";
import { DbIcon } from "@/components/db-icon";
import { useStudio } from "@/lib/store";
import { api } from "@/lib/api";
import { defaultTlsForKind, tlsModesForKind } from "@/lib/connections";
import { id } from "@/lib/query";
import { cn } from "@/lib/utils";
import type { Connection, ConnectorKind, SqlDialect } from "@/types/studio";

type CategoryId = "all" | "relational" | "domestic" | "cdc" | "nosql" | "streaming" | "storage" | "api";

const CATEGORIES: { id: CategoryId; label: string }[] = [
  { id: "all", label: "全部" },
  { id: "relational", label: "关系型" },
  { id: "domestic", label: "国产信创" },
  { id: "streaming", label: "消息流" },
  { id: "nosql", label: "文档 / NoSQL" },
  { id: "storage", label: "对象存储" },
  { id: "api", label: "API 服务" },
  { id: "cdc", label: "支持 CDC" },
];

type Driver = {
  kind: ConnectorKind;
  label: string;
  port: number;
  dialect: SqlDialect;
  family?: string;
  production?: boolean;
  supportsDirect?: boolean;
  supportsDLT?: boolean;
  supportsOLake?: boolean;
  compatibility?: boolean;
  boundary?: string;
  bridge?: boolean;
  directOnly?: boolean;
  categories: Exclude<CategoryId, "all">[];
  aliases: string[];
  capability: string;
};

const drivers: Driver[] = [
  {
    kind: "mysql",
    label: "MySQL / MariaDB",
    port: 3306,
    dialect: "mysql",
    family: "mysql",
    production: true,
    supportsDirect: true,
    supportsDLT: true,
    supportsOLake: true,
    categories: ["relational", "cdc"],
    aliases: ["mariadb", "mysql", "maria", "innodb"],
    capability: "直连 / dlt 同步 / OLake CDC",
    boundary: "覆盖 MySQL 与 MariaDB 通用协议；驱动特有函数与专属 DDL 未做专门适配",
  },
  {
    kind: "postgres",
    label: "PostgreSQL",
    port: 5432,
    dialect: "postgres",
    family: "postgresql",
    production: true,
    supportsDirect: true,
    supportsDLT: true,
    supportsOLake: true,
    categories: ["relational", "cdc"],
    aliases: ["pg", "pgsql", "postgres", "postgresql"],
    capability: "直连 / dlt 同步 / OLake CDC",
  },
  {
    kind: "kingbase",
    label: "Kingbase / 人大金仓",
    port: 54321,
    dialect: "postgres",
    family: "postgresql",
    production: true,
    supportsDirect: true,
    supportsDLT: true,
    supportsOLake: true,
    compatibility: true,
    categories: ["relational", "domestic", "cdc"],
    aliases: ["kingbase", "kes", "kb", "金仓", "人大金仓", "国产"],
    capability: "PG 兼容 · 直连 / dlt / OLake CDC",
    boundary: "仅支持 Kingbase PostgreSQL 兼容模式；Oracle 兼容语法未接入",
  },
  {
    kind: "oceanbase",
    label: "OceanBase（MySQL 模式）",
    port: 2881,
    dialect: "mysql",
    family: "mysql",
    production: true,
    supportsDirect: true,
    supportsDLT: true,
    supportsOLake: true,
    compatibility: true,
    categories: ["relational", "domestic", "cdc"],
    aliases: ["ob", "oceanbase", "国产", "分布式", "mysql 模式"],
    capability: "MySQL 兼容 · 直连 / dlt / OLake CDC",
    boundary: "仅支持 OceanBase MySQL 模式；Oracle 模式与专属系统视图未接入",
  },
  {
    kind: "sqlserver",
    label: "SQL Server",
    port: 1433,
    dialect: "sqlserver",
    family: "sqlserver",
    production: true,
    supportsDirect: true,
    supportsDLT: true,
    supportsOLake: true,
    categories: ["relational", "cdc"],
    aliases: ["mssql", "sqlserver", "sql server", "ms"],
    capability: "直连 / dlt 同步 / OLake CDC",
    boundary: "直连强制校验只读账号；dlt 暂不支持 verify-full；CDC 复用 OLake Go mssql 驱动",
  },
  {
    kind: "kafka",
    label: "Apache Kafka",
    port: 9092,
    dialect: "kafka",
    family: "kafka",
    production: true,
    supportsOLake: true,
    categories: ["streaming", "cdc"],
    aliases: ["kafka", "mq", "stream", "topic", "消息", "流式"],
    capability: "仅入仓 · OLake Go kafka 驱动",
    boundary: "适配层已接入；需镜像编译 OLAKE_DRIVERS 包含 kafka（不支持分析直连）",
  },
  {
    kind: "mongodb",
    label: "MongoDB",
    port: 27017,
    dialect: "mongodb",
    family: "mongodb",
    production: true,
    supportsOLake: true,
    categories: ["nosql", "cdc"],
    aliases: ["mongo", "mongodb", "nosql", "文档", "change stream"],
    capability: "仅入仓 · OLake Go mongodb CDC",
    boundary: "适配层已接入；需镜像编译 OLAKE_DRIVERS 包含 mongodb（不支持分析直连）",
  },
  {
    kind: "oracle",
    label: "Oracle",
    port: 1521,
    dialect: "oracle",
    family: "oracle",
    production: true,
    supportsDLT: true,
    supportsOLake: true,
    categories: ["relational", "cdc"],
    aliases: ["oracle", "ora"],
    capability: "仅入仓 · dlt / OLake Go oracle",
    boundary: "适配层已接入（dlt 需 python-oracledb，OLake 需编译 oracle 驱动；未开放直连）",
  },
  {
    kind: "s3",
    label: "S3 / RustFS / MinIO",
    port: 443,
    dialect: "s3",
    family: "s3",
    production: true,
    supportsDLT: true,
    supportsOLake: true,
    categories: ["storage", "cdc"],
    aliases: ["s3", "minio", "rustfs", "oss", "对象存储", "parquet", "csv"],
    capability: "仅入仓 · dlt filesystem / OLake s3",
    boundary: "dlt 内置零依赖可扫 CSV / JSONL / Parquet；Database 填 Bucket 名，Schema 填前缀",
  },
  {
    kind: "http",
    label: "HTTP / REST API",
    port: 443,
    dialect: "http",
    family: "http",
    production: true,
    supportsDLT: true,
    categories: ["api"],
    aliases: ["http", "https", "rest", "api", "接口", "openapi"],
    capability: "仅入仓 · dlt rest_api（零依赖）",
    boundary: "基于 dlt 内置声明式 rest_api 源接入，支持分页与 Bearer / Basic 鉴权",
  },
  {
    kind: "clickhouse",
    label: "ClickHouse",
    port: 8123,
    dialect: "clickhouse",
    family: "clickhouse",
    production: true,
    supportsDLT: true,
    categories: ["relational"],
    aliases: ["ck", "clickhouse", "olap"],
    capability: "仅入仓 · dlt clickhouse+http",
    boundary: "适配层已接入（需按需安装 clickhouse-sqlalchemy；未开放直连）",
  },
  {
    kind: "sqlite",
    label: "SQLite",
    port: 0,
    dialect: "sqlite",
    family: "sqlite",
    production: true,
    supportsDLT: true,
    categories: ["relational", "storage"],
    aliases: ["sqlite", "sqlite3", "db", "文件"],
    capability: "仅入仓 · dlt 只读 URI",
    boundary: "适配层已接入；Database 填服务器可访问的 SQLite 文件绝对路径",
  },
  {
    kind: "dm",
    label: "达梦 DM8",
    port: 5236,
    dialect: "dm",
    family: "dm",
    production: true,
    supportsDLT: true,
    categories: ["relational", "domestic"],
    aliases: ["dm", "dm8", "dameng", "达梦", "国产"],
    capability: "仅入仓 · dlt dmPython",
    boundary: "适配层已接入（需按需安装 dmPython / sqlalchemy_dm；未开放直连）",
  },
  {
    kind: "db2",
    label: "IBM DB2",
    port: 50000,
    dialect: "db2",
    family: "db2",
    production: true,
    supportsOLake: true,
    categories: ["relational", "cdc"],
    aliases: ["db2", "ibm"],
    capability: "仅入仓 · OLake Go db2 驱动",
    boundary: "适配层已接入；需镜像编译 OLAKE_DRIVERS 包含 db2（不支持分析直连）",
  },
  {
    kind: "redis",
    label: "Redis / Valkey（原型·未接入）",
    port: 6379,
    dialect: "redis",
    directOnly: true,
    categories: ["nosql"],
    aliases: ["redis", "valkey", "kv", "cache", "缓存", "键值"],
    capability: "原型目录 · 未接入真实执行",
  },
];

// 外部数据源分为两类：分析直连（只读 SQL / MCP，数据库必填）与同步入仓（数据库可选）
export const driverName = (kind: ConnectorKind) => drivers.find((x) => x.kind === kind)?.label ?? kind;

type Props = {
  existing?: Connection;
  purpose?: "cdc_database" | "single_table_batch";
  /** 数据源页显式选择的用途：分析直连 / 同步入仓 */
  usage?: "analytics" | "sync";
  onClose: () => void;
  onSaved?: (c: Connection) => void;
};

export function ConnectionDialog(props: Props) {
  const { production } = useStudio();
  const [driver, choose] = useState(drivers.find((d) => d.kind === props.existing?.kind));
  const [pickedKind, setPickedKind] = useState<ConnectorKind | undefined>(props.existing?.kind);
  const [category, setCategory] = useState<CategoryId>("all");
  const [searchText, setSearchText] = useState("");
  const [view, setView] = useState<"grid" | "list">("grid");
  const listRef = useRef<HTMLDivElement>(null);

  const availableDrivers = useMemo(() => {
    if (production) {
      const prod = drivers.filter((d) => d.production === true);
      if (props.usage === "analytics") return prod.filter((d) => d.supportsDirect === true);
      if (props.usage === "sync" || props.purpose) return prod.filter((d) => d.supportsDLT || d.supportsOLake);
      return prod;
    }
    if (props.usage === "analytics") return drivers;
    if (props.usage === "sync") return drivers.filter((d) => !d.directOnly);
    return drivers.filter((d) => !props.purpose || !d.directOnly);
  }, [production, props.purpose, props.usage]);

  const visibleCategories = useMemo(
    () =>
      CATEGORIES.filter((cat) => !(props.usage === "analytics" && cat.id === "cdc"))
        .map((cat) => ({
          ...cat,
          count:
            cat.id === "all"
              ? availableDrivers.length
              : availableDrivers.filter((d) => d.categories.includes(cat.id as Exclude<CategoryId, "all">))
                  .length,
        }))
        .filter((cat) => cat.id === "all" || cat.count > 0),
    [availableDrivers, props.usage],
  );

  const normalizedQuery = searchText.trim().toLowerCase();
  const filteredDrivers = useMemo(() => {
    if (normalizedQuery) {
      return availableDrivers.filter((d) =>
        [d.label, d.kind, d.capability, ...d.aliases].join(" ").toLowerCase().includes(normalizedQuery),
      );
    }
    if (category === "all") return availableDrivers;
    return availableDrivers.filter((d) => d.categories.includes(category));
  }, [availableDrivers, category, normalizedQuery]);

  const pickedDriver = availableDrivers.find((d) => d.kind === pickedKind);
  const pickedVisible = Boolean(pickedDriver && filteredDrivers.some((d) => d.kind === pickedDriver.kind));

  function handleListKey(e: React.KeyboardEvent<HTMLDivElement>) {
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(e.key)) return;
    const cards = Array.from(listRef.current?.querySelectorAll<HTMLButtonElement>("[data-driver-card]") ?? []);
    if (!cards.length) return;
    e.preventDefault();
    const current = cards.indexOf(document.activeElement as HTMLButtonElement);
    const cols = view === "grid" ? getComputedStyle(e.currentTarget).gridTemplateColumns.split(" ").length : 1;
    const step = e.key === "ArrowDown" ? cols : e.key === "ArrowUp" ? -cols : e.key === "ArrowLeft" ? -1 : 1;
    const next = Math.max(0, Math.min(cards.length - 1, (current < 0 ? 0 : current) + step));
    cards[next]?.focus();
  }

  const directMysql = production && driver?.dialect === "mysql" &&
    (props.existing ? props.existing.allowDirectQuery : !props.purpose && props.usage !== "sync" && driver.supportsDirect);
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) props.onClose();
      }}
    >
      <DialogContent
        className={cn(
          directMysql
            ? "max-h-[94dvh] grid-rows-[auto_minmax(0,1fr)_auto] gap-0 overflow-hidden p-0 sm:max-w-2xl lg:has-[section[data-isolation=on]]:max-w-[min(1160px,94vw)]"
            : cn("max-h-[90dvh] overflow-y-auto", driver ? "sm:max-w-lg" : "sm:max-w-3xl"),
        )}
      >
        <DialogHeader className={directMysql ? "border-b px-6 py-4 text-left" : undefined}>
          <DialogTitle className={cn("flex flex-wrap items-center gap-2", directMysql && "text-lg font-semibold")}>
            {driver && <DbIcon kind={driver.kind} size="sm" />}
            <span>
              {props.existing ? "编辑数据源" : "添加数据源"}
              {driver ? " · " + driver.label : ""}
            </span>
            {driver && !props.existing && (
              <Button
                variant="link"
                size="xs"
                className="ml-auto mr-5 h-auto p-0"
                onClick={() => {
                  setPickedKind(driver.kind);
                  choose(undefined);
                }}
              >
                更换类型
              </Button>
            )}
          </DialogTitle>
          <DialogDescription className={directMysql ? "text-[13px] leading-5" : undefined}>
            {directMysql ? "分析直连 · SQL 与 MCP 工具只读访问指定数据库" : driver
              ? production
                ? props.usage === "analytics"
                  ? "分析直连数据源：支持 PostgreSQL/Kingbase、MySQL/MariaDB/OceanBase、SQL Server，只读 SQL 与 MCP 工具，必须指定数据库。"
                  : "同步数据源：基于 dlt 1.34.0 / OLake Go v1.3.2 统一适配层入仓至 DuckLake，不直接暴露为 MCP 直连工具。"
                : props.usage === "analytics"
                  ? "分析直连数据源：用于只读 SQL 查询与 MCP 工具，必须指定数据库。"
                  : props.usage === "sync" || props.purpose
                    ? "同步数据源：仅用于数据集成选表与入仓，不暴露为 MCP 工具。"
                    : "仅模拟连接，请勿输入真实凭据。"
              : production
                ? props.usage === "analytics"
                  ? "分析直连支持 5 类具备 Go 只读驱动的关系型数据库；其他数据源请切换至「同步数据源」通过 dlt / OLake 入仓。"
                  : "同步数据源已接入 14 类统一适配源（关系型、国产信创、Kafka、MongoDB、Oracle、S3、HTTP、ClickHouse、SQLite、达梦、DB2）。CSV / Excel 请从「文件导入」上传。"
                : props.usage === "analytics"
                  ? "原型目录：选择分析直连数据库或服务（只读 SQL / MCP 工具）。"
                  : props.usage === "sync"
                    ? "原型目录：选择用于数据同步入仓的数据库或服务。"
                    : props.purpose
                      ? "按分类筛选展示数据源。"
                      : "原型目录：按分类选择外部数据库或服务；带「原型·未接入」标记的项仅用于原型演示。"}
          </DialogDescription>
        </DialogHeader>
        {driver ? (
          <Form {...props} driver={driver} back={() => choose(undefined)} />
        ) : (
          <div className="space-y-3">
            {/* Search & View Toggle Toolbar */}
            <div className="flex flex-wrap items-center gap-2 border-b pb-3">
              <div className="relative min-w-52 flex-1">
                <Search
                  className="pointer-events-none absolute top-1/2 left-2.5 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                  aria-hidden="true"
                />
                <Input
                  autoFocus
                  aria-label="搜索数据源类型"
                  className="pl-8"
                  value={searchText}
                  onChange={(e) => setSearchText(e.target.value)}
                  placeholder="搜索数据库或服务（中文、英文、别名如 pg / dm / api）"
                />
              </div>
              <div
                className="inline-flex shrink-0 items-center gap-0.5 rounded-lg border bg-muted/60 p-0.5"
                role="group"
                aria-label="视图切换"
              >
                <Button
                  type="button"
                  size="icon-xs"
                  variant={view === "grid" ? "secondary" : "ghost"}
                  aria-label="网格视图"
                  aria-pressed={view === "grid"}
                  onClick={() => setView("grid")}
                >
                  <Grid2X2 className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  size="icon-xs"
                  variant={view === "list" ? "secondary" : "ghost"}
                  aria-label="列表视图"
                  aria-pressed={view === "list"}
                  onClick={() => setView("list")}
                >
                  <List className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>

            {/* Category Filter Tabs */}
            <Tabs
              value={normalizedQuery ? "" : category}
              onValueChange={(v) => {
                if (!v) return;
                setCategory(v as CategoryId);
                setSearchText("");
              }}
            >
              <TabsList className="w-full flex-wrap justify-start gap-1 bg-transparent p-0 group-data-horizontal/tabs:h-auto" aria-label="数据源分类">
                {visibleCategories.map((cat) => (
                  <TabsTrigger
                    key={cat.id}
                    value={cat.id}
                    className="h-8 shrink-0 gap-1.5 whitespace-nowrap rounded-lg border-transparent px-2.5 text-[13px] text-muted-foreground hover:bg-muted hover:text-foreground data-[state=active]:bg-teal-600/12 data-[state=active]:font-medium data-[state=active]:text-teal-800 data-[state=active]:shadow-none dark:data-[state=active]:text-teal-300"
                  >
                    <span>{cat.label}</span>
                    <span className="text-[12px] opacity-70 tabular-nums">{cat.count}</span>
                  </TabsTrigger>
                ))}
              </TabsList>
            </Tabs>

            {/* Grid / List Cards */}
            <div
              ref={listRef}
              role="listbox"
              aria-label="数据源类型"
              onKeyDown={handleListKey}
              className={cn(
                "min-h-[220px] max-h-[340px] overflow-y-auto pr-0.5",
                view === "grid"
                  ? "grid content-start gap-2.5 sm:grid-cols-2 md:grid-cols-3"
                  : "flex flex-col gap-1.5",
              )}
            >
              {filteredDrivers.map((d) => {
                const selected = pickedKind === d.kind;
                return (
                  <button
                    key={d.kind}
                    type="button"
                    role="option"
                    data-driver-card
                    aria-selected={selected}
                    onClick={() => setPickedKind(d.kind)}
                    onDoubleClick={() => choose(d)}
                    className={cn(
                      "group relative rounded-xl border text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring",
                      selected
                        ? "border-teal-600 bg-teal-600/8 shadow-[inset_0_0_0_1px_rgb(13_148_136/0.55)]"
                        : "bg-card hover:border-teal-600/45 hover:bg-muted/35",
                      view === "grid"
                        ? "flex min-h-[78px] items-center gap-3 p-3"
                        : "flex items-center gap-3 px-3 py-2.5",
                    )}
                  >
                    <DbIcon kind={d.kind} size={view === "grid" ? "md" : "sm"} />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[13px] font-semibold text-foreground">{d.label}</div>
                      <div className="mt-0.5 flex items-center gap-1.5 text-[12px] text-muted-foreground">
                        <span
                          className={cn(
                            "h-1.5 w-1.5 shrink-0 rounded-full",
                            d.production
                              ? "bg-emerald-500"
                              : d.bridge
                                ? "bg-amber-500"
                                : "bg-sky-500/80",
                          )}
                        />
                        <span className="truncate">{d.capability}</span>
                      </div>
                    </div>
                    {selected && (
                      <span
                        className={cn(
                          "inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-teal-600 text-white",
                          view === "grid" && "absolute top-2 right-2",
                        )}
                      >
                        <Check className="h-2.5 w-2.5 stroke-[3]" />
                      </span>
                    )}
                  </button>
                );
              })}

              {!filteredDrivers.length && (
                <div className="col-span-full flex flex-col items-center justify-center gap-2.5 py-10 text-center text-[13px] text-muted-foreground">
                  <span>没有匹配的数据源类型</span>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setSearchText("");
                      setCategory("all");
                    }}
                  >
                    清空筛选
                  </Button>
                </div>
              )}
            </div>

            {/* Footer Selection Bar */}
            <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-3">
              <div className="flex min-w-0 items-center gap-2 text-[13px]">
                {pickedDriver ? (
                  <>
                    <DbIcon kind={pickedDriver.kind} size="sm" />
                    <span className="text-muted-foreground">已选择</span>
                    <strong className="truncate font-semibold">{pickedDriver.label}</strong>
                    {!pickedVisible && (
                      <span className="text-[12px] text-muted-foreground">（不在当前筛选中）</span>
                    )}
                  </>
                ) : (
                  <span className="text-muted-foreground">请选择一个数据源类型</span>
                )}
              </div>
              <div className="flex items-center gap-2">
                <Button size="sm" variant="outline" onClick={props.onClose}>
                  取消
                </Button>
                <Button
                  size="sm"
                  disabled={!pickedDriver}
                  onClick={() => pickedDriver && choose(pickedDriver)}
                >
                  下一步 →
                </Button>
              </div>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
type ConnectorFormMeta = {
  hostLabel?: string;
  hostPlaceholder?: string;
  hostRequired?: boolean;
  showHost?: boolean;
  showPort?: boolean;
  portLabel?: string;
  dbLabel?: string;
  dbPlaceholder?: string;
  dbRequired?: boolean;
  showDb?: boolean;
  showSchemaInMain?: boolean;
  schemaLabel?: string;
  schemaPlaceholder?: string;
  showAuth?: boolean;
  userLabel?: string;
  userPlaceholder?: string;
  userRequired?: boolean;
  passLabel?: string;
  passPlaceholder?: string;
  helperNote?: string;
  showPool?: boolean;
  showSSL?: boolean;
  showSSH?: boolean;
};

function getConnectorFormMeta(kind: ConnectorKind, production: boolean, isDirect: boolean): ConnectorFormMeta {
  switch (kind) {
    case "kafka":
      return {
        showHost: true,
        hostLabel: "Bootstrap Server",
        hostPlaceholder: "如 kafka-1.internal（单 Broker 主机名或 IP）",
        hostRequired: true,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: "Consumer Group ID（选填）",
        dbPlaceholder: "如 ads-cdc-orders",
        dbRequired: false,
        showAuth: true,
        userLabel: "SASL 用户名（选填）",
        userPlaceholder: "留空则不启用 SASL 认证",
        userRequired: false,
        passLabel: "SASL 密码（选填）",
        passPlaceholder: "留空则不启用 SASL 认证（填写后服务端加密保存）",
        helperNote: "Topic 名称、起始位点与字段映射在新建 CDC / 同步任务时配置；当前适配 OLake Go kafka 驱动（SASL_SSL / PLAIN）。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    case "mongodb":
      return {
        showHost: true,
        hostLabel: "主机",
        hostPlaceholder: "如 mongo.internal",
        hostRequired: true,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: "数据库名",
        dbPlaceholder: "如 app_mongo",
        dbRequired: true,
        showAuth: true,
        userLabel: "用户名（选填）",
        userPlaceholder: "无认证环境可留空",
        userRequired: false,
        passLabel: "密码（选填）",
        passPlaceholder: "服务端加密保存",
        helperNote: "集合（Collection）在新建同步 / CDC 任务时填写；需目标 MongoDB 启用副本集以支持 Change Streams。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    case "s3":
      return {
        showHost: true,
        hostLabel: "Endpoint 主机（选填）",
        hostPlaceholder: "如 rustfs.internal 或 minio.internal（AWS S3 留空）",
        hostRequired: false,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: "Bucket 名称",
        dbPlaceholder: "如 ads-raw-data",
        dbRequired: true,
        showSchemaInMain: true,
        schemaLabel: "路径前缀（选填）",
        schemaPlaceholder: "如 orders/2026/",
        showAuth: true,
        userLabel: "Access Key ID（选填）",
        userPlaceholder: "公开桶可留空",
        userRequired: false,
        passLabel: "Secret Access Key（选填）",
        passPlaceholder: "服务端加密保存",
        helperNote: "文件匹配规则（如 *.parquet / *.csv / *.jsonl）在新建同步任务时填写；HTTP 明文 MinIO/RustFS 请在高级设置将 TLS 设为 disable。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    case "http":
      return {
        showHost: true,
        hostLabel: "Base URL",
        hostPlaceholder: "https://api.example.com/v1",
        hostRequired: true,
        showPort: false,
        showDb: false,
        showAuth: false,
        helperNote: "具体接口路径、主键字段在同步任务中配置；认证凭证由服务端加密保存，供 dlt rest_api 运行时注入。",
        showPool: false,
        showSSL: false,
        showSSH: false,
      };
    case "sqlite":
      return {
        showHost: false,
        showPort: false,
        showDb: true,
        dbLabel: "SQLite 文件绝对路径",
        dbPlaceholder: "如 /data/external/app.db",
        dbRequired: true,
        showAuth: false,
        schemaLabel: "默认 Schema",
        schemaPlaceholder: "main",
        helperNote: "以只读 URI（mode=ro）打开服务端容器可访问的 SQLite 数据库文件，无需账号密码。",
        showPool: false,
        showSSL: false,
        showSSH: false,
      };
    case "oracle":
      return {
        showHost: true,
        hostLabel: "主机",
        hostPlaceholder: "如 oracle.internal",
        hostRequired: true,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: "Service Name",
        dbPlaceholder: "如 ORCL 或 FREEPDB1",
        dbRequired: true,
        showAuth: true,
        userLabel: "用户名",
        userPlaceholder: "只读账号",
        userRequired: true,
        passLabel: "密码",
        passPlaceholder: "Oracle 密码（服务端加密保存）",
        schemaLabel: "默认 Schema",
        schemaPlaceholder: "如 APP_OWNER",
        helperNote: "dlt 离线同步使用 python-oracledb thin 模式（免 Instant Client）；CDC 使用 OLake Go oracle 驱动。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    case "dm":
      return {
        showHost: true,
        hostLabel: "主机",
        hostPlaceholder: "如 dm8.internal",
        hostRequired: true,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: "数据库 / 实例名",
        dbPlaceholder: "如 DAMENG",
        dbRequired: true,
        showAuth: true,
        userLabel: "用户名",
        userPlaceholder: "只读账号",
        userRequired: true,
        passLabel: "密码",
        passPlaceholder: "达梦密码（服务端加密保存）",
        schemaLabel: "默认 Schema",
        schemaPlaceholder: "留空则使用登录用户默认模式",
        helperNote: "dlt 同步需运行环境按需安装 dmPython 与 sqlalchemy_dm 驱动。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    case "clickhouse":
      return {
        showHost: true,
        hostLabel: "主机",
        hostPlaceholder: "如 clickhouse.internal",
        hostRequired: true,
        showPort: true,
        portLabel: "HTTP 端口",
        showDb: true,
        dbLabel: "数据库名",
        dbPlaceholder: "default",
        dbRequired: true,
        showAuth: true,
        userLabel: "用户名",
        userPlaceholder: "default",
        userRequired: false,
        passLabel: "密码（选填）",
        passPlaceholder: "ClickHouse 密码（服务端加密保存）",
        schemaLabel: "默认 Schema",
        schemaPlaceholder: "default",
        helperNote: "通过 dlt SQLAlchemy clickhouse+http 接入（需运行环境按需安装 clickhouse-sqlalchemy）。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    case "db2":
      return {
        showHost: true,
        hostLabel: "主机",
        hostPlaceholder: "如 db2.internal",
        hostRequired: true,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: "数据库名",
        dbPlaceholder: "如 SAMPLE",
        dbRequired: true,
        showAuth: true,
        userLabel: "用户名",
        userPlaceholder: "db2inst1",
        userRequired: true,
        passLabel: "密码",
        passPlaceholder: "DB2 密码（服务端加密保存）",
        schemaLabel: "默认 Schema",
        schemaPlaceholder: "可选",
        helperNote: "仅支持 OLake Go db2 驱动入仓；需镜像构建参数 OLAKE_DRIVERS 包含 db2。",
        showPool: false,
        showSSL: true,
        showSSH: false,
      };
    default:
      return {
        showHost: true,
        hostLabel: "主机",
        hostPlaceholder: "如 db.internal",
        hostRequired: true,
        showPort: true,
        portLabel: "端口",
        showDb: true,
        dbLabel: kind === "redis" ? "数据库编号（默认 0）" : production || isDirect ? "数据库 / 服务名" : "默认数据库（选填）",
        dbPlaceholder: kind === "redis" ? "0" : "如 erp_core",
        dbRequired: production || isDirect,
        showAuth: true,
        userLabel: "用户名",
        userPlaceholder: "只读账号",
        userRequired: production || isDirect,
        passLabel: "密码",
        passPlaceholder: "数据库密码（服务端加密保存）",
        schemaLabel: "默认 Schema",
        schemaPlaceholder: kind === "sqlserver" ? "dbo" : kind === "postgres" || kind === "kingbase" ? "public" : "留空使用数据库名",
        helperNote: isDirect
          ? "分析直连仅用于只读 SQL 与 MCP 工具，必须指定数据库，SQL 在连接绑定的库中执行。"
          : "同步任务从指定数据库选表，建议使用该连接的只读账号。",
        showPool: true,
        showSSL: true,
        showSSH: true,
      };
  }
}

function Form({
  driver: d,
  existing: c,
  purpose,
  usage,
  onSaved,
  onClose,
  back,
}: Props & { driver: Driver; back: () => void }) {
  const { workspace: w, dispatch, production, refreshWorkspace } = useStudio();
  const http = d.kind === "http";
  const isSQLite = d.kind === "sqlite";
  const isS3 = d.kind === "s3";
  const sql = Boolean(d.supportsDirect);
  const initialMode: "direct" | "sync" = c
    ? c.allowDirectQuery
      ? "direct"
      : "sync"
    : purpose || usage === "sync" || !d.supportsDirect
      ? "sync"
      : "direct";
  const direct = initialMode === "direct";
  const sync = initialMode === "sync";
  const meta = getConnectorFormMeta(d.kind, production, direct);

  const [name, setName] = useState(c?.name ?? d.kind + "_prod");
  const [host, setHost] = useState(() => {
    if (c) {
      if (http) return c.endpointLabel;
      if (isSQLite) return "";
      if (isS3) return c.endpointLabel.replace(/^s3:\/\/[^/]+\/?.*$/, "").replace(/:\d+$/, "");
      return c.endpointLabel.replace(/:\d+$/, "");
    }
    return "";
  });
  const [port, setPort] = useState(() => {
    if (c) {
      const m = c.endpointLabel.match(/:(\d+)$/);
      if (m) return m[1];
    }
    return d.port > 0 ? String(d.port) : "";
  });
  const [db, setDb] = useState(
    c?.database ?? (d.kind === "redis" ? "0" : ""),
  );
  const [schema, setSchema] = useState(
    c?.schema ??
      (d.dialect === "postgres" ? "public" : d.dialect === "sqlserver" ? "dbo" : d.kind === "clickhouse" ? "default" : isSQLite ? "main" : ""),
  );
  const [user, setUser] = useState(c?.username ?? "");
  const [ssl, setSsl] = useState(c?.sslMode ?? defaultTlsForKind(d.kind)),
    [pool, setPool] = useState(String(c?.poolSize ?? 8)),
    [timeout, setTimeout] = useState(String(c?.queryTimeoutSec ?? 15));
  const [ssh, setSsh] = useState(c?.sshTunnel ?? false),
    [jump, setJump] = useState(c?.sshHost ?? "");
  const [bridge, setBridge] = useState(c?.bridgeUrl ?? "http://jdbc-bridge:9100"),
    [jar, setJar] = useState(c?.jdbcDriver ?? "");
  const [auth, setAuth] = useState(c?.httpAuth ?? "bearer"),
    [tested, test] = useState(false);
  const [password, setPassword] = useState("");
  const [policy,setPolicy]=useState<NonNullable<Connection["tenantPolicy"]>>({
 crossDatabaseConnections:c?.tenantPolicy?.crossDatabaseConnections,
 enabled:c?.tenantPolicy?.enabled??false,defaultColumn:c?.tenantPolicy?.defaultColumn||"tenant_id",columnAliases:c?.tenantPolicy?.columnAliases??[],publicTables:c?.tenantPolicy?.publicTables??[],tableOverrides:c?.tenantPolicy?.tableOverrides??{}
 });
 const mysqlDirect=production&&direct&&d.dialect==="mysql";
 const [testedTables, setTestedTables] = useState<Connection["tables"]>(c?.tables ?? []);
  const [testing, setTesting] = useState(false);
  const tools = w.tools.filter((t) => t.connectionId === c?.id),
    pipes = w.pipelines.filter((p) => p.sourceId === c?.id);

  function computeEndpointLabel(): string {
    if (http) return host.trim();
    if (isSQLite) return db.trim();
    if (isS3) {
      const prefix = schema.trim().replace(/^\/+/, "");
      return `s3://${db.trim()}${prefix ? "/" + prefix : ""}`;
    }
    return host.trim() && port.trim() ? `${host.trim()}:${port.trim()}` : host.trim();
  }

  function validate() {
    if (
      !name.trim() ||
      w.connections.some((x) => x.id !== c?.id && x.name.toLowerCase() === name.trim().toLowerCase())
    )
      return "请填写唯一的连接名称";
    if (meta.showHost && meta.hostRequired && !host.trim())
      return `请填写${meta.hostLabel || "主机地址"}`;
    if (meta.showPort && port.trim() && (!/^\d+$/.test(port) || +port < 1 || +port > 65535))
      return "端口需在 1-65535 之间";
    if (meta.showPort && meta.hostRequired && !port.trim())
      return "请填写有效端口";
    if (http) {
      try {
        const u = new URL(host);
        if (!["http:", "https:"].includes(u.protocol) || u.username || u.password || u.search || u.hash)
          throw Error();
      } catch {
        return "请填写不含凭据和参数的 HTTP / HTTPS Base URL";
      }
    } else if (meta.showHost && host.trim() && !isS3 && /[@/?#\s]/.test(host)) {
      return `${meta.hostLabel || "主机"}仅填写域名或 IP`;
    }
    if (meta.showDb && meta.dbRequired && !db.trim())
      return `请填写${meta.dbLabel || "数据库名"}`;
    if (meta.showAuth && meta.userRequired && !user.trim())
      return `请填写${meta.userLabel || "用户名"}`;
    if (http && auth === "basic" && !user.trim())
      return "Basic Auth 请填写用户名";
    if (!Number.isInteger(+timeout) || +timeout < 1 || (meta.showPool && (!Number.isInteger(+pool) || +pool < 1)))
      return "请检查连接池与超时";
    if (meta.showSSH && ssh && !jump.trim()) return "请填写跳板机地址";
  }

  function submit() {
    const error = validate();
    if (error) return toast.error(error);
    const tableSchema =
      schema.trim() ||
      (d.dialect === "postgres" ? "public" : d.dialect === "sqlserver" ? "dbo" : isSQLite ? "main" : d.kind === "clickhouse" ? "default" : "");
    const next: Connection = {
      ...c,
      id: c?.id ?? id(),
      name: name.trim(),
      kind: d.kind,
      role: "source",
      dialect: d.dialect,
      endpointLabel: computeEndpointLabel(),
      database: http ? undefined : db.trim() || (d.kind === "redis" ? "0" : undefined),
      schema: tableSchema || undefined,
      username: http && auth !== "basic" ? "" : user.trim(),
      allowDirectQuery: direct,
      allowSync: sync,
      readOnly: true,
      status: tested ? "connected" : (c?.status ?? "standby"),
      lastCheckedAt: tested ? "刚刚" : (c?.lastCheckedAt ?? "未测试"),
      cdcSupported: Boolean(d.supportsOLake),
      viaBridge: d.bridge,
      bridgeUrl: d.bridge ? bridge : undefined,
      jdbcDriver: d.bridge ? jar : undefined,
      sshTunnel: meta.showSSH ? ssh : false,
      sshHost: meta.showSSH && ssh ? jump : undefined,
      httpAuth: http ? auth : undefined,
      sslMode: ssl,
      poolSize: +pool,
      queryTimeoutSec: +timeout,
      secretRef: password ? "" : c?.secretRef,
      purpose: direct ? "direct" : "sync",
      tenantPolicy:mysqlDirect?policy:undefined,
      tables: production ? testedTables : (c?.tables ?? []),
    };
    if (production) {
      void (async () => {
        try {
          const payload = {
            ...next,
            host: isSQLite ? "" : host.trim(),
            port: meta.showPort ? (+port || d.port) : d.port,
            password: http && auth === "none" ? "" : password,
            secretRef: password ? "" : undefined,
          };
          const saved = c
            ? await api.updateConnection(w.id, c.id, payload)
            : await api.createConnection(w.id, payload);
          const savedConn: Connection = {
            ...next,
            ...(saved as Partial<Connection>),
            id: String((saved as any)?.id || next.id),
            tables: Array.isArray((saved as any)?.tables)
              ? ((saved as any).tables as Connection["tables"])
              : next.tables,
          };
          await refreshWorkspace(w.id);
          toast.success(c ? "连接已更新" : "已添加 " + next.name);
          onSaved?.(savedConn);
          onClose();
        } catch (e) {
          toast.error(e instanceof Error ? e.message : String(e));
        }
      })();
      return;
    }
    if (
      !tested &&
      (!c ||
        next.endpointLabel !== c.endpointLabel ||
        next.database !== c.database ||
        next.schema !== c.schema ||
        next.username !== (c.username ?? "") ||
        next.sslMode !== (c.sslMode ?? defaultTlsForKind(d.kind)) ||
        next.sshHost !== c.sshHost)
    ) {
      next.status = "standby";
      next.lastCheckedAt = "未测试";
    }
    dispatch({ type: c ? "UPDATE_CONNECTION" : "ADD_CONNECTION", connection: next });
    onSaved?.(next);
    onClose();
    toast.success(c ? "连接已更新" : "已添加 " + next.name);
  }

  return (
    <>
      <div className={mysqlDirect ? cn("min-h-0 overflow-y-auto", policy.enabled && "lg:grid lg:grid-cols-[40%_60%] lg:overflow-hidden") : "contents"}>
      <div className={cn("space-y-3 text-xs [&_label]:grid [&_label]:gap-1", mysqlDirect && "min-w-0 px-6 py-5 [&_input]:text-[13px]", mysqlDirect && policy.enabled && "lg:overflow-y-auto")} onChange={() => test(false)}>
        {mysqlDirect && <h3 className="text-sm font-semibold">连接信息</h3>}
        <label>
          连接名称
          <Input value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        {production && !mysqlDirect && d.boundary && (
          <p className="rounded-md border bg-muted/25 px-2.5 py-2 text-[11.5px] leading-[17px] text-muted-foreground">
            能力边界：{d.boundary}
          </p>
        )}
        {!production && !d.production && (
          <p className="rounded-md border bg-amber-500/5 px-2.5 py-2 text-[11.5px] leading-[17px] text-amber-700 dark:text-amber-300">
            该数据源仅存在于原型目录，未接入真实驱动与执行链路；生产模式会隐藏此类型。
          </p>
        )}

        {c?.profileId ? <p className="text-muted-foreground">共享连接 · {c.profileName} / <span className="font-mono">{c.database}</span>。账号及地址请在共享连接中修改。</p> : http ? (
          <>
            <label>
              {meta.hostLabel}
              <Input placeholder={meta.hostPlaceholder} value={host} onChange={(e) => setHost(e.target.value)} />
            </label>
            <Pick
              label="认证方式"
              value={auth}
              options={[
                ["none", "无需认证"],
                ["bearer", "Bearer Token"],
                ["basic", "Basic Auth（用户名 + 密码）"],
              ]}
              onChange={(v) => {
                setAuth(v);
                test(false);
              }}
            />
            {auth === "basic" && (
              <div className="grid grid-cols-2 gap-3">
                <label>
                  用户名
                  <Input autoComplete="off" value={user} onChange={(e) => setUser(e.target.value)} placeholder="API 用户名" />
                </label>
                <label>
                  密码
                  <Input
                    type="password"
                    autoComplete="new-password"
                    value={password}
                    onChange={(e) => {
                      setPassword(e.target.value);
                      test(false);
                    }}
                    placeholder={c?.hasPassword ? "留空保持原密码" : "服务端加密保存"}
                  />
                </label>
              </div>
            )}
            {auth === "bearer" && (
              <label>
                Bearer Token
                <Input
                  type="password"
                  autoComplete="new-password"
                  value={password}
                  onChange={(e) => {
                    setPassword(e.target.value);
                    test(false);
                  }}
                  placeholder={c?.hasPassword ? "留空保持原 Token" : "Token（服务端加密保存）"}
                />
              </label>
            )}
          </>
        ) : (
          <>
            {meta.showHost && (
              <div className={meta.showPort ? "grid grid-cols-[1fr_105px] gap-3" : ""}>
                <label>
                  {meta.hostLabel || "主机"}
                  <Input
                    placeholder={meta.hostPlaceholder}
                    value={host}
                    onChange={(e) => setHost(e.target.value)}
                  />
                </label>
                {meta.showPort && (
                  <label>
                    {meta.portLabel || "端口"}
                    <Input value={port} onChange={(e) => setPort(e.target.value)} />
                  </label>
                )}
              </div>
            )}
            {meta.showDb && (
              <label>
                {meta.dbLabel || "数据库名"}
                <Input
                  value={db}
                  placeholder={meta.dbPlaceholder}
                  onChange={(e) => setDb(e.target.value)}
                />
              </label>
            )}
            {meta.showSchemaInMain && (
              <label>
                {meta.schemaLabel || "前缀 / Schema"}
                <Input
                  value={schema}
                  placeholder={meta.schemaPlaceholder}
                  onChange={(e) => setSchema(e.target.value)}
                />
              </label>
            )}
            {meta.showAuth && (
              <div className="grid grid-cols-2 gap-3">
                <label>
                  {meta.userLabel || "用户名"}
                  <Input
                    autoComplete="off"
                    placeholder={meta.userPlaceholder}
                    value={user}
                    onChange={(e) => setUser(e.target.value)}
                  />
                </label>
                <label>
                  {meta.passLabel || "密码"}
                  <Input
                    type="password"
                    autoComplete="new-password"
                    value={password}
                    onChange={(e) => {
                      setPassword(e.target.value);
                      test(false);
                    }}
                    placeholder={c?.hasPassword ? "留空保持原密码" : meta.passPlaceholder}
                  />
                </label>
              </div>
            )}
          </>
        )}

        {!mysqlDirect && meta.helperNote && (
          <p className="text-[12px] leading-[18px] text-muted-foreground">{meta.helperNote}</p>
        )}

        {!mysqlDirect && <div className="space-y-1">
          连接用途
          <div className="flex h-9 items-center rounded-lg border bg-muted/30 px-3 text-[13px] text-muted-foreground">
            {direct
              ? "分析直连 · 只读 SQL 与 MCP"
              : d.supportsOLake && !d.supportsDLT
                ? "入仓同步 · OLake Go CDC（不暴露为直连工具）"
                : d.supportsDLT && !d.supportsOLake
                  ? "入仓同步 · dlt（不暴露为直连工具）"
                  : "同步入仓 · dlt / OLake CDC（不暴露为直连工具）"}
          </div>
        </div>}
        {c && (
          <p className="sub">
            保存后沿用原连接 ID · 已关联 {pipes.length} 个同步任务、{tools.length} 个工具
          </p>
        )}
            {c?.profileId && !meta.showSchemaInMain && !mysqlDirect && d.kind !== "kafka" && d.kind !== "mongodb" && (
              <label>
                {meta.schemaLabel || "默认 Schema"}
                <Input
                  placeholder={meta.schemaPlaceholder}
                  value={schema}
                  onChange={(e) => setSchema(e.target.value)}
                />
              </label>
            )}
            <Collapsible className="border-t pt-3">
          <CollapsibleTrigger className="flex w-full items-center justify-between text-left text-muted-foreground hover:text-foreground">
            <span>高级设置</span>
            <ChevronDown className="h-3.5 w-3.5 transition-transform [[data-state=open]>&]:rotate-180" />
          </CollapsibleTrigger>
          <CollapsibleContent className="pt-3 space-y-3">
            {!c?.profileId && !meta.showSchemaInMain && !http && d.kind !== "kafka" && d.kind !== "mongodb" && (
              <label>
                {meta.schemaLabel || "默认 Schema"}
                <Input
                  placeholder={meta.schemaPlaceholder}
                  value={schema}
                  onChange={(e) => setSchema(e.target.value)}
                />
              </label>
            )}
            <div className={meta.showPool ? "grid grid-cols-2 gap-3" : ""}>
              <label>
                超时时间（秒）
                <Input type="number" value={timeout} onChange={(e) => setTimeout(e.target.value)} />
              </label>
              {meta.showPool && (
                <label>
                  连接池上限
                  <Input type="number" value={pool} onChange={(e) => setPool(e.target.value)} />
                </label>
              )}
            </div>
            {!c?.profileId && meta.showSSL && (
              <Pick
                label="SSL / TLS"
                options={tlsModesForKind(d.kind).map((x) => [x, "SSL · " + x])}
                value={ssl}
                onChange={(v) => {
                  setSsl(v);
                  test(false);
                }}
              />
            )}
            {meta.showSSH && (
              <>
                <div className="flex gap-3">
                  SSH 隧道
                  <Switch
                    checked={ssh}
                    onCheckedChange={(v) => {
                      setSsh(v);
                      test(false);
                    }}
                  />
                </div>
                {ssh && (
                  <label>
                    跳板机
                    <Input value={jump} onChange={(e) => setJump(e.target.value)} />
                  </label>
                )}
              </>
            )}
            {d.bridge && (
              <>
                <label>
                  JDBC Bridge
                  <Input value={bridge} onChange={(e) => setBridge(e.target.value)} />
                </label>
                <label>
                  驱动文件
                  <Input value={jar} onChange={(e) => setJar(e.target.value)} />
                </label>
              </>
            )}
          </CollapsibleContent>
        </Collapsible>
        {mysqlDirect && d.boundary && <p className="text-xs leading-5 text-muted-foreground">{d.boundary}</p>}
      </div>
      {mysqlDirect && <TenantSettings saved={c?.database === db.trim() && c.endpointLabel === host.trim() + ":" + (+port || d.port) ? c : undefined} p={policy} set={setPolicy} tables={testedTables ?? []} />}
      </div>
      <DialogFooter className={mysqlDirect ? "m-0 flex-row flex-wrap justify-end bg-muted/25 px-6 py-3" : undefined}>
        {!c && (
          <Button variant="ghost" onClick={back}>
            上一步
          </Button>
        )}
        {production && !sql ? (
          <Button
            variant="outline"
            disabled
            title="当前仅 PostgreSQL/MySQL/SQL Server 支持直连 SQL 预检；dlt / OLake 适配源将在执行同步/CDC 任务时校验连通性"
          >
            任务运行时校验
          </Button>
        ) : (
          <Button
            variant="outline"
            disabled={testing}
            onClick={() => {
              const msg = validate();
              if (msg) return toast.error(msg);
              if (production) {
                setTesting(true);
                void (async () => {
                  try {
                    const tableSchema =
                      schema.trim() ||
                      (d.dialect === "postgres" ? "public" : d.dialect === "sqlserver" ? "dbo" : db.trim() || "");
                    const res = await api.testConnection(w.id, {
                      id: c?.id,
                      name: name.trim(),
                      kind: d.kind,
                      dialect: d.dialect,
                      host: host.trim(),
                      port: +port,
                      endpointLabel: computeEndpointLabel(),
                      database: db.trim(),
                      schema: tableSchema,
                      username: user.trim(),
                      password,
                      secretRef: password ? "" : undefined,
                      purpose: direct ? "direct" : "sync",
                      allowDirectQuery: direct,
                      allowSync: sync,
                      sslMode: ssl,
                      queryTimeoutSec: +timeout,
                      poolSize: +pool,
                    });
                    if(mysqlDirect&&policy.enabled){
 const next=detect((res.tables??[]) as unknown as NonNullable<Connection["tables"]>,policy);
 setPolicy(next);
 toast.success("推荐租户字段 "+next.defaultColumn+"，请核对后保存");
 }
 setTestedTables((res.tables || []) as unknown as Connection["tables"]);
                    test(true);
                    toast.success(res.message || "连接测试通过");
                  } catch (e) {
                    test(false);
                    toast.error(e instanceof Error ? e.message : String(e));
                  } finally {
                    setTesting(false);
                  }
                })();
                return;
              }
              test(true);
            }}
          >
            {mysqlDirect&&policy.enabled?(testing?"探测中…":"测试并自动探测"):tested ? (
              <>
                <Check />
                测试通过
              </>
            ) : (
              "测试连接"
            )}
          </Button>
        )}
        <Button onClick={submit}>{purpose ? "保存并选用" : c ? "保存修改" : "保存连接"}</Button>
      </DialogFooter>
    </>
  );
}
