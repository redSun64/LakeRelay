# syntax=docker/dockerfile:1

# ---- Web build (fixed Node 24 + pnpm 11) ----
FROM node:24-bookworm-slim AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/index.html web/tsconfig.json web/vite.config.ts ./
COPY web/src ./src
RUN pnpm build

# ---- Go build (CGO for DuckDB, fixed Go 1.25) ----
FROM golang:1.25-bookworm AS gobuild
RUN apt-get update \
 && apt-get install -y --no-install-recommends gcc g++ libc6-dev ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
# Resolve only the target platform's dependencies during go build.
COPY cmd ./cmd
COPY internal ./internal
COPY web/*.go ./web/
COPY --from=web /src/web/dist ./web/dist
ARG ADS_VERSION=0.1.0
ARG ADS_BUILD_COMMIT=dev
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
RUN --mount=type=cache,id=ads-go-build,target=/root/.cache/go-build \
    --mount=type=cache,id=ads-go-mod,target=/go/pkg/mod \
    CGO_ENABLED=1 go build -mod=readonly -trimpath -tags embedweb \
    -ldflags "-s -w -X main.buildVersion=${ADS_VERSION} -X main.buildCommit=${ADS_BUILD_COMMIT}" \
    -o /out/ads ./cmd/ads

# ---- OLake Go CDC drivers (Apache-2.0, pure Go Parquet writer, NO JVM) ----
# Pass e.g. --build-arg OLAKE_DRIVERS="postgres,mysql,mssql,mongodb,oracle,kafka,s3,db2" to include extra drivers.
FROM golang:1.26-bookworm AS olakebuild
ARG OLAKE_REF=v1.3.2
ARG INCLUDE_OLAKE=1
ARG OLAKE_DRIVERS="postgres,mysql"
ARG GOPROXY=""
RUN --mount=type=cache,id=ads-olake-go-build,target=/root/.cache/go-build \
    --mount=type=cache,id=ads-olake-go-mod,target=/go/pkg/mod \
    mkdir -p /out \
 && if [ "$INCLUDE_OLAKE" = "1" ]; then \
      apt-get update && apt-get install -y --no-install-recommends git ca-certificates && rm -rf /var/lib/apt/lists/* \
      && git clone --depth 1 --branch "${OLAKE_REF}" https://github.com/datazip-inc/olake-go.git /src/olake-go \
      && IFS=',' ; for drv in $OLAKE_DRIVERS; do \
           drv="$(echo "$drv" | tr -d '[:space:]')" ; \
           [ -z "$drv" ] && continue ; \
           echo "Building olake-${drv}..." ; \
           (cd "/src/olake-go/drivers/${drv}" && GODEBUG=http2client=0 GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}" CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "/out/olake-${drv}" .) ; \
         done ; \
    fi

# ---- Runtime (lightweight Debian slim + CA certs + libstdc++ for DuckDB static bindings) ----
FROM debian:bookworm-slim
COPY requirements-runtime.txt /tmp/requirements-runtime.txt
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata libstdc++6 python3 python3-venv \
 && rm -rf /var/lib/apt/lists/* \
 && python3 -m venv /opt/ads-venv \
 && /opt/ads-venv/bin/pip install --no-cache-dir --no-compile --default-timeout=180 --retries=5 -r /tmp/requirements-runtime.txt \
 && rm -f /tmp/requirements-runtime.txt \
 && SP=/opt/ads-venv/lib/python3.11/site-packages \
 && rm -f /opt/ads-venv/bin/dbt-core-experimental-parser "$SP/distutils-precedence.pth" \
 && rm -rf "$SP"/pip "$SP"/pip-*.dist-info "$SP"/setuptools "$SP"/setuptools-*.dist-info "$SP"/_distutils_hack "$SP"/pkg_resources "$SP/pyarrow/include" \
 && rm -f "$SP"/pyarrow/libarrow_flight* \
 && find /opt/ads-venv -type d -name tests -prune -exec rm -rf {} + \
 && find /opt/ads-venv -type d -name __pycache__ -prune -exec rm -rf {} + \
 && find /opt/ads-venv -name '*.pyc' -delete \
 && mkdir -p /opt/ads-duckdb-ext \
 && /opt/ads-venv/bin/python3 -c "import duckdb; c=duckdb.connect(config={'extension_directory':'/opt/ads-duckdb-ext'}); c.execute('INSTALL ducklake'); c.execute('INSTALL sqlite'); c.execute('INSTALL postgres'); c.execute('INSTALL httpfs'); c.execute('LOAD ducklake'); c.execute('LOAD sqlite'); c.execute('LOAD postgres'); c.execute('LOAD httpfs'); c.close()" \
 && chmod -R a+rX /opt/ads-duckdb-ext \
 && useradd --system --uid 10001 --home-dir /data --shell /usr/sbin/nologin ads \
 && mkdir -p /data \
 && chown -R ads:ads /data /opt/ads-duckdb-ext
COPY --from=gobuild /out/ads /usr/local/bin/ads
COPY --from=olakebuild /out/ /usr/local/bin/
USER ads
ENV PATH=/opt/ads-venv/bin:$PATH \
    PYTHONDONTWRITEBYTECODE=1 \
    ADS_ADDR=:8080 \
    ADS_DATA_DIR=/data \
    ADS_MAX_UPLOAD_MB=20 \
    ADS_MAX_CONCURRENT_RUNS=2 \
    ADS_RUN_HISTORY_LIMIT=500 \
    ADS_DBT_BIN=/opt/ads-venv/bin/dbt \
    ADS_PYTHON_BIN=/opt/ads-venv/bin/python3 \
    ADS_DUCKDB_EXTENSION_DIR=/opt/ads-duckdb-ext \
    ADS_CDC_SYNC_INTERVAL=5m
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/ads"]
