package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/redSun64/LakeRelay/internal/config"
	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
)

func TestMCPTenantAssertion(t *testing.T) {
	t.Setenv("ADS_MCP_IDENTITY_SECRET", "0123456789abcdef0123456789abcdef")
	r := httptest.NewRequest("POST", "/mcp/default/demo", nil)
	r.Header.Set("X-Tenant-Id", "10086")
	r.Header.Set("X-Identity-Assertion", "1700000000.user-1.ff92b8fcec255a8e7d005301437bb7be64b77e5a180b88c8ac4cb0da5e050e00")
	if verifyTenantAt(r, 1700000001) != "10086" {
		t.Fatal("valid assertion")
	}
	m := model.TenantMapping{Mode: "header", TenantHeader: "X-Org", SignatureHeader: "X-Proof"}
	if verifyMappedTenant(r, 1700000001, m) != "" {
		t.Fatal("unexpected fallback")
	}
	r.Header.Set("X-Org", "10086")
	r.Header.Set("X-Proof", r.Header.Get("X-Identity-Assertion"))
	if verifyMappedTenant(r, 1700000001, m) != "10086" {
		t.Fatal("custom headers")
	}
	r.Header.Add("X-Org", "10087")
	if verifyMappedTenant(r, 1700000001, m) != "" {
		t.Fatal("ambiguous identity")
	}
	if _, err := (model.TenantMapping{Mode: "fixed", FixedTenant: "101"}).Normalize("none"); err == nil {
		t.Fatal("anonymous fixed tenant")
	}
	if verifyTenantAt(r, 1700000100) != "" {
		t.Fatal("expired")
	}
	r.Header.Set("X-Tenant-Id", "10087")
	if verifyTenantAt(r, 1700000001) != "" {
		t.Fatal("tenant tampering")
	}
	r.Header.Set("X-Tenant-Id", "10086")
	r.URL.Path = "/mcp/default/other"
	if verifyTenantAt(r, 1700000001) != "" {
		t.Fatal("endpoint mismatch")
	}
}

func TestResolveIdentitySecretPrecedence(t *testing.T) {
	dir := t.TempDir()
	s := &Server{cfg: config.Config{DataDir: dir}}
	envKey := "env-secret-0123456789abcdef01234567"
	epKey := "ep-secret-fedcba9876543210fedcba98"
	t.Setenv("ADS_MCP_IDENTITY_SECRET", envKey)

	enc, err := direct.EncryptPassword(epKey, dir)
	if err != nil {
		t.Fatal(err)
	}
	// Endpoint secret overrides env fallback.
	got, src, err := s.resolveIdentitySecret(model.Endpoint{IdentitySecretEnc: enc})
	if err != nil || src != "endpoint" || got != epKey {
		t.Fatalf("got (%q, %q, %v), want (%q, endpoint, nil)", got, src, err, epKey)
	}
	// Verify assertion signed with endpoint key succeeds and env key fails.
	r := httptest.NewRequest("POST", "/mcp/ws/ep", nil)
	mac := hmac.New(sha256.New, []byte(epKey))
	fmt.Fprintf(mac, "%s\n%s\n%s\n%s", "1700000000", "u1", "1000", r.URL.EscapedPath())
	r.Header.Set("X-Tenant-Id", "1000")
	r.Header.Set("X-Identity-Assertion", fmt.Sprintf("1700000000.u1.%x", mac.Sum(nil)))
	m, _ := (model.TenantMapping{}).Normalize("token")
	if verifyMappedTenantWithKey(r, 1700000005, m, got) != "1000" {
		t.Fatal("expected endpoint key to verify assertion")
	}
	if verifyMappedTenantWithKey(r, 1700000005, m, envKey) != "" {
		t.Fatal("expected env key not to verify endpoint-signed assertion")
	}
	// Falls back to env when endpoint secret is empty.
	got, src, err = s.resolveIdentitySecret(model.Endpoint{})
	if err != nil || src != "env" || got != envKey {
		t.Fatalf("got (%q, %q, %v), want (%q, env, nil)", got, src, err, envKey)
	}
	// Returns empty when neither is set.
	t.Setenv("ADS_MCP_IDENTITY_SECRET", "")
	got, src, err = s.resolveIdentitySecret(model.Endpoint{})
	if err != nil || src != "" || got != "" {
		t.Fatalf("got (%q, %q, %v), want empty", got, src, err)
	}
}
