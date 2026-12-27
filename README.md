<div align="center">

<img src="web/src/studio-icon.svg" width="80" alt="">

# LakeRelay

[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-007B71.svg)](LICENSE)

**From data pipelines to tools for AI agents.**

Build a lightweight, single-node warehouse with DuckDB and DuckLake, or query a database directly. Publish SQL as MCP tools.

English · [简体中文](README.zh-CN.md)

[Quickstart](#quickstart) · [Build your first tool](#build-your-first-tool) · [Screenshots](#screenshots) · [Documentation](#documentation)

</div>

![Two paths to an MCP endpoint. Load data with dlt or OLake and model it in DuckDB, or query a source directly.](docs/images/architecture.png)

LakeRelay is a self-hosted workbench for data and AI teams. In one workspace, you can load orders, define what counts as a paid sale, and give an agent a tool called `store_sales`. The agent supplies a store code. Your team owns the SQL, the database credentials and the release.

## Two ways to serve the same metric

| | Single-node warehouse | Direct query |
| --- | --- | --- |
| **Use it when** | You need repeatable reports, joins across sources or less load on a production database. | The answer needs to reflect the source right now. |
| **Data path** | Import CSV/XLSX, run **dlt** batches or capture changes periodically with **OLake Go**. | Connect to PostgreSQL, MySQL/MariaDB or SQL Server with a read-only database account. |
| **Query** | **DuckLake** tracks Parquet tables and snapshots. **DuckDB** runs analytical SQL. Build and test reusable models with **dbt-duckdb**. | Execute a parameterized query against the source without copying it into the warehouse. |
| **Release** | Pin a tool and its referenced warehouse asset versions. | Pin the tool definition. The source rows remain live. |

Both paths use the same tool editor and **Model Context Protocol (MCP)** endpoint. Choose which tools an endpoint exposes, issue a token, publish a release and roll it back if needed.

For scheduled pipelines, **Dagster OSS** coordinates dependencies, retries and backfills. OLake reads PostgreSQL or MySQL changes on a configurable interval, five minutes by default. The warehouse runs on one host and the scheduler runs in separate containers.

## Quickstart

Use Docker on a Linux host. The single-container demo runs the example below without a source database, external model provider or scheduler.

```bash
git clone https://github.com/redSun64/LakeRelay.git
cd LakeRelay
docker build -t lakerelay:local .
docker run -d --name ads-demo \
  -p 127.0.0.1:8080:8080 \
  -v ads-demo-data:/data \
  lakerelay:local
```

Open [localhost:8080](http://127.0.0.1:8080/) · [Health check](http://127.0.0.1:8080/api/health) · [OpenAPI](http://127.0.0.1:8080/api/openapi.yaml)

> [!IMPORTANT]
> This demo has no sign-in. Keep it on loopback. For team use, configure HTTPS and [local accounts or OIDC](docs/reports/ACCESS_COMPONENTS.md) before exposing the service. The current web UI is in Simplified Chinese.

<details>
<summary><strong>Run the full stack with Dagster</strong></summary>

Use this instead of the demo, or stop the demo first to free port 8080. In Bash, from the repository root:

```bash
export ADS_PORT=127.0.0.1:8080
export ADS_DAGSTER_INTERNAL_TOKEN="$(openssl rand -hex 32)"
docker compose build studio dagster-code
docker compose up -d
docker compose ps
```

Keep the token available to subsequent Compose commands. For a persistent installation, supply it through your deployment secret store. Compose uses its own volumes. It does not import the demo volume.

</details>

## Build your first tool

**How much did store A collect from paid orders?**

1. In **File import** (文件导入), upload [orders.csv](fixtures/orders.csv) as `main.orders`. The sample contains two paid orders for A and one canceled order for B.
2. In **Tool development** (工具开发), create a SQL tool named `store_sales`. Select the built-in warehouse, add a required string parameter named `store`, and enter this query.

```sql
SELECT store, SUM(amount) AS paid_sales
FROM main.orders
WHERE status = 'paid'
  AND store = :store
GROUP BY store
```

3. Set `store = A` and click **Run** (运行) in the editor. Expect one row with `paid_sales = 150`. Save the tool.
4. In **Endpoints & releases** (端点与发布), create a token-protected endpoint with slug `sales`, authorize only `store_sales`, publish and issue an endpoint token.
5. Connect an MCP client to `http://127.0.0.1:8080/mcp/default/sales` using Streamable HTTP and a bearer token. The example assumes the default workspace.

<details>
<summary><strong>Verify the published tool with curl</strong></summary>

Run in Bash. The prompt keeps the token out of shell history.

```bash
read -rsp 'Endpoint token: ' ADS_ENDPOINT_TOKEN; echo
curl -fsS http://127.0.0.1:8080/mcp/default/sales \
  -H "Authorization: Bearer $ADS_ENDPOINT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"store_sales","arguments":{"store":"A"}}}'
unset ADS_ENDPOINT_TOKEN
```

The tool result contains the same store and paid sales total as the local preview.

</details>

### From a CSV to a scheduled model

When orders move to PostgreSQL, use dlt for batch loads or OLake for change capture. Move the paid-order filter into a dbt model, schedule it with Dagster, then point the tool at the model and publish a new release. Keep the name `store_sales` and the `store` argument unchanged so the agent can keep using the same call. See the [sample staging model](fixtures/models/stg_orders.sql) and [sales aggregation](fixtures/models/mart_store_sales.sql).

## Screenshots

<table>
<tr><th>1 · Inspect the source</th><th>2 · Define the tool</th><th>3 · Publish an endpoint</th></tr>
<tr>
<td><a href="docs/images/catalog.png"><img src="docs/images/catalog.png" alt="DuckDB catalog with three orders"></a></td>
<td><a href="docs/images/tools.png"><img src="docs/images/tools.png" alt="Store sales SQL and input binding"></a></td>
<td><a href="docs/images/endpoints.png"><img src="docs/images/endpoints.png" alt="Sales Analytics endpoint with one authorized tool"></a></td>
</tr>
</table>

## Access and deployment

- **People** sign in with local accounts or OIDC. Workspace admins manage members, connections and releases. Developers build and test tools and models.
- **Agents** call published tools at `/mcp/{workspace}/{endpoint}`. The separate `/control-mcp/{workspace}` interface uses workspace API keys for metadata and draft changes. Keep those keys separate from endpoint tokens.
- **Storage** defaults to SQLite for application metadata. For an empty PostgreSQL control database, set `ADS_DB_DRIVER=postgres` and supply `ADS_DB_DSN` and a login method. This does not migrate SQLite data or relocate DuckLake catalogs and Parquet files. Persist and back up `/data` separately.

## Documentation

Most engineering guides are in Chinese.

| Guide | What it covers |
| --- | --- |
| [Sources](docs/MULTIDATASOURCE.md) · [CDC](docs/CDC_PRODUCTION.md) | Connection modes, TLS, incremental reads and change capture |
| [DuckLake](docs/DUCKLAKE_INTEGRATION.md) · [Example](samples/deps/ducklake/README.md) | Snapshots, publication and recovery |
| [Dagster](docs/DAGSTER_ARCHITECTURE.md) · [Tests](docs/DAGSTER_ACCEPTANCE.md) | Schedules, dependencies and run history |
| [Accounts](docs/reports/ACCESS_COMPONENTS.md) · [Configuration](README.zh-CN.md#常用环境变量) | Authentication, roles and deployment settings |
| [Development](docs/DEVELOPMENT.md) · [Dependencies](docs/LICENSES.md) | Local builds and third-party licenses |

Found a bug or have a connector in mind? [Open an issue](https://github.com/redSun64/LakeRelay/issues) with the database type, deployment mode and a minimal example. Remove credentials and customer data before sharing.

## License

LakeRelay is licensed under the [Apache License 2.0](LICENSE). Third-party components retain their own [licenses](docs/LICENSES.md).
