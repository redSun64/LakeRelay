package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/redSun64/agent-data-studio/internal/store"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
)

const localIssuer = "urn:ads:local"

var usernamePattern = regexp.MustCompile(`^[\pL\pN][\pL\pN_.-]{0,31}$`)
var invalidAccount = errors.New("invalid username or password")
var duplicateAccount = errors.New("username already taken")

type passwordAuth struct {
	limiter *rate.Limiter
	dummy   []byte
}

func newPasswordAuth() *passwordAuth {
	dummy, err := bcrypt.GenerateFromPassword([]byte(randomToken("", 24)), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return &passwordAuth{rate.NewLimiter(3, 20), dummy}
}

type newAccount struct{ Username, Password, WorkspaceID, Role string }

func createPasswordUser(ctx context.Context, db *sql.DB, in newAccount, platform int) (string, error) {
	name := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(name) || utf8.RuneCountInString(in.Password) < 8 || len(in.Password) > 72 || strings.TrimSpace(in.Password) == "" {
		return "", invalidAccount
	}
	if in.WorkspaceID != "" && in.Role != "admin" && in.Role != "developer" {
		return "", invalidAccount
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id := store.NewID("usr")
	result, err := tx.ExecContext(ctx, "INSERT INTO users(id,issuer,subject,name,email,platform) VALUES(?,?,?,?,'',?) ON CONFLICT(issuer,subject) DO NOTHING", id, localIssuer, strings.ToLower(name), name, platform)
	if err != nil {
		return "", err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return "", duplicateAccount
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO local_passwords VALUES(?,?)", id, string(hash)); err != nil {
		return "", err
	}
	if in.WorkspaceID != "" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO workspace_members VALUES(?,?,?)", in.WorkspaceID, id, in.Role); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	u := s.current(r)
	if u.Platform != 1 || principalFrom(r).UserID != u.ID {
		denied(w)
		return
	}
	var in newAccount
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "invalid", "请检查输入")
		return
	}
	if in.WorkspaceID != "" && s.role(r, in.WorkspaceID, u.ID) != "admin" {
		denied(w)
		return
	}
	id, err := createPasswordUser(r.Context(), s.store.DB(), in, 0)
	switch {
	case errors.Is(err, duplicateAccount):
		writeError(w, 409, "duplicate", "用户名已存在")
	case errors.Is(err, invalidAccount):
		writeError(w, 400, "invalid", "请检查用户名、密码长度和角色")
	case err != nil:
		writeError(w, 500, "create_failed", "创建用户失败")
	default:
		if in.WorkspaceID != "" {
			s.audit(in.WorkspaceID, "access", "info", u.ID, "create_user", id, 0, in.Role)
		}
		writeJSON(w, 201, map[string]string{"id": id})
	}
}
func (s *Server) passwordLogin(w http.ResponseWriter, r *http.Request) {
	a := s.identity
	if !a.password.limiter.Allow() {
		writeError(w, 429, "limited", "登录尝试频繁，请稍后再试")
		return
	}
	var in struct{ Username, Password string }
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if decodeJSON(r, &in) != nil || len(in.Password) > 72 {
		writeError(w, 400, "invalid", "请检查输入")
		return
	}
	c := r.Context()
	var id string
	var hash []byte
	err := s.store.DB().QueryRowContext(c, "SELECT u.id,p.password_hash FROM users u JOIN local_passwords p ON p.user_id=u.id WHERE u.issuer=? AND u.subject=? AND u.disabled=0", localIssuer, strings.ToLower(strings.TrimSpace(in.Username))).Scan(&id, &hash)
	if err != nil {
		hash = a.password.dummy
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil {
		writeError(w, 401, "invalid", "用户名或密码错误，或账号已禁用")
		return
	}
	if a.RenewToken(c) != nil {
		writeError(w, 500, "session", "登录失败")
		return
	}
	a.Put(c, "uid", id)
	writeJSON(w, 200, true)
}
