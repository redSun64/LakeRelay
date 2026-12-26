#!/usr/bin/env python3
"""dlt runner for Agent Data Studio (full + watermark incremental, Parquet).

Configuration is passed as a JSON file; secrets are only read from environment.
Source families reuse open-source dlt adapters (Apache-2.0):
  - postgresql -> postgresql+psycopg2
  - mysql      -> mysql+pymysql      (MySQL / MariaDB / OceanBase MySQL mode)
  - sqlserver  -> mssql+pymssql      (SQL Server; read_only=True session)
  - oracle     -> oracle+oracledb    (thin mode; optional python-oracledb package)
  - clickhouse -> clickhouse+http    (optional clickhouse-sqlalchemy package)
  - sqlite     -> sqlite:///         (built-in Python sqlite3)
  - dm         -> dm+dmPython        (optional Dameng dmPython/sqlalchemy_dm)
  - http       -> dlt.sources.rest_api   (built-in declarative REST API source)
  - s3         -> dlt.sources.filesystem (built-in S3/MinIO/RustFS/GCS scanner)
"""
import hashlib
import json
import os
import re
import ssl as ssl_mod
import sys
from datetime import datetime, timezone
from decimal import Decimal, InvalidOperation

import dlt
import sqlalchemy
from sqlalchemy import create_engine, text
from sqlalchemy.exc import OperationalError, SQLAlchemyError

IDENT_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_$]*$")
SOURCE_IDENT_RE = re.compile(r"^[A-Za-z0-9_][A-Za-z0-9_$-]*$")


def safe_ident(value: str, label: str, *, allow_hyphen: bool = False) -> str:
    value = str(value or "").strip()
    pattern = SOURCE_IDENT_RE if allow_hyphen else IDENT_RE
    if not value or len(value) > 128 or not pattern.match(value):
        raise ValueError(f"{label} 不是合法标识符: {value!r}")
    return value


def build_engine(cfg: dict, family: str, password: str):
    ssl_mode = str(cfg.get("ssl_mode") or "").strip().lower()
    timeout = int(cfg.get("query_timeout") or 15)
    timeout = max(1, min(timeout, 120))
    common = dict(
        username=cfg["username"],
        password=password,
        host=cfg["host"],
        port=int(cfg["port"]),
        database=cfg.get("database") or None,
    )
    if family == "postgresql":
        if not cfg.get("database"):
            raise ValueError("PostgreSQL 同步需要数据库名")
        ssl_mode = ssl_mode or "prefer"
        url = sqlalchemy.engine.URL.create("postgresql+psycopg2", **common)
        return create_engine(
            url,
            pool_pre_ping=True,
            connect_args={
                "connect_timeout": 5,
                "sslmode": ssl_mode,
                "options": f"-c statement_timeout={timeout * 1000}",
            },
        )
    if family == "mysql":
        url = sqlalchemy.engine.URL.create("mysql+pymysql", **common)
        connect_args = {
            "connect_timeout": 5,
            "read_timeout": timeout,
            "write_timeout": timeout,
            "charset": "utf8mb4",
        }
        ssl_mode = ssl_mode or "prefer"
        if ssl_mode == "disable":
            connect_args["ssl_disabled"] = True
        elif ssl_mode == "require":
            connect_args["ssl"] = ssl_mod._create_unverified_context()
        elif ssl_mode == "verify-full":
            ctx = ssl_mod.create_default_context()
            ctx.check_hostname = True
            ctx.verify_mode = ssl_mod.CERT_REQUIRED
            connect_args["ssl"] = ctx
        elif ssl_mode == "prefer":
            # Try TLS without verification first; caller performs a plaintext
            # fallback only if the TLS handshake/login cannot be established.
            connect_args["ssl"] = ssl_mod._create_unverified_context()
        else:
            raise ValueError(f"不支持的 MySQL TLS 模式: {ssl_mode}")
        return create_engine(url, pool_pre_ping=True, connect_args=connect_args)
    if family == "sqlserver":
        if not cfg.get("database"):
            raise ValueError("SQL Server 同步需要数据库名")
        ssl_mode = ssl_mode or "require"
        mapping = {"disable": "off", "prefer": "request", "require": "require"}
        if ssl_mode not in mapping:
            raise ValueError(
                f"SQL Server dlt 同步暂不支持 TLS 模式 {ssl_mode}（可选 disable/prefer/require）"
            )
        url = sqlalchemy.engine.URL.create("mssql+pymssql", **common)
        return create_engine(
            url,
            pool_pre_ping=True,
            connect_args={
                "login_timeout": 5,
                "timeout": timeout,
                "encryption": mapping[ssl_mode],
                "read_only": True,
                "appname": "agent-data-studio",
            },
        )
    if family == "oracle":
        try:
            import oracledb  # noqa: F401
        except ImportError as exc:
            raise ValueError("Oracle dlt 同步需要安装 python-oracledb（纯 Python thin 模式，免装 Instant Client）") from exc
        if not cfg.get("database"):
            raise ValueError("Oracle 同步需要填写 Service Name / 数据库名")
        url = sqlalchemy.engine.URL.create(
            "oracle+oracledb",
            username=cfg["username"],
            password=password,
            host=cfg["host"],
            port=int(cfg.get("port") or 1521),
            query={"service_name": cfg["database"]},
        )
        return create_engine(url, pool_pre_ping=True)
    if family == "clickhouse":
        try:
            import clickhouse_sqlalchemy  # noqa: F401
        except ImportError as exc:
            raise ValueError("ClickHouse dlt 同步需要安装 clickhouse-sqlalchemy") from exc
        url = sqlalchemy.engine.URL.create(
            "clickhouse+http",
            username=cfg.get("username") or "default",
            password=password,
            host=cfg["host"],
            port=int(cfg.get("port") or 8123),
            database=cfg.get("database") or "default",
        )
        return create_engine(url, pool_pre_ping=True)
    if family == "sqlite":
        db_path = str(cfg.get("database") or "").strip()
        if not db_path:
            raise ValueError("SQLite 同步需要填写数据库文件路径")
        url = f"sqlite:///file:{db_path}?mode=ro&uri=true"
        return create_engine(url, pool_pre_ping=True)
    if family == "dm":
        try:
            import dmPython  # noqa: F401
        except ImportError as exc:
            raise ValueError("达梦 dlt 同步需要安装 dmPython 与 sqlalchemy_dm 驱动") from exc
        url = sqlalchemy.engine.URL.create(
            "dm+dmPython",
            username=cfg["username"],
            password=password,
            host=cfg["host"],
            port=int(cfg.get("port") or 5236),
        )
        return create_engine(url, pool_pre_ping=True)
    raise ValueError(f"不支持的源家族: {family}")


def open_engine(cfg: dict, family: str, password: str):
    engine = build_engine(cfg, family, password)
    try:
        with engine.connect() as conn:
            conn.execute(text("SELECT 1"))
        return engine
    except (OperationalError, SQLAlchemyError):
        ssl_mode = str(cfg.get("ssl_mode") or "").strip().lower()
        if family == "mysql" and (ssl_mode in ("", "prefer")):
            # MySQL/MariaDB "prefer": retry without TLS only if the first attempt
            # failed before any data query ran.
            plain_cfg = dict(cfg)
            plain_cfg["ssl_mode"] = "disable"
            plain = build_engine(plain_cfg, family, password)
            with plain.connect() as conn:
                conn.execute(text("SELECT 1"))
            engine.dispose()
            return plain
        raise


def sqlserver_watermark(conn, schema: str, table: str, column: str, watermark: str) -> str:
    # DuckDB serializes staged timestamps in UTC with a zone suffix. SQL
    # Server datetime/datetime2 columns expect a zone-free ISO value.
    storage_type = conn.execute(
        text(
            "SELECT DATA_TYPE FROM INFORMATION_SCHEMA.COLUMNS "
            "WHERE TABLE_SCHEMA=:schema AND TABLE_NAME=:table AND COLUMN_NAME=:column"
        ),
        {"schema": schema, "table": table, "column": column},
    ).scalar_one()
    if storage_type not in {"date", "datetime", "datetime2", "smalldatetime", "datetimeoffset"}:
        return watermark
    parsed = datetime.fromisoformat(watermark)
    if parsed.tzinfo is not None:
        parsed = parsed.astimezone(timezone.utc)
    if storage_type == "date":
        return parsed.date().isoformat()
    if storage_type == "datetimeoffset":
        return parsed.isoformat()
    return parsed.replace(tzinfo=None).isoformat()


def apply_transform(val, transform: str):
    if val is None or not transform or transform == "passthrough":
        return val
    if transform == "mask_phone":
        s = str(val)
        if len(s) >= 7:
            return s[:3] + "****" + s[-4:]
        return "****"
    if transform == "mask_email":
        s = str(val)
        if "@" in s:
            local, domain = s.split("@", 1)
            return (local[:1] if local else "") + "***@" + domain
        return "***"
    if transform == "sha256":
        return hashlib.sha256(str(val).encode("utf-8")).hexdigest()[:16]
    return val


def cast_target_type(val, target_type: str):
    if val is None or not target_type:
        return val
    t = target_type.strip().upper()
    try:
        if t in ("BIGINT", "INT", "INTEGER"):
            return int(Decimal(str(val)))
        if t == "DOUBLE":
            return float(val)
        if t.startswith("DECIMAL"):
            return Decimal(str(val))
        if t in ("VARCHAR", "TEXT"):
            return str(val)
        if t == "BOOLEAN":
            if isinstance(val, bool):
                return val
            return str(val).strip().lower() in ("1", "true", "yes", "y", "t")
    except (ValueError, TypeError, InvalidOperation):
        return val
    return val


def coerce_filter_param(conn, family: str, schema: str, table: str, value, col_type: str):
    if value is None or not isinstance(value, str):
        return value
    t = (col_type or "").lower()
    if family == "sqlserver" and any(k in t for k in ("date", "time")):
        try:
            parsed = datetime.fromisoformat(value)
        except ValueError:
            return value
        if parsed.tzinfo is not None:
            parsed = parsed.astimezone(timezone.utc)
        if t.strip() == "date":
            return parsed.date().isoformat()
        if "datetimeoffset" in t:
            return parsed.isoformat()
        return parsed.replace(tzinfo=None).isoformat()
    return value


def apply_row_mappings(raw: dict, active_mappings: list) -> dict:
    if not active_mappings:
        return raw
    mapped = {}
    for m in active_mappings:
        v = raw.get(m["src"])
        v = apply_transform(v, m["transform"])
        v = cast_target_type(v, m["target_type"])
        mapped[m["dst"]] = v
    return mapped


def build_active_mappings(raw_mappings: list, pk: str):
    active_mappings = []
    effective_pk = pk
    for m in (raw_mappings or []):
        if not isinstance(m, dict):
            continue
        if not m.get("enabled", True) or m.get("transform") == "drop":
            continue
        src = safe_ident(m.get("sourceColumn"), "sourceColumn")
        dst = safe_ident(m.get("targetColumn") or src, "targetColumn")
        if src == pk:
            effective_pk = dst
        active_mappings.append({
            "src": src,
            "dst": dst,
            "transform": str(m.get("transform") or "passthrough"),
            "target_type": str(m.get("targetType") or ""),
        })
    return active_mappings, effective_pk


def run_http_dlt_source(cfg: dict, password: str, active_mappings: list, effective_pk: str, state: dict):
    """Unified adapter for dlt built-in declarative rest_api source (zero new deps)."""
    from dlt.sources.rest_api import rest_api_resources

    host = str(cfg.get("host") or "").strip()
    if host.startswith("http://") or host.startswith("https://"):
        base_url = host
    else:
        scheme = "http" if str(cfg.get("ssl_mode") or "").lower() == "disable" else "https"
        port = int(cfg.get("port") or 0)
        port_part = f":{port}" if port and port not in (80, 443) else ""
        base_url = f"{scheme}://{host}{port_part}"
    path = str(cfg.get("source_table") or cfg.get("source_schema") or "").strip()
    if not path:
        raise ValueError("HTTP / REST API 同步需要在 source_table 填写接口路径")
    client_cfg = {"base_url": base_url}
    if password:
        user = str(cfg.get("username") or "").strip()
        if user:
            client_cfg["auth"] = {"type": "http_basic", "username": user, "password": password}
        else:
            client_cfg["auth"] = {"type": "bearer", "token": password}
    rest_cfg = {
        "client": client_cfg,
        "resources": [
            {
                "name": cfg.get("resource_name") or "api_data",
                "endpoint": {"path": path},
                "primary_key": effective_pk or None,
                "write_disposition": "merge" if effective_pk else "replace",
            }
        ],
    }
    raw_resources = rest_api_resources(rest_cfg)

    @dlt.resource(
        name=cfg.get("resource_name") or "api_data",
        primary_key=effective_pk or None,
        write_disposition="merge" if effective_pk else "replace",
    )
    def mapped_rows():
        for res in raw_resources:
            for item in res:
                raw = dict(item) if isinstance(item, dict) else {"value": item}
                state["rows_yielded"] += 1
                yield apply_row_mappings(raw, active_mappings)

    return mapped_rows()


def run_s3_dlt_source(cfg: dict, password: str, active_mappings: list, effective_pk: str, state: dict):
    """Unified adapter for dlt built-in filesystem source (S3/RustFS/MinIO/GCS)."""
    from dlt.sources.filesystem import filesystem, read_csv, read_jsonl, read_parquet

    bucket = str(cfg.get("database") or "").strip()
    if not bucket:
        raise ValueError("S3 同步需要填写 Bucket 名称（database 字段）")
    prefix = str(cfg.get("source_schema") or "").strip().strip("/")
    file_glob = str(cfg.get("source_table") or "*").strip()
    bucket_url = f"s3://{bucket}" + (f"/{prefix}" if prefix else "")
    kwargs = {"bucket_url": bucket_url, "file_glob": file_glob}
    if cfg.get("username") and password:
        creds = {
            "aws_access_key_id": cfg["username"],
            "aws_secret_access_key": password,
        }
        host = str(cfg.get("host") or "").strip()
        if host:
            if not host.startswith("http://") and not host.startswith("https://"):
                scheme = "http" if str(cfg.get("ssl_mode") or "").lower() == "disable" else "https"
                port = int(cfg.get("port") or 0)
                host = f"{scheme}://{host}" + (f":{port}" if port and port not in (80, 443) else "")
            creds["endpoint_url"] = host
        kwargs["credentials"] = creds
    files = filesystem(**kwargs)
    low = file_glob.lower()
    if low.endswith(".csv"):
        reader = files | read_csv()
    elif low.endswith(".jsonl") or low.endswith(".ndjson") or low.endswith(".json"):
        reader = files | read_jsonl()
    else:
        reader = files | read_parquet()

    @dlt.resource(
        name=cfg.get("resource_name") or "s3_data",
        primary_key=effective_pk or None,
        write_disposition="merge" if effective_pk else "replace",
    )
    def mapped_rows():
        for item in reader:
            raw = dict(item) if isinstance(item, dict) else {"value": item}
            state["rows_yielded"] += 1
            yield apply_row_mappings(raw, active_mappings)

    return mapped_rows()


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: dlt_runner.py <config.json>", file=sys.stderr)
        return 2
    with open(sys.argv[1], "r", encoding="utf-8") as fh:
        cfg = json.load(fh)

    password = os.environ.get("ADS_SOURCE_PASSWORD") or os.environ.get("ADS_PG_PASSWORD", "")
    family = (cfg.get("family") or "postgresql").strip().lower()
    bucket_url = cfg["bucket_url"]
    dataset_name = cfg.get("dataset_name") or "data"
    state = {"rows_yielded": 0}

    # Non-SQL dlt adapters share the exact same Parquet output contract.
    if family in ("http", "s3"):
        pk = str(cfg.get("primary_key") or "").strip()
        active_mappings, effective_pk = build_active_mappings(cfg.get("column_mappings") or [], pk)
        src = (
            run_http_dlt_source(cfg, password, active_mappings, effective_pk, state)
            if family == "http"
            else run_s3_dlt_source(cfg, password, active_mappings, effective_pk, state)
        )
        pipeline = dlt.pipeline(
            pipeline_name=cfg["pipeline_name"],
            destination=dlt.destinations.filesystem(bucket_url=bucket_url),
            dataset_name=dataset_name,
            pipelines_dir=cfg["pipelines_dir"],
            dev_mode=False,
            full_refresh=False,
        )
        info = pipeline.run(src, loader_file_format="parquet")
        packages = [
            {"load_id": getattr(pkg, "load_id", ""), "state": str(getattr(pkg, "state", ""))}
            for pkg in (info.load_packages or [])
        ]
        result = {
            "load_packages": packages,
            "rows_yielded": state["rows_yielded"],
            "dataset_name": dataset_name,
            "pipeline_name": cfg["pipeline_name"],
            "state_path": os.path.join(cfg["pipelines_dir"], cfg["pipeline_name"], "state.json"),
        }
        print("ADS_DLT_RESULT " + json.dumps(result, ensure_ascii=False))
        return 0

    engine = open_engine(cfg, family, password)

    default_schema = {
        "postgresql": "public",
        "mysql": cfg.get("database") or "",
        "sqlserver": "dbo",
        "clickhouse": "default",
        "sqlite": "main",
    }.get(family, "public")
    schema = safe_ident(cfg.get("source_schema") or default_schema, "source_schema", allow_hyphen=True)
    table = safe_ident(cfg.get("source_table"), "source_table", allow_hyphen=True)
    pk = safe_ident(cfg.get("primary_key"), "primary_key")
    cursor = str(cfg.get("cursor_field") or "").strip()
    if cursor:
        cursor = safe_ident(cursor, "cursor_field")
    mode = cfg.get("mode") or "incremental"
    watermark = cfg.get("watermark") or ""

    active_mappings, effective_pk = build_active_mappings(cfg.get("column_mappings") or [], pk)

    preparer = engine.dialect.identifier_preparer
    q_schema = preparer.quote(schema)
    q_table = preparer.quote(table)
    q_cursor = preparer.quote(cursor) if cursor else ""

    # Only fetch columns we actually need (avoid SELECT * waste on wide tables).
    if active_mappings:
        select_cols = []
        seen_src = set()
        for m in active_mappings:
            if m["src"] not in seen_src:
                select_cols.append(preparer.quote(m["src"]))
                seen_src.add(m["src"])
        # Ensure primary key / cursor columns exist if needed for merge/watermark checks.
        if pk not in seen_src:
            select_cols.append(preparer.quote(pk))
            seen_src.add(pk)
        if cursor and cursor not in seen_src:
            select_cols.append(preparer.quote(cursor))
            seen_src.add(cursor)
        select_expr = ", ".join(select_cols)
    else:
        select_expr = "*"

    state = {"rows_yielded": 0}

    @dlt.resource(name=cfg.get("resource_name") or table, primary_key=effective_pk, write_disposition="merge")
    def rows():
        params = {}
        where_parts = []
        filter_sql = str(cfg.get("filter_sql") or "").strip()
        filter_params = cfg.get("filter_params") or {}
        filter_types = cfg.get("filter_param_types") or {}
        if filter_sql:
            if not isinstance(filter_params, dict):
                raise ValueError("filter_params 必须是对象")
            # Always parenthesize the user filter so OR clauses can never bypass watermark!
            where_parts.append(f"({filter_sql})")
            for k, v in filter_params.items():
                if not re.match(r"^ads_f_\d+$", str(k)):
                    raise ValueError(f"非法过滤参数名: {k!r}")
                params[k] = v
        # Avoid forcing ORDER BY on source DB for full extracts (prevents expensive filesort).
        if mode == "incremental" and cursor and watermark:
            where_parts.append(f"({q_cursor} >= :ads_watermark)")
            params["ads_watermark"] = watermark
        stmt_text = f"SELECT {select_expr} FROM {q_schema}.{q_table}"
        if where_parts:
            stmt_text += " WHERE " + " AND ".join(where_parts)
        with engine.connect() as conn:
            trans = conn.begin()
            result = None
            try:
                if family == "postgresql":
                    conn.execute(text("SET TRANSACTION READ ONLY"))
                elif family == "mysql":
                    conn.execute(text("START TRANSACTION READ ONLY"))
                if family == "sqlserver" and "ads_watermark" in params:
                    params["ads_watermark"] = sqlserver_watermark(conn, schema, table, cursor, watermark)
                if filter_sql and family == "sqlserver":
                    for k in list(filter_params.keys()):
                        params[k] = coerce_filter_param(conn, family, schema, table, params[k], str(filter_types.get(k) or ""))
                result = conn.execution_options(stream_results=True).execute(
                    text(stmt_text), params
                )
                while True:
                    chunk = result.fetchmany(1000)
                    if not chunk:
                        break
                    for row in chunk:
                        raw = dict(row._mapping)
                        raw = apply_row_mappings(raw, active_mappings)
                        state["rows_yielded"] += 1
                        yield raw
                    print(
                        "ADS_DLT_PROGRESS " + json.dumps({"rows": state["rows_yielded"]}, ensure_ascii=False),
                        flush=True,
                    )
            finally:
                if result is not None:
                    try:
                        result.close()
                    except Exception:
                        pass
                trans.rollback()

    bucket_url = cfg["bucket_url"]
    dataset_name = cfg.get("dataset_name") or "data"
    pipeline = dlt.pipeline(
        pipeline_name=cfg["pipeline_name"],
        destination=dlt.destinations.filesystem(bucket_url=bucket_url),
        dataset_name=dataset_name,
        pipelines_dir=cfg["pipelines_dir"],
        dev_mode=False,
        full_refresh=False,
    )
    info = pipeline.run(rows(), loader_file_format="parquet")
    packages = []
    for pkg in (info.load_packages or []):
        packages.append({"load_id": getattr(pkg, "load_id", ""), "state": str(getattr(pkg, "state", ""))})
    result = {
        "load_packages": packages,
        "rows_yielded": state["rows_yielded"],
        "dataset_name": dataset_name,
        "pipeline_name": cfg["pipeline_name"],
        "state_path": os.path.join(cfg["pipelines_dir"], cfg["pipeline_name"], "state.json"),
    }
    print("ADS_DLT_RESULT " + json.dumps(result, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:  # noqa: BLE001
        print(f"DLT_RUNNER_ERROR: {exc}", file=sys.stderr)
        sys.exit(1)
