package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestProfileValidationAndKindGuards(t *testing.T) {
	t.Setenv("ADS_LOCAL_LOGIN", "0")
	e := newTestEnv(t)
	ctx := context.Background()
	type obj = map[string]any
	path := "/api/workspaces/default/connection-profiles/"

	// 1. Unsupported driver kind (sync-only kafka) rejected.
	if code, body := e.do("POST", path+"discover", obj{
		"connection": obj{"name": "bad", "kind": "kafka", "host": "127.0.0.1", "port": 9092, "username": "u", "password": "p"},
	}, ""); code != 422 {
		t.Fatalf("expected 422 for kafka, got %d: %s", code, body)
	}

	// 2. Invalid secretRef format rejected.
	if code, body := e.do("POST", path+"save", obj{
		"connection": obj{"name": "pg", "kind": "postgres", "host": "127.0.0.1", "port": 5432, "username": "u", "secretRef": "bad:ref"},
		"members":    obj{},
	}, ""); code != 422 || !strings.Contains(string(body), "secret://") {
		t.Fatalf("expected 422 secret format error, got %d: %s", code, body)
	}

	// 3. Empty members + empty databases rejected.
	if code, body := e.do("POST", path+"save", obj{
		"connection": obj{"name": "pg", "kind": "postgres", "host": "127.0.0.1", "port": 5432, "username": "u", "password": "p"},
		"members":    obj{},
	}, ""); code != 422 || !strings.Contains(string(body), "至少选择一个数据库") {
		t.Fatalf("expected 422 empty databases, got %d: %s", code, body)
	}

	// 4. Reusing saved credentials while switching driver kind rejected.
	pgConn, err := e.st.CreateConnection(ctx, model.Connection{
		WorkspaceID: "default", Name: "pg-one", Kind: "postgres", Purpose: "direct",
		Host: "127.0.0.1", Port: 5432, Database: "app_one", Username: "u", SecretRef: "env:PG_PASS",
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, body := e.do("POST", path+"save", obj{
		"connection": obj{"id": pgConn.ID, "name": "pg-group", "kind": "mysql", "host": "127.0.0.1", "port": 5432, "username": "u"},
		"members":    obj{pgConn.ID: pgConn.Revision},
	}, ""); code != 422 || !strings.Contains(string(body), "不支持更换数据库类型") {
		t.Fatalf("expected 422 kind change guard without creds, got %d: %s", code, body)
	}
	if code, body := e.do("POST", path+"save", obj{
		"connection": obj{"id": pgConn.ID, "name": "pg-group", "kind": "mysql", "host": "127.0.0.1", "port": 5432, "username": "u", "password": "newpw"},
		"members":    obj{pgConn.ID: pgConn.Revision},
	}, ""); code != 422 || !strings.Contains(string(body), "不支持更换数据库类型") {
		t.Fatalf("expected 422 kind change guard with new creds, got %d: %s", code, body)
	}

	// 5. Mixing a different kind member into the same profile rejected.
	mysqlConn, err := e.st.CreateConnection(ctx, model.Connection{
		WorkspaceID: "default", Name: "mysql-one", Kind: "mysql", Purpose: "direct",
		Host: "127.0.0.1", Port: 5432, Database: "app_two", Username: "u", SecretRef: "env:PG_PASS",
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, body := e.do("POST", path+"save", obj{
		"connection": obj{"id": pgConn.ID, "name": "pg-group", "kind": "postgres", "host": "127.0.0.1", "port": 5432, "username": "u", "secretRef": "env:PG_PASS"},
		"members":    obj{pgConn.ID: pgConn.Revision, mysqlConn.ID: mysqlConn.Revision},
	}, ""); code != 422 {
		t.Fatalf("expected 422 mixed kind guard, got %d: %s", code, body)
	}
}
