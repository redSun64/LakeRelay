package direct

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestPoolLifecycle(t *testing.T) {
	var p Pools
	defer p.Close()
	c := model.Connection{WorkspaceID: "a", ID: "one", Family: model.FamilyPostgreSQL, Host: "localhost", Database: "postgres", Username: "user", Port: 5432}
	first, release, err := p.acquire(c, "old")
	if err != nil {
		t.Fatal(err)
	}
	if first.Stats().MaxOpenConnections != 8 {
		t.Fatal(first.Stats())
	}

	// concurrent callers share the same handle
	done := make(chan bool, 32)
	for range 32 {
		go func() {
			db, put, err := p.acquire(c, "old")
			if err == nil {
				put()
			}
			done <- err == nil && db == first
		}()
	}
	for range 32 {
		if !<-done {
			t.Fatal("pool mismatch")
		}
	}
	c.WorkspaceID = "b"
	other, put, err := p.acquire(c, "old")
	if err != nil || other == first {
		t.Fatal("workspace isolation", err)
	}
	put()
	c.WorkspaceID = "a"
	next, put, err := p.acquire(c, "new")
	if err != nil || next == first {
		t.Fatal("credential rotation", err)
	}
	put()
	release()
	c.PoolSize = 2
	resized, put, err := p.acquire(c, "new")
	if err != nil || resized == next || resized.Stats().MaxOpenConnections != 2 {
		t.Fatal("resize", err)
	}
	put()
	p.Invalidate("a", "one")
	if _, ok := p.Stats("a", "one"); ok {
		t.Fatal("still active")
	}
	if _, ok := p.Stats("b", "one"); !ok {
		t.Fatal("other workspace affected")
	}
	p.InvalidateWorkspace("b")
	if _, ok := p.Stats("b", "one"); ok {
		t.Fatal("workspace not drained")
	}
	p.Close()
	if _, _, err := p.acquire(c, "new"); err == nil {
		t.Fatal("closed pool accepted query")
	}
}

// Optional disposable test databases on the local Docker test network.
func TestPoolIntegration(t *testing.T) {
	password := os.Getenv("ADS_POOL_TEST_PASSWORD")
	if password == "" {
		t.Skip("set ADS_POOL_TEST_PASSWORD for poolpg and poolmy")
	}
	for _, tc := range []struct {
		family, host, user, database, query string
		port                                int
	}{
		{model.FamilyPostgreSQL, "poolpg", "postgres", "postgres", "SELECT pg_backend_pid() AS id", 5432},
		{model.FamilyMySQL, "poolmy", "root", "mysql", "SELECT CONNECTION_ID() AS id", 3306},
	} {
		t.Run(tc.family, func(t *testing.T) {
			var p Pools
			defer p.Close()
			c := model.Connection{WorkspaceID: "ws", ID: "one", Family: tc.family, Host: tc.host, Username: tc.user, Database: tc.database, Port: tc.port, SSLMode: "disable", PoolSize: 1}
			query := func() any {
				res, err := p.QueryPreview(t.Context(), c, password, tc.query, nil, 1)
				if err != nil {
					t.Fatal(err)
				}
				return res.Rows[0]["id"]
			}
			id := query()
			if id == nil || query() != id {
				t.Fatal("session was not reused")
			}
			db, put, err := p.acquire(c, password)
			if err != nil {
				t.Fatal(err)
			}
			defer put()
			conn, err := db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			if _, err = p.QueryPreview(ctx, c, password, tc.query, nil, 1); err == nil || ctx.Err() == nil {
				t.Fatal("expected wait timeout", err)
			}
			conn.Close()
			if query() != id {
				t.Fatal("failed to recover")
			}
			stats, _ := p.Stats("ws", "one")
			if stats.WaitCount != 1 || stats.WaitDuration <= 0 || stats.Idle != 1 {
				t.Fatal(stats)
			}
			t.Logf("session %v stats %+v", id, stats)
			if tc.family == model.FamilyMySQL {
				if _, err := p.QueryPreview(t.Context(), c, password, "SELECT @pool_test := 42 AS n", nil, 1); err != nil {
					t.Fatal(err)
				}
				if query() == id {
					t.Fatal("session variable retained")
				}
			}
			p.Invalidate("ws", "one")
			if query() == id {
				t.Fatal("session not replaced")
			}
		})
	}
}
