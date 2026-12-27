package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// OpenTrial builds a private catalog in a new trial directory. Never copy
// identities, session cookies, API keys or other customers' definitions.
func (s *Store) OpenTrial(ctx context.Context, path, ws string) (*Store, error) {
	dst, err := Open(path)
	if err != nil {
		return nil, err
	}
	if err = s.copyTrial(ctx, dst, ws); err != nil {
		dst.Close()
		return nil, err
	}
	return dst, nil
}
func (s *Store) copyTrial(ctx context.Context, dst *Store, ws string) error {
	opts := &sql.TxOptions{ReadOnly: true}
	if s.postgres {
		opts.Isolation = sql.LevelRepeatableRead
	}
	src, err := s.db.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer src.Rollback()
	tx, err := dst.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM workspaces WHERE id='default'"); err != nil {
		return err
	}
	for _, table := range []string{"workspaces", "connections", "credentials", "assets", "asset_versions", "sync_jobs", "models", "scheduled_tasks", "task_dependencies", "ducklake_catalog_state"} {
		key := "workspace_id"
		if table == "workspaces" {
			key = "id"
		}
		rows, e := src.QueryContext(ctx, "SELECT * FROM "+table+" WHERE "+key+"=?", ws)
		if e != nil {
			return e
		}
		e = copyTrialRows(ctx, tx, table, rows)
		rows.Close()
		if e != nil {
			return fmt.Errorf("trial %s: %w", table, e)
		}
	}
	return tx.Commit()
}
func copyTrialRows(ctx context.Context, tx *sql.Tx, table string, rows *sql.Rows) error {
	cols, e := rows.Columns()
	if e != nil {
		return e
	}
	for i, col := range cols {
		cols[i] = `"` + strings.ReplaceAll(col, `"`, `""`) + `"`
	}
	stmt, e := tx.PrepareContext(ctx, "INSERT INTO "+table+"("+strings.Join(cols, ",")+") VALUES(?"+strings.Repeat(",?", len(cols)-1)+")")
	if e != nil {
		return e
	}
	defer stmt.Close()
	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}
	for rows.Next() {
		if e = rows.Scan(ptrs...); e != nil {
			return e
		}
		if _, e = stmt.ExecContext(ctx, values...); e != nil {
			return e
		}
	}
	return rows.Err()
}
