package api_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redSun64/LakeRelay/internal/api"
)

func waitAssetExportJob(t *testing.T, e *testEnv, base, exportID string) api.BundleExportJob {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		code, body := e.do(http.MethodGet, base+"bundle/exports", nil, "")
		if code == http.StatusOK {
			var res struct {
				Exports []api.BundleExportJob `json:"exports"`
			}
			if err := json.Unmarshal(body, &res); err == nil {
				for _, j := range res.Exports {
					if j.ID == exportID && (j.Status == "completed" || j.Status == "failed" || j.Status == "canceled") {
						return j
					}
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("export job %s did not finish in time", exportID)
	return api.BundleExportJob{}
}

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

	// CSV async export + download
	code, b = e.do(http.MethodPost, url+"csv", nil, "")
	if code != http.StatusAccepted {
		t.Fatalf("CSV create %d %s", code, b)
	}
	var csvJob api.BundleExportJob
	if err := json.Unmarshal(b, &csvJob); err != nil {
		t.Fatal(err)
	}
	csvDone := waitAssetExportJob(t, e, base, csvJob.ID)
	if csvDone.Status != "completed" {
		t.Fatalf("CSV job failed: %+v", csvDone)
	}
	resp, err := e.client.Get(e.srv.URL + base + "bundle/exports/" + csvJob.ID + "/download")
	if err != nil {
		t.Fatal(err)
	}
	csvBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	records, err := csv.NewReader(bytes.NewReader(csvBytes)).ReadAll()
	if resp.StatusCode != 200 || err != nil || len(records) != 1202 || records[1201][0] != "上海,浦东" {
		t.Fatalf("CSV %d lines=%d err=%v %.180s", resp.StatusCode, len(records), err, csvBytes)
	}

	// Parquet async export + download
	code, b = e.do(http.MethodPost, url+"parquet", nil, "")
	if code != http.StatusAccepted {
		t.Fatalf("Parquet create %d %s", code, b)
	}
	var pqJob api.BundleExportJob
	if err := json.Unmarshal(b, &pqJob); err != nil {
		t.Fatal(err)
	}
	pqDone := waitAssetExportJob(t, e, base, pqJob.ID)
	if pqDone.Status != "completed" {
		t.Fatalf("Parquet job failed: %+v", pqDone)
	}
	resp, err = e.client.Get(e.srv.URL + base + "bundle/exports/" + pqJob.ID + "/download")
	if err != nil {
		t.Fatal(err)
	}
	pqBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.HasPrefix(pqBytes, []byte("PAR1")) || !bytes.HasSuffix(pqBytes, []byte("PAR1")) {
		t.Fatalf("Parquet %d %.120s", resp.StatusCode, pqBytes)
	}

	for path, want := range map[string]int{url + "sql": 400, base + "assets/missing/export?format=csv": 404} {
		if code, _ := e.do(http.MethodPost, path, nil, ""); code != want {
			t.Errorf("%s got %d", path, code)
		}
	}
}
