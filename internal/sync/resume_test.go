package sync

import (
	"context"
	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/ducklake"
	"github.com/redSun64/LakeRelay/internal/engine"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
	"os"
	"testing"
)

// Use a disposable PG database with public.orders and a fresh S3 bucket.
// Run twice with the same ADS_TEST_RESUME_ID, killing the first process after
// a committed range. Each process uses a fresh local workspace.
func TestResumePGS3(t *testing.T) {
	id := os.Getenv("ADS_TEST_RESUME_ID")
	if id == "" {
		t.Skip("requires disposable PG + S3")
	}
	ctx := context.Background()
	dir := t.TempDir()
	dsn := os.Getenv("ADS_DB_DSN")
	st, err := store.OpenConfigured("postgres", "", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dl := ducklake.NewManager(st, dir)
	dl.Catalog = ducklake.CatalogConfig{Driver: "postgres", DSN: dsn, Storage: ducklake.StorageConfig{
		Mode: "s3", Bucket: os.Getenv("ADS_S3_BUCKET"), Endpoint: os.Getenv("AWS_ENDPOINT_URL"), Region: "us-east-1", PathStyle: true, AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"), SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY")}}
	eng := engine.New(dir)
	eng.PinResolver = dl
	if _, err = st.GetSyncJob(ctx, "default", id); err != nil {
		pass, e := direct.EncryptPassword(os.Getenv("ADS_SOURCE_PASSWORD"), dir)
		if e != nil {
			t.Fatal(e)
		}
		c, e := st.CreateConnection(ctx, model.Connection{WorkspaceID: "default", Name: id, Kind: "postgres", Dialect: "postgresql", Purpose: "sync", AllowSync: true, Host: os.Getenv("ADS_TEST_PG_HOST"), Port: 5432, Database: "postgres", Username: "postgres", SSLMode: "disable", Schema: "public", EncryptedPassword: pass})
		if e != nil {
			t.Fatal(e)
		}
		_, e = st.CreateSyncJob(ctx, model.SyncJob{ID: id, WorkspaceID: "default", Name: id, ConnectionID: c.ID, SourceSchema: "public", SourceTable: "orders", TargetTable: id, Mode: "full", PrimaryKey: "id", StorageMode: "s3"})
		if e != nil {
			t.Fatal(e)
		}
	}
	r := Runner{Store: st, Engine: eng, DuckLake: dl, DataDir: dir, OnProgress: func(_ string, ev map[string]any) { t.Log(ev["runKey"], ev["stage"], ev["rows"]) }}
	result, err := r.Run(ctx, "default", id, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Batch.Status != "confirmed" || result.Batch.RowCount != 50003 {
		t.Fatalf("unexpected %s %d", result.Batch.Status, result.Batch.RowCount)
	}
}
