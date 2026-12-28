"""Run in an isolated runtime with ADS_DB_DSN, S3 credentials and a test bucket.
Usage: python test_dlt_resume.py runner.py s3://bucket/prefix
Use a disposable PostgreSQL database (source and checkpoint schema)."""
import json
import os
from pathlib import Path
import hashlib
import subprocess
import sys
import tempfile
import uuid

import psycopg2
import pyarrow.parquet as pq
import s3fs

runner = Path(sys.argv[1]).resolve()
db = psycopg2.connect(os.environ["ADS_DB_DSN"])
db.autocommit = True
cur = db.cursor()
name = "resume_" + uuid.uuid4().hex[:12]
cur.execute(f"CREATE TABLE {name}(id bigint primary key,label text)")
cur.execute(f"INSERT INTO {name} SELECT i*3,md5(i::text) FROM generate_series(1,50003) i")
args = db.get_dsn_parameters()
cfg = dict(host=args["host"], username=args["user"], port=args.get("port") or 5432,
           database=args["dbname"], source_table=name, primary_key="id", mode="full",
           pipeline_name=name, checkpoint_id=name, bucket_url=sys.argv[2]+"/"+name)
fs = s3fs.S3FileSystem(endpoint_url=os.environ.get("AWS_ENDPOINT_URL"))
os.environ["ADS_BACKFILL_ROWS"] = "10000"


def run(interrupt):
    with tempfile.TemporaryDirectory() as work:
        config = Path(work, "config.json")
        config.write_text(json.dumps(dict(cfg, pipelines_dir=work)))
        child = subprocess.Popen([sys.executable, runner, config], cwd=work, stdout=subprocess.PIPE, text=True)
        try:
            parts = []
            for line in child.stdout:
                print(line.strip(), flush=True)
                if line.startswith("ADS_DLT_PROGRESS "):
                    parts.append(json.loads(line.split(" ", 1)[1])["part"])
                    if interrupt and len(parts) == 2:
                        child.kill()
                        child.wait()
                        return
            assert child.wait() == 0 and not interrupt
            assert parts == [3, 4, 5, 6], parts
            return json.loads(Path(work, "manifest.json").read_text())
        finally:
            if child.poll() is None:
                child.kill()
                child.wait()


run(True)
cur.execute("SELECT files FROM ads_dlt_backfill WHERE batch_id=%s AND part=1", (name,))
first = next(iter(cur.fetchone()[0]))
bucket = cfg["bucket_url"].split("/")[2]
fs.copy(bucket + "/" + first, cfg["bucket_url"] + "/parts/orphan/duplicate.parquet")
manifest = run(False)
assert first in manifest and len(manifest) == 6
actual = []
for key, size in manifest.items():
    with fs.open(bucket + "/" + key, "rb") as f:
        assert f.size == size
        for row in pq.read_table(f, columns=["id", "label"]).to_pylist():
            actual.append((row["id"], row["label"]))
cur.execute(f"SELECT id,label FROM {name} ORDER BY id")
assert sorted(actual) == cur.fetchall()
assert len(set(k for k, _ in actual)) == len(actual) == 50003
print("PASS 50003 rows, unique keys, all values equal, orphan ignored")
