package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestEndpointIdentitySecretLifecycle(t *testing.T) {
	t.Setenv("ADS_LOCAL_LOGIN", "0")
	t.Setenv("ADS_MCP_IDENTITY_SECRET", "")
	e := newTestEnv(t)

	code, b := e.do("POST", "/api/workspaces/default/endpoints", map[string]any{
		"slug":     "sec-test",
		"name":     "Secret Test",
		"authMode": "token",
		"toolIds":  []string{},
	}, "")
	if code != http.StatusCreated {
		t.Fatalf("create endpoint %d: %s", code, b)
	}
	ep := decodeMap(t, b)
	epID := ep["id"].(string)
	if ep["hasIdentitySecret"] != false {
		t.Fatalf("expected hasIdentitySecret=false, got %v", ep["hasIdentitySecret"])
	}

	// Generate secret
	code, b = e.do("POST", "/api/workspaces/default/endpoints/"+epID+"/identity-secret/generate", map[string]any{}, "")
	if code != http.StatusOK {
		t.Fatalf("generate secret %d: %s", code, b)
	}
	gen := decodeMap(t, b)
	secret, _ := gen["secret"].(string)
	if len(secret) < 32 {
		t.Fatalf("generated secret too short: len=%d", len(secret))
	}
	genEp := gen["endpoint"].(map[string]any)
	if genEp["hasIdentitySecret"] != true || genEp["identitySecretSource"] != "endpoint" {
		t.Fatalf("unexpected secret meta: %+v", genEp)
	}
	if _, leaked := genEp["identitySecretEnc"]; leaked {
		t.Fatalf("ciphertext leaked in response: %+v", genEp)
	}

	// GET endpoint never echoes the secret or ciphertext
	code, b = e.do("GET", "/api/workspaces/default/endpoints/"+epID, nil, "")
	if code != http.StatusOK {
		t.Fatalf("get endpoint %d: %s", code, b)
	}
	if bytes.Contains(b, []byte(secret)) || strings.Contains(string(b), "enc:v1:") {
		t.Fatalf("secret leaked on GET: %s", b)
	}
	got := decodeMap(t, b)
	if got["hasIdentitySecret"] != true || got["identitySecretSource"] != "endpoint" {
		t.Fatalf("unexpected GET meta: %+v", got)
	}

	// Short manual secret rejected
	code, _ = e.do("PATCH", "/api/workspaces/default/endpoints/"+epID, map[string]any{"identitySecret": "too-short"}, "")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for short secret, got %d", code)
	}

	// Valid manual secret accepted
	manual := "manual-secret-0123456789abcdef0123456789"
	code, b = e.do("PATCH", "/api/workspaces/default/endpoints/"+epID, map[string]any{"identitySecret": manual}, "")
	if code != http.StatusOK {
		t.Fatalf("patch manual secret %d: %s", code, b)
	}
	if bytes.Contains(b, []byte(manual)) {
		t.Fatalf("manual secret echoed on PATCH: %s", b)
	}

	// Clear secret
	code, b = e.do("PATCH", "/api/workspaces/default/endpoints/"+epID, map[string]any{"clearIdentitySecret": true}, "")
	if code != http.StatusOK {
		t.Fatalf("clear secret %d: %s", code, b)
	}
	cleared := decodeMap(t, b)
	if cleared["hasIdentitySecret"] != false {
		t.Fatalf("expected hasIdentitySecret=false after clear, got %v", cleared["hasIdentitySecret"])
	}

	// Workspace endpoint payload also includes metadata
	code, b = e.do("GET", "/api/workspaces/default", nil, "")
	if code != http.StatusOK {
		t.Fatalf("get workspace %d: %s", code, b)
	}
	var ws map[string]any
	if err := json.Unmarshal(b, &ws); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(manual)) || bytes.Contains(b, []byte(secret)) {
		t.Fatal("secret leaked in workspace response")
	}
}
