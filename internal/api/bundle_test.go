package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/redSun64/LakeRelay/internal/api"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

func TestBundleExportImportAppsAndRelease(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	wsID := "default"

	conn, err := env.st.CreateConnection(ctx, model.Connection{
		WorkspaceID: wsID, Name: "src_apps", Kind: "postgres", Family: model.FamilyPostgreSQL,
		Dialect: "postgres", Purpose: "direct", Host: "db.internal", Port: 5432,
		Database: "orders", Schema: "public", Username: "readonly", AllowDirectQuery: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	tool, err := env.st.CreateTool(ctx, model.Tool{
		WorkspaceID: wsID, Name: "t_apps", Kind: "sql", ConnectionID: conn.ID,
		Description: "apps tool", Content: "SELECT 1 AS ok", SourceMode: "direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	chart, err := env.st.SaveChart(ctx, wsID, model.Chart{ToolID: tool.ID, Name: "chart_apps", Kind: "bar", X: "a", Y: []string{"b"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.CreateEndpoint(ctx, model.Endpoint{
		WorkspaceID: wsID, Name: "ep_apps", Slug: "ep-apps", ToolIDs: []string{tool.ID}, AppIDs: []string{chart.ID},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.CreateRelease(ctx, store.ReleaseInput{WorkspaceID: wsID, Summary: "initial", Author: "tester"}); err != nil {
		t.Fatal(err)
	}
	dst, err := env.st.CreateWorkspace(ctx, model.Workspace{Slug: "dst-apps", Name: "Dest Apps"})
	if err != nil {
		t.Fatal(err)
	}

	code, body := env.do(http.MethodPost, "/api/workspaces/"+wsID+"/bundle/export", map[string]any{
		"format": "zip",
		"include": map[string]bool{
			"connections": true, "tools": true, "apps": true, "endpoints": true, "releases": true,
		},
	}, "")
	if code != http.StatusAccepted {
		t.Fatalf("export expected 202, got %d: %s", code, string(body))
	}
	var job api.BundleExportJob
	if err := json.Unmarshal(body, &job); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && job.Status != "completed" {
		lc, lbody := env.do(http.MethodGet, "/api/workspaces/"+wsID+"/bundle/exports", nil, "")
		if lc == http.StatusOK {
			var listResp struct {
				Exports []api.BundleExportJob `json:"exports"`
			}
			_ = json.Unmarshal(lbody, &listResp)
			for _, ex := range listResp.Exports {
				if ex.ID == job.ID {
					if ex.Status == "failed" {
						t.Fatalf("export failed: %s", ex.Error)
					}
					job = ex
				}
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if job.Status != "completed" {
		t.Fatalf("export did not complete: %s", job.Status)
	}
	resp, err := env.client.Get(env.srv.URL + "/api/workspaces/" + wsID + "/bundle/exports/" + job.ID + "/download")
	if err != nil {
		t.Fatal(err)
	}
	zipBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatal(err)
	}
	foundApps, foundRelease := false, false
	for _, f := range zr.File {
		switch f.Name {
		case "config/apps.json":
			foundApps = true
		case "config/release.json":
			foundRelease = true
		case "config/endpoints.json":
			rc, _ := f.Open()
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			if !strings.Contains(string(data), "appIds") {
				t.Fatalf("endpoints export missing appIds: %s", string(data))
			}
		}
	}
	if !foundApps || !foundRelease {
		t.Fatalf("expected apps.json and release.json in bundle, apps=%v release=%v", foundApps, foundRelease)
	}

	var impBuf bytes.Buffer
	imw := multipart.NewWriter(&impBuf)
	_ = imw.WriteField("conflictMode", "rename")
	_ = imw.WriteField("modules", "connections,tools,apps,endpoints,releases")
	ipart, _ := imw.CreateFormFile("file", "bundle.adsbundle.zip")
	_, _ = ipart.Write(zipBytes)
	_ = imw.Close()
	impReq, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/api/workspaces/"+dst.ID+"/bundle/import", &impBuf)
	impReq.Header.Set("Content-Type", imw.FormDataContentType())
	impResp, err := env.client.Do(impReq)
	if err != nil {
		t.Fatal(err)
	}
	impBody, _ := io.ReadAll(impResp.Body)
	impResp.Body.Close()
	if impResp.StatusCode != http.StatusOK {
		t.Fatalf("import expected 200, got %d: %s", impResp.StatusCode, string(impBody))
	}

	charts, err := env.st.Charts(ctx, dst.ID)
	if err != nil || len(charts) != 1 {
		t.Fatalf("imported charts = %+v, err=%v", charts, err)
	}
	tools, _ := env.st.ListTools(ctx, dst.ID)
	if len(tools) != 1 {
		t.Fatalf("imported tools = %+v", tools)
	}
	if charts[0].ToolID != tools[0].ID {
		t.Fatalf("chart toolId not remapped: chart=%s tool=%s", charts[0].ToolID, tools[0].ID)
	}
	eps, _ := env.st.ListEndpoints(ctx, dst.ID)
	if len(eps) != 1 || len(eps[0].AppIDs) != 1 || eps[0].AppIDs[0] != charts[0].ID {
		t.Fatalf("endpoint appIds not remapped: %+v charts=%+v", eps, charts)
	}
	rel, snap, err := env.st.GetCurrentRelease(ctx, dst.ID)
	if err != nil {
		t.Fatalf("restored release missing: %v", err)
	}
	if len(snap.Endpoints) != 1 || snap.Endpoints[0].Slug != eps[0].Slug {
		t.Fatalf("unexpected restored endpoints: %+v (release %s)", snap.Endpoints, rel.Version)
	}
	tvID, ok := snap.ToolVersions[tools[0].ID]
	if !ok || tvID == "" {
		t.Fatalf("restored tool version mapping missing: %+v", snap.ToolVersions)
	}
	tv, err := env.st.GetToolVersion(ctx, tvID)
	if err != nil || tv.WorkspaceID != dst.ID || tv.ToolID != tools[0].ID || tv.ConnectionID != tools[0].ConnectionID || tv.ConnectionID == conn.ID {
		t.Fatalf("restored tool version invalid: %+v err=%v", tv, err)
	}
}

func TestBundleExportPreviewAndImport(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	wsID := "default"

	// Seed a connection, model, saved query, tool, and endpoint.
	conn, err := env.st.CreateConnection(ctx, model.Connection{
		WorkspaceID: wsID, Name: "src_pg_bundle", Kind: "postgres", Family: model.FamilyPostgreSQL,
		Dialect: "postgres", Purpose: "direct", Host: "db.internal", Port: 5432,
		Database: "orders", Schema: "public", Username: "readonly", SecretRef: "env:SECRET_PG",
		SSLMode: "prefer", AllowDirectQuery: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.CreateModel(ctx, model.SqlModel{
		WorkspaceID: wsID, Name: "bundle_mdl_orders", Materialization: "table",
		SQL: "SELECT 1 AS id", Status: "draft",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.UpsertSavedQuery(ctx, model.SavedQuery{
		WorkspaceID: wsID, Name: "q_bundle", ConnectionID: conn.ID, SQL: "SELECT 1",
	}); err != nil {
		t.Fatal(err)
	}
	tool, err := env.st.CreateTool(ctx, model.Tool{
		WorkspaceID: wsID, Name: "t_bundle", Kind: "sql", ConnectionID: conn.ID,
		Description: "test tool", Content: "SELECT 1 AS ok", SourceMode: "direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.CreateEndpoint(ctx, model.Endpoint{
		WorkspaceID: wsID, Name: "ep_bundle", Slug: "ep-bundle",
		ToolIDs: []string{tool.ID}, AuthMode: "token",
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Export selective .adsbundle.zip (async job).
	code, body := env.do(http.MethodPost, "/api/workspaces/"+wsID+"/bundle/export", map[string]any{
		"format": "zip",
		"include": map[string]bool{
			"connections": true, "models": true, "savedQueries": true, "tools": true, "endpoints": true,
		},
	}, "")
	if code != http.StatusAccepted {
		t.Fatalf("export expected 202, got %d: %s", code, string(body))
	}
	var job api.BundleExportJob
	if err := json.Unmarshal(body, &job); err != nil {
		t.Fatal(err)
	}

	// Wait briefly for the background export job to finish.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		lc, lbody := env.do(http.MethodGet, "/api/workspaces/"+wsID+"/bundle/exports", nil, "")
		if lc == http.StatusOK {
			var listResp struct {
				Exports []api.BundleExportJob `json:"exports"`
			}
			_ = json.Unmarshal(lbody, &listResp)
			for _, ex := range listResp.Exports {
				if ex.ID == job.ID && ex.Status == "completed" {
					job = ex
					break
				}
				if ex.ID == job.ID && ex.Status == "failed" {
					t.Fatalf("export job failed: %s", ex.Error)
				}
			}
			if job.Status == "completed" {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if job.Status != "completed" {
		t.Fatalf("export did not complete, status=%s", job.Status)
	}

	// 2. Download the archive and verify no secrets leaked.
	resp, err := env.client.Get(env.srv.URL + "/api/workspaces/" + wsID + "/bundle/exports/" + job.ID + "/download")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download expected 200, got %d", resp.StatusCode)
	}
	zipBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "config/connections.json" {
			rc, _ := f.Open()
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			if strings.Contains(string(data), "SECRET_PG") {
				t.Fatalf("connection secretRef leaked into export: %s", string(data))
			}
		}
	}

	// 3. Preview against the same workspace (all items should report conflict).
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	part, _ := mw.CreateFormFile("file", "bundle.adsbundle.zip")
	_, _ = part.Write(zipBytes)
	_ = mw.Close()

	prevReq, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/api/workspaces/"+wsID+"/bundle/preview", &mpBuf)
	prevReq.Header.Set("Content-Type", mw.FormDataContentType())
	prevResp, err := env.client.Do(prevReq)
	if err != nil {
		t.Fatal(err)
	}
	defer prevResp.Body.Close()
	prevBody, _ := io.ReadAll(prevResp.Body)
	if prevResp.StatusCode != http.StatusOK {
		t.Fatalf("preview expected 200, got %d: %s", prevResp.StatusCode, string(prevBody))
	}
	if !strings.Contains(string(prevBody), `"action":"conflict"`) {
		t.Fatalf("expected conflict actions in preview: %s", string(prevBody))
	}

	// 4. Import with rename mode into same workspace.
	var impBuf bytes.Buffer
	imw := multipart.NewWriter(&impBuf)
	_ = imw.WriteField("conflictMode", "rename")
	_ = imw.WriteField("modules", "connections,models,savedQueries,tools,endpoints")
	ipart, _ := imw.CreateFormFile("file", "bundle.adsbundle.zip")
	_, _ = ipart.Write(zipBytes)
	_ = imw.Close()

	impReq, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/api/workspaces/"+wsID+"/bundle/import", &impBuf)
	impReq.Header.Set("Content-Type", imw.FormDataContentType())
	impResp, err := env.client.Do(impReq)
	if err != nil {
		t.Fatal(err)
	}
	defer impResp.Body.Close()
	impBody, _ := io.ReadAll(impResp.Body)
	if impResp.StatusCode != http.StatusOK {
		t.Fatalf("import expected 200, got %d: %s", impResp.StatusCode, string(impBody))
	}

	// 5. Toolbox YAML export check.
	tbCode, tbBody := env.do(http.MethodPost, "/api/workspaces/"+wsID+"/bundle/export", map[string]any{
		"format": "toolbox_yaml",
		"include": map[string]bool{
			"connections": true, "tools": true,
		},
	}, "")
	if tbCode != http.StatusOK || !strings.Contains(string(tbBody), "toolsets:") {
		t.Fatalf("toolbox yaml export failed: %d %s", tbCode, string(tbBody))
	}

	// 6. Zip Slip upload rejection.
	var evilZip bytes.Buffer
	ew := zip.NewWriter(&evilZip)
	ef, _ := ew.Create("../evil.txt")
	_, _ = ef.Write([]byte("boom"))
	_ = ew.Close()

	var badBuf bytes.Buffer
	bmw := multipart.NewWriter(&badBuf)
	bp, _ := bmw.CreateFormFile("file", "evil.zip")
	_, _ = bp.Write(evilZip.Bytes())
	_ = bmw.Close()
	badReq, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/api/workspaces/"+wsID+"/bundle/preview", &badBuf)
	badReq.Header.Set("Content-Type", bmw.FormDataContentType())
	badResp, err := env.client.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	defer badResp.Body.Close()
	if badResp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected Zip Slip rejection 422, got %d", badResp.StatusCode)
	}
}
