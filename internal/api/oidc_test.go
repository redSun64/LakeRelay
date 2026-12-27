package api

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/redSun64/agent-data-studio/internal/store"
)

func TestOIDCLogin(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var issuer, nonce string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		out := json.NewEncoder(w)
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			out.Encode(map[string]string{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys"})
		case "/keys":
			out.Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Use: "sig", Algorithm: "RS256"}}})
		case "/token":
			if r.FormValue("code_verifier") == "" {
				http.Error(w, "missing verifier", 400)
				return
			}
			payload, _ := json.Marshal(map[string]any{"iss": issuer, "aud": "studio", "nonce": nonce, "sub": "owner", "name": "Alice", "exp": time.Now().Add(time.Hour).Unix()})
			signed, e := signer.Sign(payload)
			if e != nil {
				t.Error(e)
				return
			}
			raw, e := signed.CompactSerialize()
			if e != nil {
				t.Error(e)
				return
			}
			out.Encode(map[string]string{"access_token": "fixture", "token_type": "Bearer", "id_token": raw})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()
	issuer = idp.URL
	t.Setenv("ADS_OIDC_ISSUER", issuer)
	t.Setenv("ADS_OIDC_CLIENT_ID", "studio")
	t.Setenv("ADS_OIDC_CLIENT_SECRET", "fixture")
	t.Setenv("ADS_OIDC_REDIRECT_URL", "https://studio.test/auth/callback")
	t.Setenv("ADS_BOOTSTRAP_SUB", "owner")
	driver := "sqlite"
	if os.Getenv("ADS_TEST_POSTGRES") != "" {
		driver = "postgres"
	}
	db, e := store.OpenConfigured(driver, filepath.Join(t.TempDir(), "ads.db"), os.Getenv("ADS_TEST_POSTGRES"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := &Server{store: db, identity: newIdentity(db.DB())}
	router := s.routes()
	call := func(method, path string, cookie *http.Cookie, want int) *http.Response {
		t.Helper()
		req := httptest.NewRequest(method, "https://studio.test"+path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d: %s", path, w.Code, w.Body.String())
		}
		return w.Result()
	}
	call("GET", "/auth/callback?state=invalid", nil, 401)
	login := call("GET", "/auth/login", nil, 302)
	u, e := url.Parse(login.Header.Get("Location"))
	if e != nil {
		t.Fatal(e)
	}
	nonce = u.Query().Get("nonce")
	state := url.QueryEscape(u.Query().Get("state"))
	callback := call("GET", "/auth/callback?code=fixture&state="+state, login.Cookies()[0], 303)
	session := callback.Cookies()[0]
	if !session.HttpOnly || !session.Secure || session.Value == login.Cookies()[0].Value {
		t.Fatal("insecure session")
	}
	call("GET", "/api/workspaces/default/members", session, 200)
	call("GET", "/api/users", session, 200)
	var profile struct{ Roles map[string]string }
	if json.NewDecoder(call("GET", "/auth/me", session, 200).Body).Decode(&profile) != nil || profile.Roles["default"] != "admin" {
		t.Fatal("missing workspace role")
	}
	call("POST", "/auth/logout", session, 303)
	call("GET", "/api/workspaces/default/members", session, 401)
}
