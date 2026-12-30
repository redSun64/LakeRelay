# MCP Tenant Row Isolation & Chart Export

This guide covers two capabilities for multi-tenant deployments of **LakeRelay**:

1. **Direct-query tenant row isolation** with HMAC-signed identity headers (or fixed single-tenant binding).
2. **Chart export metadata** (`CallToolResult._meta.chartExport`) for embedding MCP Apps in external applications.

## Deployment

1. Configure `ADS_MCP_IDENTITY_SECRET` on the LakeRelay server (at least 32 random bytes, generated uniquely per environment). Keep it out of frontends and Git, and keep clocks synchronized between the caller (agent gateway / host app) and LakeRelay.
2. On your MCP client / gateway, enable dynamic identity headers for the HTTP MCP endpoint:
   - Default headers: `X-Tenant-Id` (tenant ID) and `X-Identity-Assertion` (signed assertion).
   - Sign with the shared `ADS_MCP_IDENTITY_SECRET`.
   - Ensure reverse proxies preserve the original escaped request path and configured identity headers.
3. For OIDC-provisioned tenant workspaces, the server checks workspace membership and identity provider settings and reads the saved `tenantClaimValue`. Only use this mode when `tenantClaimValue` matches the tenant key stored in your database tables.
4. On a MySQL/MariaDB direct connection, enable **MCP tenant isolation**, test the connection, and auto-detect columns. Confirm the default tenant column, aliases, per-table overrides, and shared/public tables before saving. At runtime, LakeRelay validates referenced tables against live metadata and rejects ambiguous, missing, cross-database, or unparseable queries. Always use a read-only database account scoped to the target database.
5. Logged-in LakeRelay developers editing, testing, and previewing SQL in the workbench can still inspect all rows accessible to the configured database account. Restrict workbench access to trusted developers.
6. In **Endpoints & Releases**, associate MCP Apps with an endpoint and optionally enable **Export query definition** (`chartExport`) before publishing. Enabling this exposes the database name and parameterized SQL in the tool result metadata.


### Controlled Cross-Database Isolation
A MySQL/MariaDB direct connection can optionally authorize specific target direct connections in the same workspace and database instance (both with MCP tenant isolation enabled). Queries referencing authorized tables (including `JOIN` and subqueries) inject each table's respective tenant filter while using the primary connection's read-only credentials. Cross-database grants are not transferred automatically on workspace import and must be reconfirmed in the destination workspace.


### Shared Multi-Database Profiles & Tool-Level Grants
A single direct connection profile can manage multiple databases on the same server instance (MySQL/MariaDB, PostgreSQL, KingbaseES, OceanBase, SQL Server). Each database keeps its own connection ID, pool, schema cache, and tenant isolation policy while sharing credentials cleanly. In SQL tool authoring, choose a default execution database and explicitly grant any additional cross-database targets referenced by `JOIN` or subqueries.

## Endpoint Tenant Identity Mapping

When an endpoint authorizes any tenant-isolated direct tool, the **Tenant Identity Mapping** section appears in **Endpoints & Releases**.

- Default header names are `X-Tenant-Id` and `X-Identity-Assertion`. Saving updates the draft; publishing activates the mapping.
- **Signature format**: the caller concatenates `timestamp`, `userId`, `tenantId`, and `escapedRequestPath` with `\n`, then computes HMAC-SHA256 using `ADS_MCP_IDENTITY_SECRET`. The signature header value is `<unixSeconds>.<userId>.<hexSignature>`.
- **Fixed tenant mode**: single-tenant endpoints can bind a fixed tenant ID directly (still protected by an endpoint token, no dynamic signing required). Do not enable dynamic signing pass-through on fixed-tenant endpoints, as all callers with that token receive the same tenant's data.
- **Test Mapping** checks the current form, whether the signing secret is configured, and live table schemas without saving or executing the tool query. Publishing validates all protected tools (up to 8 conditional blocks per SQL template).

## Chart Export Metadata (`_meta.chartExport`)

When `chartExport` is enabled on an endpoint, LakeRelay includes a compact three-field payload in `CallToolResult._meta.chartExport`:

```json
{
  "database": "sales",
  "sql": "SELECT region, SUM(revenue) AS total FROM orders GROUP BY region",
  "option": {
    "xAxis": { "type": "category", "data": ["East", "West"] },
    "yAxis": { "type": "value" },
    "series": [{ "type": "bar", "data": [120, 95] }]
  }
}
```

- Default theme, color palette, and animation boilerplate are omitted from `option`.
- Pure table views and empty results omit `option`.
- Function-based formatters are not serialized into JSON.
- `sql` is the business query **before** tenant filtering is injected; never execute it directly as a trusted command. Any host application that refreshes data must enforce its own authorization and tenant filtering.
