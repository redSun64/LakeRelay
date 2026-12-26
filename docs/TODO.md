# 阶段收尾状态

**当前状态：现阶段已全面收尾，无开放待办。**

临时交接文档 `docs/CURRENT_HANDOFF.md` 已在本次收尾中清理，历史过程记录保留在 Git 提交历史与 `docs/reports/` 目录中。

## 已交付并验证的核心能力

- **基础工作台与数据入仓**：文件导入（CSV/XLSX）、多数据源直连与同步（PostgreSQL、MySQL/MariaDB、SQL Server；Kingbase/OceanBase 兼容路径）、`dlt` 流式增量同步、字段映射与脱敏、SSE 实时进度。
- **OLake Go v1.3.2 周期 CDC**：接入 `datazip-inc/olake-go`（Apache-2.0）作为周期 CDC 引擎（默认 `5m`），支持 PostgreSQL 18.6 与 MySQL/MariaDB 11.4 快照、增量（U/D/I + 同主键折叠）、空闲幂等与原子检查点；实库 E2E `TestOLakePostgresEndToEnd`（11.16s）与 `TestOLakeMySQLEndToEnd`（1.70s）均通过。详见 [CDC_PRODUCTION.md](CDC_PRODUCTION.md)。
- **DuckLake 与 dbt 建模**：默认启用工作空间级 DuckLake（SQLite catalog + 本地 Parquet）、原子发布账本、快照回读、崩溃恢复、破坏性变更阻断与 `dbt-duckdb` 隔离构建/质量测试。
- **Dagster OSS 轻量调度与 R05 竞态修复**：
  - 统一构建基线 `0476fc3` 上完成 `go vet ./...`、全量 Go 测试（13/13 包，含 `internal/dagster/retry_test.go` 6/6）、前端 `pnpm build` + `tool-sql.test.mjs`（4/4）、Python 单测（16/16）。
  - `Client.RetryRun` 增加单 Run 并发互斥与有界终态轮询，`review_p1_live.py --retry-hours` 实测通过（`PASS R05 retries`）。
  - 实机回归通过：D1–D8、R01–R04、R05、R08/N04（`history`）、R11（`daily`+`midnight`）、N01（`cold_start` 4/4）、N03/N06（`validation`）、P0-01（`dispatch`）、`trial`、场景 03（`strict03.sh` + `check_03.py`）、场景 04（`recovery`）、场景 06（`faults.py` 8 项故障 + `check_06.py`）、真实浏览器 `asset_browser.cjs`（`PASS assets`）。
  - **N05** 根因已定位：`single_0`/`single_1` 均已出图，`single_2` 后端正常返回 `sync_pending` 并写入 `lastSyncError`；在 Chrome 启动渲染期间撞上 15s 后台 `ReconcileAll`（`internal/dagster/orchestrator.go`）自动自愈一次性注入故障。另行验证 `n05_extra`（`single_2` + `batch_0..2`）后端/对账/幂等 **4/4 PASS**。
- **双面隔离 MCP 与声明式治理**：业务 MCP（发布快照锁定版本、回滚、Token 吊销）、Control MCP（草稿与审核队列）、`ads.io/v1` YAML 导出与应用、统一 `ImpactDialog` 影响分析。
- **收尾工程整理**：补齐 `docker-compose.pg.yml` 中 `dagster-init` 与 `dagster-code` 覆盖配置；实现 `internal/api/server.go` 的 `requestLogger` 结构化日志（`slog`，跳过 `/api/health` 噪音）；同步更新 `README.md` 与文档索引，清理失效交接引用。

## 非现阶段范围（按需开启，不计入待办）

以下事项均已确认不在本阶段实施，仅作为后续可选演进方向备查：

- 跨业务组合型长周期浏览器录屏与停机/状态矩阵复测（如 23:59/24:00/24:01 跨午夜停机、三类终态分别重启、纯空卷全流程录屏）。
- Studio 控制面元数据迁移 PostgreSQL 实库演练（Dagster 侧 `docker-compose.pg.yml` 覆盖已就绪）。
- DuckLake S3 兼容存储一致性、快照 GC/compaction 与 `export_cache` 自动回收策略、大规模性能压测。
- Oracle、达梦、HTTP 分页同步、Redis 工具适配、OceanBase/Kingbase 实库复核及 MCP Apps 页面接入。
- 已有 dbt 项目导入、SQL 格式化/执行计划、SLA 基线、调度资源组、字段级血缘与独立治理页。
