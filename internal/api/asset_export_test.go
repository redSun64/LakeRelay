package api_test

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullTableExport(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/workspaces/default/"
	file := filepath.Join(t.TempDir(), "sales.csv")
	if err := os.WriteFile(file, []byte("region,amount\n"+strings.Repeat("\"上海,浦东\",1200\n", 1201)), 0600); err != nil {
		t.Fatal(err)
	}
	code, b := e.upload(base+"import", file, map[string]string{"sheet": "sales", "table": "sales", "mode": "new"}, "")
	if code != 201 {
		t.Fatalf("import %d %s", code, b)
	}
	id := decodeMap(t, b)["asset"].(map[string]any)["id"].(string)
	url := base + "assets/" + id + "/export?format="
	code, b = e.do("GET", url+"csv", nil, "")
	records, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if code != 200 || err != nil || len(records) != 1202 || records[1201][0] != "上海,浦东" {
		t.Fatalf("CSV %d lines=%d err=%v %.180s", code, len(records), err, b)
	}
	code, b = e.do("GET", url+"parquet", nil, "")
	if code != 200 || !bytes.HasPrefix(b, []byte("PAR1")) || !bytes.HasSuffix(b, []byte("PAR1")) {
		t.Fatalf("Parquet %d %.120s", code, b)
	}
	for path, want := range map[string]int{url + "sql": 400, base + "assets/missing/export?format=csv": 404} {
		if code, _ := e.do("GET", path, nil, ""); code != want {
			t.Errorf("%s got %d", path, code)
		}
	}
}
