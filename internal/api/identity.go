package api

import (
	"context"
	"database/sql"
	"errors"
	"github.com/alexedwards/scs/v2"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/redSun64/LakeRelay/internal/store"
	"golang.org/x/oauth2"
	"net/http"
	"os"
	"strings"
	"time"
)

type sessionDB struct{ *sql.DB }

func (d sessionDB) Find(t string) (b []byte, ok bool, e error) {
	e = d.QueryRow("SELECT data FROM sessions WHERE token=? AND expiry>?", hashToken(t), time.Now().Unix()).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, false, nil
	}
	return b, e == nil, e
}
func (d sessionDB) Delete(t string) error {
	_, e := d.Exec("DELETE FROM sessions WHERE token=?", hashToken(t))
	return e
}
func (d sessionDB) Commit(t string, b []byte, x time.Time) error {
	_, e := d.Exec("DELETE FROM sessions WHERE expiry<=?", time.Now().Unix())
	if e != nil {
		return e
	}
	_, e = d.Exec("INSERT INTO sessions(token,data,expiry) VALUES(?,?,?) ON CONFLICT(token) DO UPDATE SET data=excluded.data,expiry=excluded.expiry", hashToken(t), b, x.Unix())
	return e
}

type identity struct {
	*scs.SessionManager
	oauth     oauth2.Config
	verify    *oidc.IDTokenVerifier
	bootstrap string
	password  *passwordAuth
}

func newIdentity(db *sql.DB) *identity {
	m := scs.New()
	m.Store = sessionDB{db}
	m.Lifetime = 8 * time.Hour
	m.Cookie.Name = "__Host-ads"
	m.Cookie.Secure = true
	m.Cookie.SameSite = http.SameSiteLaxMode
	a := &identity{SessionManager: m}
	if os.Getenv("ADS_LOCAL_LOGIN") != "0" {
		a.password = newPasswordAuth()
	}
	issuer := os.Getenv("ADS_OIDC_ISSUER")
	id := os.Getenv("ADS_OIDC_CLIENT_ID")
	redirect := os.Getenv("ADS_OIDC_REDIRECT_URL")
	secret := os.Getenv("ADS_OIDC_CLIENT_SECRET")
	if issuer == "" && id == "" && redirect == "" && secret == "" && os.Getenv("ADS_BOOTSTRAP_SUB") == "" {
		if a.password == nil {
			return nil
		}
		var admins int
		if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE issuer=? AND platform=1 AND disabled=0", localIssuer).Scan(&admins); err != nil {
			panic(err)
		}
		if admins == 0 {
			username := strings.TrimSpace(os.Getenv("ADS_ADMIN_USERNAME"))
			if username == "" {
				username = "admin"
			}
			password := os.Getenv("ADS_ADMIN_PASSWORD")
			if password == "" {
				password = "admin1234"
			}
			_, err := createPasswordUser(context.Background(), db, newAccount{Username: username, Password: password, WorkspaceID: "default", Role: "admin"}, 1)
			if err != nil {
				panic("initial local administrator requires valid ADS_ADMIN_USERNAME and ADS_ADMIN_PASSWORD")
			}
		}
		return a
	}
	if issuer == "" || id == "" || redirect == "" || secret == "" {
		panic("incomplete ADS_OIDC configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	provider, e := oidc.NewProvider(ctx, issuer)
	if e != nil {
		panic(e)
	}

	a.oauth = oauth2.Config{ClientID: id, ClientSecret: secret, RedirectURL: redirect, Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	a.verify = provider.Verifier(&oidc.Config{ClientID: id})
	a.bootstrap = os.Getenv("ADS_BOOTSTRAP_SUB")
	return a
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	a := s.identity
	c := r.Context()
	state, nonce, pk := randomToken("", 32), randomToken("", 32), oauth2.GenerateVerifier()
	a.Put(c, "state", state)
	a.Put(c, "nonce", nonce)
	a.Put(c, "pk", pk)
	http.Redirect(w, r, a.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(pk)), 302)
}
func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	a := s.identity
	c := r.Context()
	fail := func() { http.Error(w, "登录验证失败，请重新登录", 401) }
	state := a.PopString(c, "state")
	nonce := a.PopString(c, "nonce")
	pk := a.PopString(c, "pk")
	if state == "" || state != r.URL.Query().Get("state") || nonce == "" || pk == "" {
		fail()
		return
	}
	tok, e := a.oauth.Exchange(c, r.URL.Query().Get("code"), oauth2.VerifierOption(pk))
	if e != nil {
		fail()
		return
	}
	raw, _ := tok.Extra("id_token").(string)
	t, e := a.verify.Verify(c, raw)
	if e != nil || t.Subject == "" || t.Nonce != nonce {
		fail()
		return
	}
	var claims struct{ Name, Email string }
	if t.Claims(&claims) != nil {
		fail()
		return
	}
	id, e := s.provision(c, t.Issuer, t.Subject, claims.Name, claims.Email)
	if e != nil || a.RenewToken(c) != nil {
		fail()
		return
	}
	a.Put(c, "uid", id)
	a.Remove(c, "version")
	http.Redirect(w, r, "/", 303)
}
func (s *Server) provision(c context.Context, issuer, sub, name, email string) (string, error) {
	tx, e := s.store.DB().BeginTx(c, nil)
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	platform := 0
	if sub == s.identity.bootstrap && sub != "" {
		platform = 1
	}
	fresh := store.NewID("usr")
	var id string
	e = tx.QueryRowContext(c, `INSERT INTO users(id,issuer,subject,name,email,platform) VALUES(?,?,?,?,?,?)
 ON CONFLICT(issuer,subject) DO UPDATE SET name=excluded.name,email=excluded.email WHERE users.disabled=0 RETURNING id`, fresh, issuer, sub, name, email, platform).Scan(&id)
	if e != nil {
		return "", e
	}
	if platform == 1 && fresh == id {
		_, e = tx.ExecContext(c, "INSERT INTO workspace_members VALUES('default',?,'admin')", id)
		if e != nil {
			return "", e
		}
	}
	return id, tx.Commit()
}

type account struct {
	Local                 bool
	ID, Name, Email, Role string
	Platform, Disabled    int
}

func (s *Server) current(r *http.Request) (u account) {
	c := r.Context()
	if s.identity != nil {
		e := s.store.DB().QueryRowContext(c, "SELECT id,name,email,platform,issuer=? FROM users WHERE id=? AND disabled=0 AND session_version=?", localIssuer, s.identity.GetString(c, "uid"), s.identity.GetInt(c, "version")).Scan(&u.ID, &u.Name, &u.Email, &u.Platform, &u.Local)
		if e != nil {
			return account{}
		}
	}
	return
}
func (s *Server) role(r *http.Request, ws, id string) string {
	var role string
	if s.store.DB().QueryRowContext(r.Context(), "SELECT role FROM workspace_members WHERE workspace_id=? AND user_id=?", ws, id).Scan(&role) != nil {
		return ""
	}
	return role
}
func denied(w http.ResponseWriter) { writeError(w, 403, "forbidden", "无权执行此操作") }
