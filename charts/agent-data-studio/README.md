# Agent Data Studio Helm Chart

Standalone Helm chart for deploying **Agent Data Studio** (`studio` + `dagster-code` + `dagster-webserver` + `dagster-daemon` + pre-install/pre-upgrade `ads-init` Job) into its own Kubernetes namespace.

## Prerequisites

1. **PostgreSQL** (external or shared CNPG cluster, direct connection):
   - Dedicated role `ads` and database `ads` (owned by `ads`).
   - Schemas `ads` and `dagster`, plus `GRANT CREATE ON DATABASE ads TO ads;` (DuckLake creates `dl_<catalog>` schemas dynamically at runtime).
2. **S3-compatible object storage** (e.g., RustFS / MinIO / AWS S3):
   - Dedicated bucket and scoped access/secret key with list/read/write/delete/multipart permissions.
3. **Kubernetes Secret** (recommended via `existingSecret: ads-secret`):
   - `ADS_DB_DSN` (password URI-encoded, e.g. `postgresql://ads:<pw>@host:5432/ads?search_path=ads`)
   - `DAGSTER_PG_PASSWORD`
   - `ADS_S3_ACCESS_KEY`
   - `ADS_S3_SECRET_KEY`
   - `ADS_MASTER_KEY` (32-byte random Base64; **must be preserved across upgrades/migrations**)
   - `ADS_DAGSTER_INTERNAL_TOKEN`
   - `ADS_ADMIN_PASSWORD` (used only on initial bootstrap when no local admin exists)
   - `ADS_OIDC_CLIENT_SECRET` (only when `auth.oidc.enabled=true`)
4. **HTTPS**: Session cookie uses `__Host-ads` with `Secure=true`; expose via HTTPS Ingress.

## Install / Upgrade

```bash
kubectl create namespace agent-data-studio

helm upgrade --install agent-data-studio ./charts/agent-data-studio \
  --namespace agent-data-studio \
  --values values-prod.yaml \
  --wait --timeout 10m
```

## Notes

- **Startup order**: `ads-init` runs as a `pre-install,pre-upgrade` hook (validates PG/S3 and runs `dagster instance migrate`). If it fails, Helm aborts before modifying running workloads.
- **Single-replica constraints**: `studio` and `dagster-daemon` run as 1 replica (`Recreate`).
- **Uninstall safety**: PostgreSQL database, S3 bucket, and `existingSecret` (or Chart-managed Secret annotated with `helm.sh/resource-policy: keep`) are retained on `helm uninstall`.
