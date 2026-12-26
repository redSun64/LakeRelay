package model

import (
	"fmt"
	"strings"
)

// Canonical connector families across Direct Go SQL, dlt 1.34.0, and OLake Go v1.3.2.
// Compatibility engines (Kingbase/KES PostgreSQL mode, OceanBase MySQL mode)
// reuse the corresponding family driver and dialect, while Kind keeps the
// original connector identity visible to the UI and audit log.
const (
	FamilyPostgreSQL = "postgresql"
	FamilyMySQL      = "mysql"
	FamilySQLServer  = "sqlserver"
	FamilyOracle     = "oracle"
	FamilyDM         = "dm"
	FamilyClickHouse = "clickhouse"
	FamilySQLite     = "sqlite"
	FamilyMongoDB    = "mongodb"
	FamilyKafka      = "kafka"
	FamilyS3         = "s3"
	FamilyHTTP       = "http"
	FamilyDB2        = "db2"
)

type KindSpec struct {
	Kind            string
	Family          string
	Dialect         string
	DefaultPort     int
	DefaultSchema   string
	Supported       bool
	SupportsDirect  bool
	SupportsDLT     bool
	SupportsOLake   bool
	OLakeDriver     string
	Compatibility   bool
	CompatibilityOf string
	Boundary        string
}

var kindSpecs = map[string]KindSpec{
	"postgres":   {Kind: "postgres", Family: FamilyPostgreSQL, Dialect: "postgres", DefaultPort: 5432, DefaultSchema: "public", Supported: true, SupportsDirect: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "postgres"},
	"kingbase":   {Kind: "kingbase", Family: FamilyPostgreSQL, Dialect: "postgres", DefaultPort: 54321, DefaultSchema: "public", Supported: true, SupportsDirect: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "postgres", Compatibility: true, CompatibilityOf: "PostgreSQL", Boundary: "仅支持 Kingbase/KES PostgreSQL 兼容模式；Oracle 兼容语法未接入"},
	"mysql":      {Kind: "mysql", Family: FamilyMySQL, Dialect: "mysql", DefaultPort: 3306, DefaultSchema: "", Supported: true, SupportsDirect: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "mysql", Boundary: "同时覆盖 MySQL 与 MariaDB 通用协议；驱动特有函数/DDL 未做专门适配"},
	"oceanbase":  {Kind: "oceanbase", Family: FamilyMySQL, Dialect: "mysql", DefaultPort: 2881, DefaultSchema: "", Supported: true, SupportsDirect: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "mysql", Compatibility: true, CompatibilityOf: "MySQL", Boundary: "仅支持 OceanBase MySQL 模式；Oracle 模式未接入"},
	"sqlserver":  {Kind: "sqlserver", Family: FamilySQLServer, Dialect: "sqlserver", DefaultPort: 1433, DefaultSchema: "dbo", Supported: true, SupportsDirect: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "mssql", Boundary: "直连依赖只读账号权限 + SQL 校验；CDC 通过 OLake Go mssql 驱动接入"},
	"oracle":     {Kind: "oracle", Family: FamilyOracle, Dialect: "oracle", DefaultPort: 1521, DefaultSchema: "", Supported: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "oracle", Boundary: "仅入仓（dlt oracle+oracledb thin / OLake Go oracle 驱动）；未开放直连只读查询"},
	"dm":         {Kind: "dm", Family: FamilyDM, Dialect: "dm", DefaultPort: 5236, DefaultSchema: "", Supported: true, SupportsDLT: true, Boundary: "仅入仓（dlt SQLAlchemy dmPython 适配，需运行环境安装对应驱动）；未开放直连"},
	"clickhouse": {Kind: "clickhouse", Family: FamilyClickHouse, Dialect: "clickhouse", DefaultPort: 8123, DefaultSchema: "default", Supported: true, SupportsDLT: true, Boundary: "仅入仓（dlt SQLAlchemy clickhouse+http 适配，需运行环境安装对应驱动）；未开放直连"},
	"sqlite":     {Kind: "sqlite", Family: FamilySQLite, Dialect: "sqlite", DefaultPort: 0, DefaultSchema: "main", Supported: true, SupportsDLT: true, Boundary: "仅入仓（dlt SQLAlchemy sqlite 文件适配）；未开放直连"},
	"mongodb":    {Kind: "mongodb", Family: FamilyMongoDB, Dialect: "mongodb", DefaultPort: 27017, DefaultSchema: "", Supported: true, SupportsOLake: true, OLakeDriver: "mongodb", Boundary: "仅入仓（OLake Go mongodb Change Streams / 全量快照）；非 SQL 源不支持直连"},
	"kafka":      {Kind: "kafka", Family: FamilyKafka, Dialect: "kafka", DefaultPort: 9092, DefaultSchema: "", Supported: true, SupportsOLake: true, OLakeDriver: "kafka", Boundary: "仅入仓（OLake Go kafka 驱动）；非 SQL 源不支持直连"},
	"s3":         {Kind: "s3", Family: FamilyS3, Dialect: "s3", DefaultPort: 443, DefaultSchema: "", Supported: true, SupportsDLT: true, SupportsOLake: true, OLakeDriver: "s3", Boundary: "仅入仓（dlt filesystem / OLake Go s3 驱动，兼容 RustFS/MinIO/OSS）；不支持直连"},
	"http":       {Kind: "http", Family: FamilyHTTP, Dialect: "http", DefaultPort: 443, DefaultSchema: "", Supported: true, SupportsDLT: true, Boundary: "仅入仓（dlt 内置 rest_api 声明式源，支持分页与多种鉴权）；不支持直连"},
	"db2":        {Kind: "db2", Family: FamilyDB2, Dialect: "db2", DefaultPort: 50000, DefaultSchema: "", Supported: true, SupportsOLake: true, OLakeDriver: "db2", Boundary: "仅入仓（OLake Go db2 驱动）；未开放直连"},
}

// NormalizeKind maps aliases used by operators onto the canonical connector kind.
func NormalizeKind(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case "mariadb":
		return "mysql"
	case "mssql", "sql server", "sql-server":
		return "sqlserver"
	case "postgresql", "pg":
		return "postgres"
	case "kes", "kingbasees":
		return "kingbase"
	case "ob", "oceanbase_mysql":
		return "oceanbase"
	case "dameng", "dm8":
		return "dm"
	case "mongo":
		return "mongodb"
	case "minio", "rustfs", "oss", "object_storage":
		return "s3"
	case "rest", "rest_api", "restapi", "api":
		return "http"
	case "ck":
		return "clickhouse"
	}
	return k
}

func LookupKind(kind string) (KindSpec, bool) {
	spec, ok := kindSpecs[NormalizeKind(kind)]
	return spec, ok
}

// FamilyOfKind returns the canonical dialect/connector family for stored/known kinds.
func FamilyOfKind(kind string) string {
	k := NormalizeKind(kind)
	if spec, ok := kindSpecs[k]; ok {
		return spec.Family
	}
	switch k {
	case "redis", "valkey":
		return "redis"
	case "duckdb":
		return "duckdb"
	default:
		return ""
	}
}

func FamilyOfConnection(c Connection) string {
	if f := FamilyOfKind(c.Kind); f != "" {
		return f
	}
	switch c.Dialect {
	case "postgres":
		return FamilyPostgreSQL
	case "mysql":
		return FamilyMySQL
	case "sqlserver":
		return FamilySQLServer
	case "oracle":
		return FamilyOracle
	case "dm":
		return FamilyDM
	case "clickhouse":
		return FamilyClickHouse
	case "sqlite":
		return FamilySQLite
	case "mongodb":
		return FamilyMongoDB
	case "kafka":
		return FamilyKafka
	case "s3":
		return FamilyS3
	case "http":
		return FamilyHTTP
	case "db2":
		return FamilyDB2
	default:
		return ""
	}
}

func IsSupportedKind(kind string) bool {
	spec, ok := LookupKind(kind)
	return ok && spec.Supported
}

// IsSupportedFamily returns true only for SQL families that have native Go
// direct read-only query drivers (pgx, go-sql-driver/mysql, go-mssqldb).
func IsSupportedFamily(family string) bool {
	return family == FamilyPostgreSQL || family == FamilyMySQL || family == FamilySQLServer
}

func FamilySupportsDirect(family string) bool {
	return IsSupportedFamily(family)
}

func FamilySupportsDLT(family string) bool {
	switch family {
	case FamilyPostgreSQL, FamilyMySQL, FamilySQLServer, FamilyOracle, FamilyDM, FamilyClickHouse, FamilySQLite, FamilyS3, FamilyHTTP:
		return true
	default:
		return false
	}
}

func FamilySupportsOLake(family string) bool {
	return OLakeDriverName(family) != ""
}

// OLakeDriverName returns the olake-go v1.3.2 driver directory / binary suffix.
func OLakeDriverName(family string) string {
	switch family {
	case FamilyPostgreSQL:
		return "postgres"
	case FamilyMySQL:
		return "mysql"
	case FamilySQLServer:
		return "mssql"
	case FamilyMongoDB:
		return "mongodb"
	case FamilyOracle:
		return "oracle"
	case FamilyKafka:
		return "kafka"
	case FamilyS3:
		return "s3"
	case FamilyDB2:
		return "db2"
	default:
		return ""
	}
}

// NormalizeConnection derives canonical Kind/Dialect/Family and safe defaults.
func NormalizeConnection(c *Connection) error {
	kind := NormalizeKind(c.Kind)
	if kind == "" {
		kind = "postgres"
	}
	c.Kind = kind
	c.Family = FamilyOfKind(kind)
	spec, ok := LookupKind(kind)
	if !ok || !spec.Supported {
		return fmt.Errorf("当前版本不支持数据源 %s（请使用 PostgreSQL/Kingbase、MySQL/MariaDB/OceanBase、SQL Server、Oracle、达梦、ClickHouse、SQLite、MongoDB、Kafka、S3、HTTP 或 DB2）", c.Kind)
	}
	if strings.EqualFold(c.Purpose, "direct") && !spec.SupportsDirect {
		return fmt.Errorf("数据源 %s 仅支持入仓同步/CDC（dlt / OLake），不支持分析直连查询", c.Kind)
	}
	c.Dialect = spec.Dialect
	if c.Port == 0 && spec.DefaultPort > 0 {
		c.Port = spec.DefaultPort
	}
	if strings.TrimSpace(c.Schema) == "" {
		switch spec.Family {
		case FamilyPostgreSQL:
			c.Schema = "public"
		case FamilyMySQL:
			c.Schema = strings.TrimSpace(c.Database)
		case FamilySQLServer:
			c.Schema = "dbo"
		default:
			c.Schema = spec.DefaultSchema
		}
	}
	if strings.TrimSpace(c.SSLMode) == "" {
		switch spec.Family {
		case FamilySQLServer:
			c.SSLMode = "require"
		case FamilyS3, FamilyHTTP:
			c.SSLMode = "require"
		default:
			c.SSLMode = "prefer"
		}
	}
	c.SSLMode = strings.ToLower(strings.TrimSpace(c.SSLMode))
	if err := ValidateTLSMode(c.Family, c.SSLMode); err != nil {
		return err
	}
	return nil
}

func ValidateTLSMode(family, mode string) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return nil
	}
	switch family {
	case FamilySQLServer:
		switch m {
		case "disable", "require", "verify-full":
			return nil
		}
		return fmt.Errorf("SQL Server TLS 模式仅支持 disable / require / verify-full（不支持 %q）", mode)
	case FamilyPostgreSQL, FamilyMySQL, FamilyOracle, FamilyDM, FamilyClickHouse, FamilySQLite, FamilyMongoDB, FamilyKafka, FamilyS3, FamilyHTTP, FamilyDB2:
		switch m {
		case "disable", "prefer", "require", "verify-ca", "verify-full":
			return nil
		}
		return fmt.Errorf("TLS 模式 %q 不受支持；可选 disable / prefer / require / verify-ca / verify-full", mode)
	default:
		return fmt.Errorf("数据源家族 %s 不支持外部连接", family)
	}
}

// DefaultSchemaFor returns the family-specific default schema/database used by
// metadata browsing and sync jobs.
func DefaultSchemaFor(c Connection) string {
	switch FamilyOfConnection(c) {
	case FamilyPostgreSQL:
		return "public"
	case FamilySQLServer:
		return "dbo"
	case FamilyMySQL:
		if strings.TrimSpace(c.Schema) != "" {
			return c.Schema
		}
		return strings.TrimSpace(c.Database)
	case FamilyClickHouse:
		if strings.TrimSpace(c.Schema) != "" {
			return c.Schema
		}
		return "default"
	case FamilySQLite:
		return "main"
	default:
		return strings.TrimSpace(c.Schema)
	}
}
