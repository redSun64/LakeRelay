<div align="center">

<img src="web/src/studio-icon.svg" width="80" alt="">

# LakeRelay

[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-007B71.svg)](LICENSE)
[![UI: EN / 中文](https://img.shields.io/badge/UI-English%20%7C%20%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-2563eb.svg)](#产品截图)
[![Helm Chart](https://img.shields.io/badge/Helm-charts%2Flakerelay-0f172a.svg)](charts/lakerelay/README.md)

**从数据管道到 AI 智能体可调用的工具。**

用 DuckDB 和 DuckLake 搭建轻量单机数仓，或直连业务库，将 SQL 查询发布为 MCP 工具。

[English](README.md) · 简体中文

[快速启动](#快速启动) · [发布第一个工具](#发布第一个工具) · [产品截图](#产品截图) · [部署与开发](#部署与开发)

</div>

![单机数仓与直连查询两条路径，共用 SQL 工具与 MCP 发布流程](docs/images/architecture.png)

LakeRelay是面向数据和 AI 研发团队的自托管工作台。以门店销售额为例，你可以在一个工作空间里接入订单、定义已支付金额的计算口径，再发布一个名为 `store_sales` 的工具。智能体只需传入门店编号，研发团队负责管理 SQL、数据库凭据和发布版本。

## 一个指标，两条数据路径

| | 单机数仓 | 数据库直连 |
| --- | --- | --- |
| **适用场景** | 跨库分析、复现历史报表、降低业务库负载。 | 需要查询源库的最新数据。 |
| **接入** | 导入 CSV、XLSX 文件，用 **dlt** 批量同步，或用 **OLake Go** 周期采集变更。 | 使用只读账号连接 PostgreSQL、MySQL、MariaDB 或 SQL Server。 |
| **分析** | **DuckLake** 管理 Parquet 表与快照，**DuckDB** 执行分析查询，**dbt-duckdb** 构建并测试可复用的模型。 | 参数化 SQL 直接在源库执行，数据无需入仓。 |
| **发布** | 锁定工具和所引用的数据资产版本。 | 锁定工具定义，查询结果随源库数据变化。 |

两条路径共用 SQL 工具编辑器和 MCP 发布流程。一个端点可以只开放指定工具，独立签发和吊销令牌，发布后可以回滚版本。

**Dagster OSS** 负责任务依赖、定时调度、重试与补跑。OLake 对 PostgreSQL 和 MySQL 的变更默认每 5 分钟采集一次，周期可调。数仓可以跑在一台机器上，完整的调度服务通过独立容器运行。

## 快速启动

在装有 Docker 的 Linux 主机上运行。下面的单容器示例无需外部数据库、大模型或调度服务。

```bash
git clone https://github.com/redSun64/LakeRelay.git
cd LakeRelay
docker build -t lakerelay:local .
docker run -d --name ads-demo \
  -p 127.0.0.1:8080:8080 \
  -v ads-demo-data:/data \
  lakerelay:local
```

打开 [工作台](http://127.0.0.1:8080/) · [健康检查](http://127.0.0.1:8080/api/health) · [OpenAPI](http://127.0.0.1:8080/api/openapi.yaml)

> [!IMPORTANT]
> 这个演示默认免登录，仅绑定本机。团队使用前请先配置 HTTPS 和[本地账号或 OIDC](docs/reports/ACCESS_COMPONENTS.md)。

<details>
<summary><strong>启动包含 Dagster 的完整调度栈</strong></summary>

如果已运行单容器示例，先用 `docker stop ads-demo` 释放 8080 端口。然后在仓库根目录用 Bash 执行以下命令。

```bash
export ADS_PORT=127.0.0.1:8080
export ADS_DAGSTER_INTERNAL_TOKEN="$(openssl rand -hex 32)"
docker compose build studio dagster-code
docker compose up -d
docker compose ps
```

后续 Compose 命令需要使用相同的内部令牌。长期部署应通过部署环境的密钥管理服务注入。Compose 使用独立数据卷，不会自动导入单容器示例数据。

</details>

## 发布第一个工具

**门店 A 的已支付订单总额是多少？**

1. 在「文件导入」上传 [orders.csv](fixtures/orders.csv)，表名设为 `orders`，使用默认的 `main`。样例中有两笔门店 A 的已付订单和一笔门店 B 的已取消订单。
2. 在「工具开发」新建 SQL 工具 `store_sales`，选择平台内置存储，定义必填字符串参数 `store`，填入下面的 SQL。

```sql
SELECT store, SUM(amount) AS paid_sales
FROM main.orders
WHERE status = 'paid'
  AND store = :store
GROUP BY store
```

3. 在「编辑与运行」里填入 `store = A` 并点击「运行」，应得到一行结果，`paid_sales = 150`。保存工具。
4. 在「端点与发布」新建启用令牌鉴权的端点，标识设为 `sales`，只授权 `store_sales`，发布版本并签发端点令牌。
5. 在 AI 平台的 MCP 连接器中选择 Streamable HTTP，使用 Bearer 令牌连接 `http://127.0.0.1:8080/mcp/default/sales`。这里假设使用默认空间，客户端与服务在同一台主机上。

<details>
<summary><strong>用 curl 验证已发布的工具</strong></summary>

在 Bash 中运行，按提示输入端点令牌。返回结果应包含门店 A 的已支付金额 150。

```bash
read -rsp 'Endpoint token: ' ADS_ENDPOINT_TOKEN; echo
curl -fsS http://127.0.0.1:8080/mcp/default/sales \
  -H "Authorization: Bearer $ADS_ENDPOINT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"store_sales","arguments":{"store":"A"}}}'
unset ADS_ENDPOINT_TOKEN
```

</details>

### 从 CSV 到定时更新的数仓模型

订单接入 PostgreSQL 后，可以用 dlt 批量同步，或用 OLake 采集变更。把已支付订单的过滤逻辑放入 dbt 模型，用 Dagster 定时调度，再让工具查询模型并发布新版本。保持工具名 `store_sales` 和参数 `store` 不变，智能体就能沿用原来的调用方式。参考[订单清洗模型](fixtures/models/stg_orders.sql)和[销售汇总模型](fixtures/models/mart_store_sales.sql)。

## 核心亮点

- **中英双语界面与 MCP Apps**：工作台、登录页与嵌入式图表均支持 English / 简体中文，自动识别浏览器语言并支持顶栏一键切换。
- **交互式 MCP Apps（13 种图表）**：支持折线、面积、柱状、堆叠、条形、双轴、散点、饼、环、漏斗、指标卡、仪表盘与表格；支持字段显示名映射、服务端/游标分页、明暗色自适应、字段不匹配自动降级表格，以及 `_meta.chartExport` 图表导出直出。
- **直连租户行级隔离**：针对 MySQL / MariaDB 直连工具提供索引友好谓词自动改写，支持端点级 HMAC-SHA256 动态身份头映射与单租户固定绑定，详见 [docs/MCP_TENANT_CHART.md](docs/MCP_TENANT_CHART.md)。
- **免重传异步导入与完整导出导入**：文件导入支持异步任务与统一后台任务抽屉；支持导出导入含 MCP Apps 与端点发布快照的完整工作空间包，并自动处理跨空间 slug 冲突。
- **生产部署与镜像精简**：提供独立 [Helm Chart](charts/lakerelay/README.md)（Studio + Dagster + init Job）、事务安全的工作空间删除，以及精简后的运行时镜像（支持自定义 `GOPROXY` 构建参数）。

## 产品截图

<table>
<tr><th>1 · 工作台总览</th><th>2 · 查看数据目录</th></tr>
<tr>
<td><a href="docs/images/workbench.png"><img src="docs/images/workbench.png" alt="LakeRelay Workbench showing quick actions, recent workflow runs, and data assets"></a></td>
<td><a href="docs/images/catalog.png"><img src="docs/images/catalog.png" alt="DuckDB Catalog with orders table preview, schema tab, and lineage actions"></a></td>
</tr>
<tr><th>3 · 编写与测试 SQL 工具</th><th>4 · 授权并发布 MCP 端点</th></tr>
<tr>
<td><a href="docs/images/tools.png"><img src="docs/images/tools.png" alt="SQL tool editor with parameterized query, inline execution results, and UI Preview"></a></td>
<td><a href="docs/images/endpoints.png"><img src="docs/images/endpoints.png" alt="MCP Endpoints page with source-grouped tool grants, Cursor/Claude/ADK/LangGraph configs, and release snapshots"></a></td>
</tr>
</table>

## 部署与开发

- **人员权限**。空间管理员负责成员、连接和发布，开发者负责工具及模型开发与调试。
- **智能体接入**。业务端点 `/mcp/{workspace}/{endpoint}` 使用端点令牌。管理端点 `/control-mcp/{workspace}` 使用独立的工作空间 API Key，用于元数据查询和草稿提交。
- **存储边界**。切换 PostgreSQL 控制库后，仍需单独持久化和备份 `/data` 中的 DuckLake 目录、Parquet 文件和密钥。

### 账号与工作空间

工作空间隔离数据源、数据目录、任务和 MCP 端点。平台管理员负责账号和空间分配，空间内分为管理员与开发者。平台管理权限不会自动授予客户数据访问权。

- 内部部署可设置 `ADS_LOCAL_LOGIN=1`。首次仅使用本地登录时，通过部署 Secret 提供 `ADS_ADMIN_USERNAME` 和 `ADS_ADMIN_PASSWORD`，初始化后移除。平台管理员在「用户管理」创建账号并分配空间。
- 企业统一登录使用 OIDC，可与本地登录并用。正式环境使用 HTTPS。未配置任何认证的 SQLite 开发实例只应在可信本机使用。
- PostgreSQL 控制库首次启动时自动建表，不会导入 SQLite 历史数据。切换控制库不会迁移 DuckLake 文件或修改 Dagster 存储配置。

部署参数、密码管理和跨空间验收见[账号与空间权限说明](docs/reports/ACCESS_COMPONENTS.md)。

### 常用环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `ADS_ADDR` | `:8080` | HTTP 监听地址 |
| `ADS_DATA_DIR` | `./data` | 持久化数据目录（SQLite、DuckLake catalog、Parquet、密钥文件） |
| `ADS_DB_DRIVER` | `sqlite` | 控制库可选 `postgres`，需开启本地登录或 OIDC |
| `ADS_DB_DSN` | 空 | PostgreSQL 连接串，通过部署 Secret 注入 |
| `ADS_LOCAL_LOGIN` | `0` | 设为 `1` 开启用户名密码登录 |
| `ADS_ADMIN_TOKEN` | 空 | 仅未启用账号登录时可用的旧版共享令牌 |
| `ADS_MASTER_KEY` | 自动生成 `.master.key` | 用于 AES-256-GCM 加密保存数据源连接密码 |
| `ADS_MAX_CONCURRENT_RUNS` | `2` | 工作流与同步任务最大并发槽位 |
| `ADS_DUCKDB_MEMORY_LIMIT` | `512MB` | 单次 DuckDB 只读查询沙箱内存上限 |
| `ADS_DUCKDB_THREADS` | `2` | 单次 DuckDB 只读查询线程数 |
| `ADS_MAX_UPLOAD_MB` | `20` | 文件导入上传大小上限（MB） |
| `ADS_CDC_ENGINE` | `auto` | CDC 引擎选择（`auto` / `olake` / `native`） |
| `ADS_CDC_SYNC_INTERVAL` | `5m` | 周期 CDC 同步间隔 |

### 本地开发

#### 前端（React 19 + Vite 7 + pnpm）

无后端时会自动进入浏览器原型模式（`sql.js` Worker + `localStorage`）：

```bash
cd web
pnpm install --frozen-lockfile
pnpm dev --host 127.0.0.1 --port 5178
# 构建与模板测试
pnpm build
node --test tests/tool-sql.test.mjs
```

#### 后端（Go 1.25 + CGO DuckDB，建议 Linux 环境）

```bash
go test ./... -count=1 && go vet ./...
CGO_ENABLED=1 go build -tags embedweb -o bin/ads ./cmd/ads
```

---

## 目录结构

```text
cmd/
  ads/                # 主服务入口（内嵌 Web UI）
  cdcbench/           # 独立微批 CDC 压测与崩溃恢复基准程序
internal/
  api/                # REST API、SSE、业务 MCP、Control MCP、OpenAPI
  cdcpipeline/        # OLake Go v1.3.2 周期 CDC 适配与原生回退、DuckLake 折叠
  dagster/            # Dagster OSS GraphQL 客户端、两阶段发布与单节点回调执行
  direct/             # 外部数据库原生驱动直连、元数据浏览与 AES-GCM 密码加密
  ducklake/           # DuckLake catalog 锁、发布账本、快照导出与恢复
  engine/             # DuckDB 只读沙箱、Parquet 辅助与 SQL 安全守卫
  models/             # dbt-duckdb 隔离构建、测试与闭包发布
  policy/             # 鉴权、Token / API Key 隔离与 scope 校验
  runner/             # 子进程组管理、流式输出回调、进程树取消与脱敏
  store/              # SQLite / PostgreSQL 控制库与 Goose 迁移
  sync/               # dlt 流式抽取、字段映射、阶段进度与暂存清理
  wfspec/             # ads.io/v1 YAML 校验与拓扑排序
web/                  # React 19 + TypeScript + Tailwind v4 + shadcn/ui 前端
scripts/              # 备份恢复脚本、E2E HTTP 测试、样例初始化夹具
docs/                 # 技术栈、多数据源、DuckLake 方案、许可清单与待办
```

---

## 文档导航

- [技术栈与架构决策](docs/TECH_STACK.md)
- [直连租户隔离与图表导出直出](docs/MCP_TENANT_CHART.md)
- [Kubernetes 独立部署（Helm Chart）](charts/lakerelay/README.md)
- [Dagster 调度架构](docs/DAGSTER_ARCHITECTURE.md)
- [CDC 生产接入（OLake Go v1.3.2）](docs/CDC_PRODUCTION.md)
- [DuckLake 正式接入与恢复设计](docs/DUCKLAKE_INTEGRATION.md)
- [多数据源接入与 TLS 边界](docs/MULTIDATASOURCE.md)
- [工作台交互设计](docs/WORKBENCH.md)
- [依赖与许可清单](docs/LICENSES.md)
- [阶段收尾状态](docs/TODO.md)
- [CDC 设计与基准测试](docs/CDC.md) · [CDC 压测报告](docs/reports/CDC_REPORT.md)

## 开源许可

LakeRelay 自有代码采用 [Apache License 2.0](LICENSE)。第三方组件保留[各自的许可](docs/LICENSES.md)。
