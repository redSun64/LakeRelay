package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"io/fs"
	"strconv"
	"strings"
)

// Only control-plane SQL uses this adapter. Customer queries use their own drivers.
type pgConnector struct{ driver.Connector }
type pgConn struct{ *stdlib.Conn }

func (c pgConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, e := c.Connector.Connect(ctx)
	if e != nil {
		return nil, e
	}
	return pgConn{conn.(*stdlib.Conn)}, nil
}
func bindPG(q string) string {
	if !strings.Contains(q, "?") {
		return q
	}
	var result strings.Builder
	n := 0
	var quote byte
	for i := 0; i < len(q); i++ {
		b := q[i]
		if quote != 0 {
			if b == quote {
				quote = 0
			}
		} else if b == '\'' || b == '"' {
			quote = b
		} else if b == '?' {
			n++
			result.WriteByte('$')
			result.WriteString(strconv.Itoa(n))
			continue
		}
		result.WriteByte(b)
	}
	return result.String()
}
func (c pgConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	return c.Conn.ExecContext(ctx, bindPG(q), args)
}
func (c pgConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.QueryContext(ctx, bindPG(q), args)
}
func (c pgConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	return c.Conn.PrepareContext(ctx, bindPG(q))
}

func OpenConfigured(kind, path, dsn string) (*Store, error) {
	if kind == "" || kind == "sqlite" {
		return Open(path)
	}
	if kind != "postgres" || dsn == "" {
		return nil, errors.New("expected sqlite or postgres with ADS_DB_DSN")
	}
	cfg, e := pgx.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("invalid ADS_DB_DSN")
	}
	db := sql.OpenDB(pgConnector{stdlib.GetConnector(*cfg)})
	db.SetMaxOpenConns(12)
	migrations, _ := fs.Sub(migrationFS, "migrations")
	provider, e := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if e == nil {
		_, e = provider.Up(context.Background())
	}
	s := &Store{db: db, postgres: true}
	if e == nil {
		e = s.ensureDefaultWorkspace(context.Background())
	}
	if e == nil {
		e = s.ensureAllWorkspacesDuckLake(context.Background())
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return s, nil
}
func (s *Store) Driver() string {
	if s.postgres {
		return "postgres"
	}
	return "sqlite"
}
