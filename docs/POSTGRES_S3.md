# PostgreSQL + S3 部署说明

LakeRelay 支持在部署时一次性选择 **SQLite + 本地存储**（默认，适合本地开发）或 **PostgreSQL + S3**（单库多 Schema，适合生产环境）。不提供存量 `ads.db` 自动迁移工具。

## 1. PostgreSQL 单库多 Schema 规划

只需在 PostgreSQL 中建 **1 个库**（例如 `lakerelay`）并提前创建基础 Schema：

```sql
CREATE SCHEMA IF NOT EXISTS lakerelay;
CREATE SCHEMA IF NOT EXISTS dagster;
```

各组件隔离如下（均不会写入 `public`）：

| 组件 | Schema | 配置方式 |
| --- | --- | --- |
| LakeRelay 控制面 | `lakerelay` | `ADS_DB_DSN` 中携带 `search_path=lakerelay` |
| DuckLake Catalog | `dl_<catalogID>` | `ADS_DUCKLAKE_CATALOG_DRIVER=postgres`（自动建 Schema，默认复用 `ADS_DB_DSN`） |
| Dagster 调度元数据 | `dagster` | `DAGSTER_PG_OPTIONS=-csearch_path=dagster` |

## 2. 环境变量示例

```bash
# 控制面与 DuckLake 账本（共用同一个 PG 库，按 schema 隔离）
ADS_DB_DRIVER=postgres
ADS_DB_DSN=postgres://lakerelay:<password>@pg-host:5432/lakerelay?sslmode=disable&search_path=lakerelay
ADS_DUCKLAKE_CATALOG_DRIVER=postgres
# 可选：不填时默认复用 ADS_DB_DSN
# ADS_DUCKLAKE_CATALOG_DSN=

# Dagster（同一个 PG 库，独立 schema）
DAGSTER_PG_HOST=pg-host
DAGSTER_PG_PORT=5432
DAGSTER_PG_DB=lakerelay
DAGSTER_PG_USER=lakerelay
DAGSTER_PG_PASSWORD=<password>
DAGSTER_PG_OPTIONS=-csearch_path=dagster

# 全局对象存储（可选，默认 local；开启后新同步任务与 DuckLake DATA_PATH 默认落 S3）
ADS_STORAGE_MODE=s3
ADS_S3_ENDPOINT=http://rustfs:9000
ADS_S3_BUCKET=lakerelay
ADS_S3_PREFIX=warehouse
ADS_S3_REGION=us-east-1
ADS_S3_PATH_STYLE=true
ADS_S3_ACCESS_KEY=<access_key>
ADS_S3_SECRET_KEY=<secret_key>
```

启动命令：

```bash
docker compose -f docker-compose.yml -f docker-compose.pg.yml up -d
```

## 3. 说明

- 控制面切到 PostgreSQL 后，需同时配置 `ADS_OIDC_ISSUER` 或 `ADS_LOCAL_LOGIN=1`。
- `Dockerfile` 已预装 DuckDB 的 `ducklake`、`sqlite`、`postgres`、`httpfs` 四个扩展，离线环境无需运行时联网下载。
- 开启 `ADS_STORAGE_MODE=s3` 后，新建同步任务若未单独填写 S3 参数，会自动继承全局 S3 桶/地址，并以 `env:ADS_S3_ACCESS_KEY` / `env:ADS_S3_SECRET_KEY` 引用保存（不落明文密钥）。
