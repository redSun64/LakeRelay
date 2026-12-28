{{- define "ads.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "ads.labels" -}}
app.kubernetes.io/part-of: agent-data-studio
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/instance: {{ .Release.Name }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end -}}

{{- define "ads.secretName" -}}
{{- if .Values.existingSecret -}}
{{- .Values.existingSecret -}}
{{- else -}}
ads-secret
{{- end -}}
{{- end -}}

{{- define "ads.image" -}}
{{- printf "%s:%s" .repository .tag -}}
{{- end -}}

{{- define "ads.dagsterYaml" -}}
storage:
  postgres:
    postgres_db:
      hostname:
        env: DAGSTER_PG_HOST
      port:
        env: DAGSTER_PG_PORT
      db_name:
        env: DAGSTER_PG_DB
      username:
        env: DAGSTER_PG_USER
      password:
        env: DAGSTER_PG_PASSWORD
      params:
        options: {{ printf "-csearch_path=%s" .Values.database.dagsterSchema | quote }}

run_coordinator:
  module: dagster._core.run_coordinator
  class: QueuedRunCoordinator
  config:
    max_concurrent_runs: {{ .Values.runtime.dagsterMaxConcurrentRuns }}

run_retries:
  enabled: true
  max_retries: 0

telemetry:
  enabled: false
{{- end -}}

{{- define "ads.workspaceYaml" -}}
load_from:
  - grpc_server:
      host: dagster-code
      port: {{ .Values.dagster.code.port }}
      location_name: {{ .Values.runtime.dagsterLocationName }}
{{- end -}}

{{- define "ads.initCheckScript" -}}
import os
import psycopg2
import botocore.session
from botocore.config import Config
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

ads_schema = os.environ.get("ADS_DB_SCHEMA", "ads")
dagster_schema = os.environ.get("DAGSTER_PG_SCHEMA", "dagster")

dsn = os.environ["ADS_DB_DSN"]
# libpq does not accept the pgx-only search_path URI query parameter.
parts = urlsplit(dsn)
query = urlencode([(k, v) for k, v in parse_qsl(parts.query) if k != "search_path"])
conn = psycopg2.connect(urlunsplit((parts.scheme, parts.netloc, parts.path, query, parts.fragment)))
conn.autocommit = True
with conn.cursor() as cur:
    cur.execute(f'CREATE SCHEMA IF NOT EXISTS "{ads_schema}"')
    cur.execute(f'CREATE SCHEMA IF NOT EXISTS "{dagster_schema}"')
    cur.execute("CREATE SCHEMA _ads_init_probe")
    cur.execute("DROP SCHEMA _ads_init_probe")
conn.close()
print("postgres ok: schemas ensured and CREATE verified")

if os.environ.get("ADS_STORAGE_MODE", "s3").lower() == "s3":
    endpoint = os.environ["ADS_S3_ENDPOINT"]
    bucket = os.environ["ADS_S3_BUCKET"]
    region = os.environ.get("ADS_S3_REGION", "us-east-1")
    path_style = os.environ.get("ADS_S3_PATH_STYLE", "true").lower() != "false"
    client = botocore.session.get_session().create_client(
        "s3",
        endpoint_url=endpoint,
        region_name=region,
        aws_access_key_id=os.environ["ADS_S3_ACCESS_KEY"],
        aws_secret_access_key=os.environ["ADS_S3_SECRET_KEY"],
        config=Config(s3={"addressing_style": "path" if path_style else "virtual"}),
    )
    client.head_bucket(Bucket=bucket)
    probe = "_ads/init-probe"
    client.put_object(Bucket=bucket, Key=probe, Body=b"ok")
    body = client.get_object(Bucket=bucket, Key=probe)["Body"].read()
    client.delete_object(Bucket=bucket, Key=probe)
    assert body == b"ok", "s3 probe content mismatch"
    print("s3 ok: bucket readable/writable")
{{- end -}}

{{- define "ads.configData" -}}
ADS_ADDR: {{ printf ":%v" .Values.studio.service.port | quote }}
ADS_DATA_DIR: "/data"
ADS_DB_DRIVER: "postgres"
ADS_DB_SCHEMA: {{ .Values.database.schema | quote }}
ADS_DUCKLAKE_CATALOG_DRIVER: "postgres"
ADS_STORAGE_MODE: {{ .Values.storage.mode | quote }}
ADS_S3_ENDPOINT: {{ .Values.storage.endpoint | quote }}
ADS_S3_BUCKET: {{ .Values.storage.bucket | quote }}
ADS_S3_PREFIX: {{ .Values.storage.prefix | quote }}
ADS_S3_REGION: {{ .Values.storage.region | quote }}
ADS_S3_PATH_STYLE: {{ ternary "true" "false" .Values.storage.pathStyle | quote }}
ADS_BACKFILL_ROWS: {{ .Values.runtime.backfillRows | quote }}
ADS_MAX_CONCURRENT_RUNS: {{ .Values.runtime.maxConcurrentRuns | quote }}
ADS_DAGSTER_GRAPHQL_URL: {{ printf "http://dagster-webserver:%v/graphql" .Values.dagster.webserver.port | quote }}
ADS_DAGSTER_LOCATION_NAME: {{ .Values.runtime.dagsterLocationName | quote }}
ADS_STUDIO_INTERNAL_URL: {{ printf "http://studio:%v" .Values.studio.service.port | quote }}
DAGSTER_PG_HOST: {{ .Values.database.host | quote }}
DAGSTER_PG_PORT: {{ .Values.database.port | quote }}
DAGSTER_PG_DB: {{ .Values.database.name | quote }}
DAGSTER_PG_USER: {{ .Values.database.user | quote }}
DAGSTER_PG_SCHEMA: {{ .Values.database.dagsterSchema | quote }}
DAGSTER_HOME: "/opt/dagster/dagster_home"
ADS_LOCAL_LOGIN: {{ ternary "1" "0" .Values.auth.localLogin | quote }}
ADS_ADMIN_USERNAME: {{ .Values.auth.adminUsername | quote }}
TZ: {{ .Values.runtime.timezone | quote }}
{{- if .Values.auth.oidc.enabled }}
ADS_OIDC_ISSUER: {{ .Values.auth.oidc.issuer | quote }}
ADS_OIDC_CLIENT_ID: {{ .Values.auth.oidc.clientId | quote }}
ADS_OIDC_REDIRECT_URL: {{ .Values.auth.oidc.redirectUrl | quote }}
{{- if .Values.auth.oidc.bootstrapSub }}
ADS_BOOTSTRAP_SUB: {{ .Values.auth.oidc.bootstrapSub | quote }}
{{- end }}
{{- end }}
{{- range $k, $v := .Values.runtime.extraEnv }}
{{ $k }}: {{ $v | quote }}
{{- end }}
{{- end -}}
