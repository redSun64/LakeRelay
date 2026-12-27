# LakeRelay 依赖与许可

自有代码适用根目录的 [Apache License 2.0](../LICENSE)。下表列出主要组件，未覆盖所有传递依赖、原生库与操作系统软件包。架构图中的第三方标志见[来源说明](images/credits.md)。

| 组件 | 版本/来源 | 许可 | 用途 |
| --- | --- | --- | --- |
| Go | 1.25（服务端） / 1.26（OLake） | BSD-3-Clause | 服务端 |
| chi | v5.2.3 | MIT | HTTP 路由 |
| goose | v3.26.0 | MIT | 数据库迁移 |
| modernc.org/sqlite | v1.39.1 | BSD-3-Clause | 控制面 SQLite 驱动 |
| go-duckdb | v2.4.3 | MIT | DuckDB Go 驱动 |
| DuckDB | 随 go-duckdb 绑定 | MIT | 分析查询与数据导入 |
| MCP Go SDK | v1.9.1 | [Apache-2.0 与 MIT，按贡献区分](https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.1/LICENSE) | 业务 MCP 与 Control MCP |
| robfig/cron/v3 | v3.0.1 | MIT | cron 下次触发时间计算 |
| gopkg.in/yaml.v3 | v3.0.1 | MIT / Apache-2.0 | ads.io/v1 YAML 解析 |
| AWS SDK for Go v2 | v1.43.0 / s3 v1.106.0 | Apache-2.0 | S3 兼容对象存储 |
| pgx | v5.13.0 | MIT | PostgreSQL 客户端 |
| go-sql-driver/mysql | v1.9.3 | MPL-2.0 | MySQL/MariaDB/OceanBase 客户端 |
| go-mssqldb | v1.9.2 | MIT | SQL Server 客户端 |
| excelize | v2.9.1 | BSD-3-Clause | XLSX 导入 |
| React | 19.x | MIT | 前端 |
| Vite | 7.x | MIT | 前端构建 |
| Tailwind CSS | 4.x | MIT | 样式 |
| Radix UI / shadcn/ui | 项目锁定 | MIT | UI 组件 |
| Lucide | 0.545.x | ISC / MIT | 图标 |
| Monaco Editor | 项目锁定 | MIT | SQL/YAML 编辑器 |
| React Flow | 13.x | MIT | DAG 画布 |
| Apache ECharts | 6.1.0 | Apache-2.0 | MCP Apps 图表渲染 |
| @modelcontextprotocol/ext-apps | 2.2.0 | MIT | MCP Apps 客户端通信 |
| Recharts | 3.x | MIT | 图表 |
| dbt-duckdb | 1.12.0（requirements-runtime.txt） | Apache-2.0 | 模型构建与测试 |
| dlt | 1.34.0（requirements-runtime.txt） | Apache-2.0 | 全量/增量同步 |
| OLake Go (`datazip-inc/olake-go`) | v1.3.2（`Dockerfile` `olakebuild` 阶段，无 JVM Parquet writer） | Apache-2.0 | 周期准实时 CDC 采集（PG / MySQL 驱动） |
| PyMySQL | 1.1.2（requirements-runtime.txt） | MIT | MySQL/MariaDB dlt 驱动 |
| pymssql | 2.4.8（requirements-runtime.txt） | LGPL-2.1 | SQL Server dlt 驱动 |
| DuckLake / sqlite 扩展 | 预装于 /opt/ads-duckdb-ext | MIT | DuckLake catalog 与快照 |
| Python 运行环境 | 3.x + requirements-runtime.txt | PSF / 各依赖许可 | dbt/dlt/DuckLake 运行 |
| go-mysql | v1.17.1 | MIT | MySQL 协议 |
| Dagster / dagster-webserver | 1.13.35 | Apache-2.0 | 调度与运维 |
| dagster-postgres | 0.29.35 | Apache-2.0 | 调度元数据 |
| requests | 2.32.3 | Apache-2.0 | HTTP 客户端 |
| SQLAlchemy | 2.0.44 | MIT | 数据库访问 |
| psycopg2-binary | 2.9.11 | [LGPL，含例外条款](https://www.psycopg.org/docs/license.html) | PostgreSQL 驱动 |

## 发布检查

- 源码包保留根目录 LICENSE。二进制包和镜像应附带主许可、适用的第三方许可全文、版权声明及上游 NOTICE。
- 按实际构建分别核对 Go 二进制（含 OLake 驱动）、前端打包产物、两个 Python 环境、DuckDB 扩展和系统库。以构建产物生成 SBOM，记录版本与来源。
- [MPL-2.0](https://www.mozilla.org/en-US/MPL/2.0/FAQ/) 组件核对受覆盖文件的源码提供方式。[LGPL](https://www.gnu.org/licenses/old-licenses/lgpl-2.1.html) 组件按具体版本和例外核对源码、库替换或重新链接要求，检查 wheel 内附带的库。
- Metabase 仅作为交互设计参考，未随项目分发。
