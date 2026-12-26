package cdcpipeline

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/redSun64/agent-data-studio/internal/model"
)

func TestOLakeCheckpointRoundTripAndSummary(t *testing.T) {
	pgState := []byte(`{"type":"STREAM","version":10,"global":{"state":{"lsn":"0/16B6C50"},"streams":["public.orders"]},"streams":[]}`)
	encoded, err := encodeOLakeCheckpoint(model.FamilyPostgreSQL, pgState)
	if err != nil {
		t.Fatal(err)
	}
	cp, ok := decodeOLakeCheckpoint(encoded)
	if !ok {
		t.Fatalf("expected valid olake checkpoint, got %s", encoded)
	}
	if cp.Engine != "olake" || cp.Family != model.FamilyPostgreSQL || cp.Position != "LSN 0/16B6C50" {
		t.Fatalf("unexpected checkpoint: %+v", cp)
	}
	if string(cp.State) != string(pgState) {
		t.Fatalf("state mismatch: %s", string(cp.State))
	}

	myState := []byte(`{"type":"STREAM","version":10,"global":{"state":{"server_id":123,"state":{"position":{"Name":"mysql-bin.000003","Pos":456}}},"streams":["shop.orders"]}}`)
	myEnc, err := encodeOLakeCheckpoint(model.FamilyMySQL, myState)
	if err != nil {
		t.Fatal(err)
	}
	myCP, ok := decodeOLakeCheckpoint(myEnc)
	if !ok || myCP.Position != "mysql-bin.000003:456" {
		t.Fatalf("unexpected mysql checkpoint: ok=%v cp=%+v", ok, myCP)
	}

	if _, ok := decodeOLakeCheckpoint(`{"type":"postgres","lsn":"0/1"}`); ok {
		t.Fatal("legacy native position must not decode as olake checkpoint")
	}

	mongoState := []byte(`{"type":"STREAM","version":10,"global":{"state":{"resume_token":"8267ABCD"}},"streams":[]}`)
	if pos := summarizeOLakePosition(model.FamilyMongoDB, mongoState); pos != "TOKEN 8267ABCD" {
		t.Fatalf("unexpected mongo position: %s", pos)
	}
	oracleState := []byte(`{"type":"STREAM","version":10,"global":{"state":{"scn":123456}},"streams":[]}`)
	if pos := summarizeOLakePosition(model.FamilyOracle, oracleState); pos != "SCN 123456" {
		t.Fatalf("unexpected oracle position: %s", pos)
	}
	mssqlState := []byte(`{"type":"STREAM","version":10,"global":{"state":{"change_version":42}},"streams":[]}`)
	if pos := summarizeOLakePosition(model.FamilySQLServer, mssqlState); pos != "VER 42" {
		t.Fatalf("unexpected mssql position: %s", pos)
	}
}

func TestBuildOLakeSourceAndDestConfigs(t *testing.T) {
	pgConn := model.Connection{Host: "pg", Port: 5432, Database: "app", Username: "repl", SSLMode: "prefer"}
	pgCfg, err := buildOLakeSourceConfig(model.FamilyPostgreSQL, pgConn, "secret", "public", "ads_slot", "ads_pub")
	if err != nil {
		t.Fatal(err)
	}
	if pgCfg["host"] != "pg" || pgCfg["database"] != "app" {
		t.Fatalf("unexpected pg config: %#v", pgCfg)
	}
	um := pgCfg["update_method"].(map[string]any)
	if um["replication_slot"] != "ads_slot" || um["publication"] != "ads_pub" || um["initial_wait_time"] != OLakeMinInitialWaitSeconds {
		t.Fatalf("unexpected pg update_method: %#v", um)
	}
	ssl := pgCfg["ssl"].(map[string]any)
	if ssl["mode"] != "disable" {
		t.Fatalf("expected prefer to map to disable, got %#v", ssl)
	}

	myConn := model.Connection{Host: "mysql", Port: 3306, Database: "shop", Username: "repl", SSLMode: "require"}
	myCfg, err := buildOLakeSourceConfig(model.FamilyMySQL, myConn, "secret", "shop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if myCfg["hosts"] != "mysql" {
		t.Fatalf("mysql expects 'hosts' field, got %#v", myCfg)
	}
	mySSL := myCfg["ssl"].(map[string]any)
	if mySSL["mode"] != "require" {
		t.Fatalf("unexpected mysql ssl: %#v", mySSL)
	}

	dst := buildOLakeDestConfig("/tmp/olake-out")
	if dst["type"] != "PARQUET" || dst["writer"].(map[string]any)["local_path"] != "/tmp/olake-out" {
		t.Fatalf("unexpected destination config: %#v", dst)
	}

	// Verify all remaining OLake Go v1.3.2 connector adapters emit valid config maps.
	for _, fam := range []string{
		model.FamilySQLServer, model.FamilyMongoDB, model.FamilyOracle,
		model.FamilyKafka, model.FamilyS3, model.FamilyDB2,
	} {
		c := model.Connection{Host: "h.local", Port: 1234, Database: "db", Username: "u", SSLMode: "require"}
		cfg, cerr := buildOLakeSourceConfig(fam, c, "secret", "pref", "", "")
		if cerr != nil || len(cfg) == 0 {
			t.Fatalf("family %s failed: cfg=%#v err=%v", fam, cfg, cerr)
		}
		if model.OLakeDriverName(fam) == "" {
			t.Fatalf("missing OLake driver name for %s", fam)
		}
	}
}

func TestBuildOLakeSelectedStreams(t *testing.T) {
	avail := []byte(`{"streams":[{"stream":{"name":"users","namespace":"public"}},{"stream":{"name":"Orders","namespace":"public"}}]}`)
	sel, id, err := buildOLakeSelectedStreams(avail, "public", "orders")
	if err != nil {
		t.Fatal(err)
	}
	if id != "public.Orders" {
		t.Fatalf("expected case-preserving id public.Orders, got %s", id)
	}
	var parsed struct {
		SelectedStreams map[string][]map[string]any `json:"selected_streams"`
	}
	if err := json.Unmarshal(sel, &parsed); err != nil {
		t.Fatal(err)
	}
	entries := parsed.SelectedStreams["public"]
	if len(entries) != 1 || entries[0]["sync_mode"] != "cdc" || entries[0]["stream_name"] != "Orders" || entries[0]["normalization"] != true {
		t.Fatalf("unexpected selected_streams: %s", string(sel))
	}
	if _, _, err := buildOLakeSelectedStreams(avail, "public", "missing"); err == nil {
		t.Fatal("expected missing stream error")
	}
}

func TestBuildFoldOLakeSQL(t *testing.T) {
	cols := []model.Column{
		{Name: "id", Type: "BIGINT"},
		{Name: "phone", Type: "VARCHAR"},
		{Name: "email", Type: "VARCHAR"},
		{Name: "secret", Type: "VARCHAR"},
		{Name: "dropme", Type: "VARCHAR"},
	}
	plan, err := BuildMappingPlan(cols, []string{"id"}, []model.SyncColumnMapping{
		{SourceColumn: "id", TargetColumn: "order_id", TargetType: "BIGINT", Enabled: true, Transform: "passthrough"},
		{SourceColumn: "phone", TargetColumn: "phone_mask", TargetType: "VARCHAR", Enabled: true, Transform: "mask_phone"},
		{SourceColumn: "email", TargetColumn: "email_mask", TargetType: "VARCHAR", Enabled: true, Transform: "mask_email"},
		{SourceColumn: "secret", TargetColumn: "secret_hash", TargetType: "VARCHAR", Enabled: true, Transform: "sha256"},
		{SourceColumn: "dropme", TargetColumn: "dropme", TargetType: "VARCHAR", Enabled: false, Transform: "drop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	present := map[string]string{
		"id":               "id",
		"phone":            "phone",
		"email":            "email",
		"secret":           "secret",
		"_op_type":         "_op_type",
		"_olake_timestamp": "_olake_timestamp",
		"_cdc_timestamp":   "_cdc_timestamp",
		"_cdc_lsn":         "_cdc_lsn",
	}
	q, err := buildFoldOLakeSQL("read_parquet('x.parquet')", present, plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`PARTITION BY "id"`,
		`"_cdc_timestamp" DESC NULLS LAST`,
		`TRY_CAST('0x' || split_part("_cdc_lsn", '/', 1) AS UBIGINT) DESC NULLS LAST`,
		`"_olake_timestamp" DESC NULLS LAST`,
		`AS "order_id"`,
		`AS "phone_mask"`,
		`AS "email_mask"`,
		`substr(sha256(`,
		`AS "__cdc_deleted"`,
		`= 'd'`,
	} {
		if !strings.Contains(q, want) {
			t.Errorf("fold SQL missing %q:\n%s", want, q)
		}
	}
	if strings.Contains(q, "dropme") {
		t.Errorf("dropped column should not appear in fold SQL:\n%s", q)
	}
}
