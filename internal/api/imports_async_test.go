package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redSun64/LakeRelay/internal/api"
)

func doWithCookie(t *testing.T, client *http.Client, method, url string, cookie *http.Cookie, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func uploadMultipartWithCookie(t *testing.T, client *http.Client, url string, cookie *http.Cookie, fields map[string]string, fileField, fileName string, fileBytes []byte) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if fileField != "" && len(fileBytes) > 0 {
		fw, err := mw.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := fw.Write(fileBytes); err != nil {
			t.Fatalf("write file bytes: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func loginTestAdmin(t *testing.T, env *testEnv, user, pass string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": user, "password": pass})
	req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/auth/password", strings.NewReader(string(body)))
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("login do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("login failed: %d %s", resp.StatusCode, b)
	}
	for _, c := range resp.Cookies() {
		if strings.Contains(c.Name, "ads") {
			return c
		}
	}
	t.Fatalf("expected session cookie from /auth/password")
	return nil
}

func TestImportAsyncWithUploadIDAndBackgroundTasks(t *testing.T) {
	t.Setenv("ADS_LOCAL_LOGIN", "1")
	t.Setenv("ADS_ADMIN_USERNAME", "admin")
	t.Setenv("ADS_ADMIN_PASSWORD", "TestPass1234!")
	env := newTestEnv(t)
	cookie := loginTestAdmin(t, env, "admin", "TestPass1234!")

	// 1. /api/health reports real store driver (not hardcoded).
	code, data := doWithCookie(t, env.client, http.MethodGet, env.srv.URL+"/api/health", cookie, nil)
	if code != http.StatusOK {
		t.Fatalf("health: %d %s", code, data)
	}
	var health map[string]any
	if err := json.Unmarshal(data, &health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["controlPlane"] != env.st.Driver() {
		t.Fatalf("health controlPlane=%v want %s", health["controlPlane"], env.st.Driver())
	}

	wsPath := "/api/workspaces/default"
	fixture := func(name string) string { return filepath.Join("..", "..", "fixtures", name) }

	// 2. Preview stages file and returns uploadId.
	csvBytes, err := os.ReadFile(fixture("orders.csv"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	code, data = uploadMultipartWithCookie(t, env.client, env.srv.URL+wsPath+"/import/preview", cookie, nil, "file", "orders.csv", csvBytes)
	if code != http.StatusOK {
		t.Fatalf("preview: %d %s", code, data)
	}
	var preview struct {
		UploadID  string `json:"uploadId"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if preview.UploadID == "" || preview.ExpiresAt == "" {
		t.Fatalf("expected uploadId and expiresAt, got %s", data)
	}

	// 3. Submit async import using uploadId only (no file re-upload).
	code, data = uploadMultipartWithCookie(t, env.client, env.srv.URL+wsPath+"/import", cookie, map[string]string{
		"uploadId": preview.UploadID,
		"sheet":    "orders",
		"table":    "async_orders",
		"mode":     "new",
		"async":    "1",
	}, "", "", nil)
	if code != http.StatusAccepted {
		t.Fatalf("async import: %d %s", code, data)
	}
	var job api.ImportJob
	if err := json.Unmarshal(data, &job); err != nil {
		t.Fatalf("decode job: %v", err)
	}
	if job.ID == "" || job.Table != "async_orders" {
		t.Fatalf("unexpected job: %+v", job)
	}

	// 4. Poll /background-tasks until completed.
	deadline := time.Now().Add(15 * time.Second)
	var completed *api.ImportJob
	for time.Now().Before(deadline) {
		code, data = doWithCookie(t, env.client, http.MethodGet, env.srv.URL+wsPath+"/background-tasks", cookie, nil)
		if code != http.StatusOK {
			t.Fatalf("background-tasks: %d %s", code, data)
		}
		var resp struct {
			Imports []api.ImportJob `json:"imports"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			t.Fatalf("decode background-tasks: %v", err)
		}
		for i := range resp.Imports {
			if resp.Imports[i].ID == job.ID && resp.Imports[i].Status == "completed" {
				completed = &resp.Imports[i]
				break
			}
			if resp.Imports[i].ID == job.ID && resp.Imports[i].Status == "failed" {
				t.Fatalf("async import failed: %+v", resp.Imports[i])
			}
		}
		if completed != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if completed == nil {
		t.Fatalf("timed out waiting for async import %s", job.ID)
	}
	if completed.AssetID == "" || completed.RowCount <= 0 {
		t.Fatalf("expected assetId & rowCount, got %+v", completed)
	}

	// 5. Reusing consumed uploadId returns 410 Gone.
	code, data = uploadMultipartWithCookie(t, env.client, env.srv.URL+wsPath+"/import", cookie, map[string]string{
		"uploadId": preview.UploadID,
		"sheet":    "orders",
		"table":    "async_orders_2",
		"mode":     "new",
		"async":    "1",
	}, "", "", nil)
	if code != http.StatusGone {
		t.Fatalf("expected 410 for consumed uploadId, got %d %s", code, data)
	}

	// 6. Sync import with raw file still returns 201 Created (backward compatibility).
	code, data = uploadMultipartWithCookie(t, env.client, env.srv.URL+wsPath+"/import", cookie, map[string]string{
		"sheet": "orders", "table": "sync_orders", "mode": "new",
	}, "file", "orders.csv", csvBytes)
	if code != http.StatusCreated {
		t.Fatalf("sync import: %d %s", code, data)
	}
}
