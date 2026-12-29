<div align="center">

<img src="web/src/studio-icon.svg" width="80" alt="LakeRelay logo">

# LakeRelay

[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-007B71.svg)](LICENSE)
[![UI: EN / 中文](https://img.shields.io/badge/UI-English%20%7C%20%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-2563eb.svg)](#screenshots)
[![Helm Chart](https://img.shields.io/badge/Helm-charts%2Flakerelay-0f172a.svg)](charts/lakerelay/README.md)

**From data pipelines to MCP tools & interactive charts for AI agents.**

Build a lightweight, single-node warehouse with DuckDB and DuckLake, or query operational databases directly. Publish parameterized SQL as governed MCP tools and interactive MCP Apps.

English · [简体中文](README.zh-CN.md)

[Quickstart](#quickstart) · [Build your first tool](#build-your-first-tool) · [Highlights](#highlights) · [Screenshots](#screenshots) · [Documentation](#documentation)

</div>

![Two paths to an MCP endpoint. Load data with dlt or OLake and model it in DuckDB, or query a source directly.](docs/images/architecture.png)

LakeRelay is a self-hosted data and MCP workbench for engineering and AI teams. In one workspace, you can ingest orders, model paid sales, and expose a versioned tool called `store_sales` to any MCP-compatible agent. The agent supplies a store code; your team controls the SQL, database credentials, tenant isolation, and release snapshots.

## Two ways to serve the same metric

| | Single-node warehouse | Direct query |
| --- | --- | --- |
| **Use it when** | You need repeatable reports, cross-source joins, or less load on a production database. | Answers must reflect live operational rows right now. |
| **Data path** | Resumable CSV/XLSX imports, **dlt** batch syncs, or periodic CDC with **OLake Go**. | Connect to PostgreSQL, MySQL/MariaDB, or SQL Server with a read-only database account. |
| **Query & model** | **DuckLake** tracks Parquet tables and snapshots. **DuckDB** runs analytical SQL. Build and test reusable models with **dbt-duckdb**. | Execute parameterized SQL directly against the source without copying data into the warehouse. |
| **Release & safety** | Pin a tool together with its referenced warehouse asset versions. | Pin the tool definition; optionally enforce **tenant row-level isolation** with HMAC-signed identity headers. |

Both paths share the same SQL tool editor, **Model Context Protocol (MCP)** endpoint, and immutable release snapshots. Choose which tools and **MCP Apps** an endpoint exposes, issue scoped tokens, publish releases, and roll back anytime.

For scheduled pipelines, **Dagster OSS** coordinates dependencies, retries, and backfills. OLake captures PostgreSQL or MySQL changes on a configurable interval (5 minutes by default). The warehouse runs on a single host while the scheduler runs in separate containers or on Kubernetes via Helm.

## Highlights

- **Bilingual Web UI & MCP Apps** — Full English and Simplified Chinese support across the workbench and embedded MCP App views, auto-detected from browser language with one-click switching in the header and login screen.
- **Interactive MCP Apps (13 chart types)** — Bind SQL results to line, area, bar, stacked bar, horizontal bar, combo, scatter, pie, donut, funnel, KPI card, gauge, or table views. Includes field display aliases, cursor/server-side pagination, adaptive light/dark styling, automatic table fallback, and compact `_meta.chartExport` payloads for host embedding.
- **Multi-tenant direct query isolation** — Automatic index-friendly tenant predicate rewriting for MySQL/MariaDB direct tools, paired with endpoint-level HMAC-SHA256 dynamic identity header mapping or fixed single-tenant binding. See [MCP_TENANT_CHART.md](docs/MCP_TENANT_CHART.md).
- **Resumable imports & unified background tasks** — Async CSV/XLSX uploads without re-uploading, a unified background import/export task drawer, and full workspace bundle export/import (including MCP Apps and release snapshots) with automatic cross-workspace slug conflict handling.
- **Production-ready deployment** — Standalone [Helm Chart](charts/lakerelay/README.md) (Studio + Dagster + pre-install/upgrade init Job), safe transactional workspace deletion, PostgreSQL or SQLite control metadata, local accounts or OIDC, and a slimmed runtime image (supports custom `GOPROXY`).

## Quickstart

### Single container demo (Docker)

Run the workbench locally without an external database, LLM provider, or scheduler:

```bash
git clone https://github.com/redSun64/LakeRelay.git
cd LakeRelay
docker build -t lakerelay:local .
docker run -d --name lakerelay-demo \
  -p 127.0.0.1:8080:8080 \
  -v lakerelay-demo-data:/data \
  lakerelay:local
```

Open [localhost:8080](http://127.0.0.1:8080/) · [Health check](http://127.0.0.1:8080/api/health) · [OpenAPI](http://127.0.0.1:8080/api/openapi.yaml)

> [!IMPORTANT]
> The single-container demo has no sign-in. Keep it on loopback. For team use, configure HTTPS and [local accounts or OIDC](docs/reports/ACCESS_COMPONENTS.md) before exposing the service.

<details>
<summary><strong>Run the full stack with Dagster (Docker Compose)</strong></summary>

Stop the demo first if port 8080 is in use, then run from the repository root:

```bash
export ADS_PORT=127.0.0.1:8080
export ADS_DAGSTER_INTERNAL_TOKEN="$(openssl rand -hex 32)"
docker compose build studio dagster-code
docker compose up -d
docker compose ps
```

Keep the token available to subsequent Compose commands. For persistent installations, supply it through your secret store. Compose uses its own volumes and does not import demo data.

</details>

<details>
<summary><strong>Deploy on Kubernetes (Helm)</strong></summary>

A standalone chart deploys `studio`, `dagster-code`, `dagster-webserver`, `dagster-daemon`, and a `pre-install,pre-upgrade` init Job:

```bash
kubectl create namespace lakerelay
helm upgrade --install lakerelay ./charts/lakerelay \
  --namespace lakerelay \
  --values values-prod.yaml \
  --wait --timeout 10m
```

See [charts/lakerelay/README.md](charts/lakerelay/README.md) for PostgreSQL, S3-compatible object storage, and Secret prerequisites.

</details>

## Build your first tool

**How much did store A collect from paid orders?**

1. In **File Import**, upload [orders.csv](fixtures/orders.csv) as `main.orders`. The sample contains two paid orders for store `A` and one canceled order for store `B`.
2. In **Tools**, create a SQL tool named `store_sales`. Select the built-in warehouse, add a required string parameter named `store`, and enter:

```sql
SELECT store, SUM(amount) AS paid_sales
FROM main.orders
WHERE status = 'paid'
  AND store = :store
GROUP BY store
```

3. Set `store = A` and click **Run**. Expect one row with `paid_sales = 150`. Save the tool.
4. In **Endpoints & Releases**, create a token-protected endpoint with slug `sales`, grant `store_sales`, publish a snapshot, and issue an endpoint token.
5. Connect any MCP client to `http://127.0.0.1:8080/mcp/default/sales` using Streamable HTTP and a bearer token.

<details>
<summary><strong>Verify the published tool with curl</strong></summary>

```bash
read -rsp 'Endpoint token: ' ADS_ENDPOINT_TOKEN; echo
curl -fsS http://127.0.0.1:8080/mcp/default/sales \
  -H "Authorization: Bearer $ADS_ENDPOINT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"store_sales","arguments":{"store":"A"}}}'
unset ADS_ENDPOINT_TOKEN
```

The tool returns the same store and paid sales total as the local preview.

</details>

### From CSV to a scheduled model

When orders move to PostgreSQL, load them in batches with **dlt** or capture changes with **OLake**. Move the paid-order logic into a **dbt** model, schedule it with **Dagster**, point `store_sales` at the model, and publish a new release. Agents keep calling the same tool name and parameters. See the [staging model](fixtures/models/stg_orders.sql) and [sales aggregation](fixtures/models/mart_store_sales.sql).

## Screenshots

<table>
<tr><th>1 · Workbench overview</th><th>2 · Explore the catalog</th></tr>
<tr>
<td><a href="docs/images/workbench.png"><img src="docs/images/workbench.png" alt="LakeRelay Workbench showing quick actions, recent workflow runs, and data assets"></a></td>
<td><a href="docs/images/catalog.png"><img src="docs/images/catalog.png" alt="DuckDB Catalog with orders table preview, schema tab, and lineage actions"></a></td>
</tr>
<tr><th>3 · Build & test SQL tools</th><th>4 · Grant & publish MCP endpoints</th></tr>
<tr>
<td><a href="docs/images/tools.png"><img src="docs/images/tools.png" alt="SQL tool editor with parameterized query, inline execution results, and UI Preview"></a></td>
<td><a href="docs/images/endpoints.png"><img src="docs/images/endpoints.png" alt="MCP Endpoints page with source-grouped tool grants, Cursor/Claude/ADK/LangGraph configs, and release snapshots"></a></td>
</tr>
</table>

## Access and storage

- **People** sign in with local accounts or OIDC. Platform admins manage users and workspace assignments; workspace admins manage connections, members, and releases; developers build and test tools and models.
- **Agents** call published tools at `/mcp/{workspace}/{endpoint}` with endpoint tokens. The separate `/control-mcp/{workspace}` endpoint uses workspace API keys for metadata lookup and draft change requests.
- **Control database** defaults to SQLite. For an empty PostgreSQL control database, set `ADS_DB_DRIVER=postgres`, provide `ADS_DB_DSN`, and enable local login or OIDC. DuckLake catalogs, Parquet files, and keys live under `/data` and should be backed up separately.

## Documentation

| Guide | What it covers |
| --- | --- |
| [Sources](docs/MULTIDATASOURCE.md) · [CDC](docs/CDC_PRODUCTION.md) | Connection modes, TLS, incremental reads, and OLake CDC |
| [Tenant isolation & chart export](docs/MCP_TENANT_CHART.md) | Direct-query row isolation, HMAC identity headers, and `_meta.chartExport` |
| [Helm Chart](charts/lakerelay/README.md) | Kubernetes deployment with Studio, Dagster, and init Job |
| [DuckLake](docs/DUCKLAKE_INTEGRATION.md) · [Example](samples/deps/ducklake/README.md) | Snapshots, publication, and recovery |
| [Dagster](docs/DAGSTER_ARCHITECTURE.md) · [Acceptance](docs/DAGSTER_ACCEPTANCE.md) | Schedules, dependencies, and run history |
| [Accounts](docs/reports/ACCESS_COMPONENTS.md) · [Env vars](README.zh-CN.md#常用环境变量) | Authentication, roles, and runtime configuration |
| [Development](docs/DEVELOPMENT.md) · [Licenses](docs/LICENSES.md) | Local builds and third-party notices |

> Note: Several deep-dive engineering guides under `docs/` are currently written in Chinese.

Found a bug or have a connector idea? [Open an issue](https://github.com/redSun64/LakeRelay/issues) with the database type, deployment mode, and a minimal repro (strip credentials and customer data first).

## License

LakeRelay is licensed under the [Apache License 2.0](LICENSE). Third-party components retain their own [licenses](docs/LICENSES.md).
