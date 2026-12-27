package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/redSun64/LakeRelay/internal/model"
	"slices"
)

type chartReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readCharts(ctx context.Context, db chartReader, ws string) ([]model.Chart, error) {
	rows, err := db.QueryContext(ctx, "SELECT config_json FROM mcp_apps WHERE workspace_id=? ORDER BY updated_at DESC", ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	charts := []model.Chart{}
	for rows.Next() {
		var raw string
		var c model.Chart
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, err
		}
		charts = append(charts, c)
	}
	return charts, rows.Err()
}
func (s *Store) Charts(ctx context.Context, ws string) ([]model.Chart, error) {
	return readCharts(ctx, s.db, ws)
}
func (s *Store) SaveChart(ctx context.Context, ws string, c model.Chart) (model.Chart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.UpdatedAt = model.NowISO()
	var r sql.Result
	var err error
	if c.ID == "" {
		c.ID = NewID("app")
		c.Revision = 1
		r, err = s.db.ExecContext(ctx, "INSERT INTO mcp_apps (id,workspace_id,tool_id,config_json,revision,updated_at) SELECT ?,workspace_id,id,?,1,? FROM tools WHERE workspace_id=? AND id=? AND kind='sql'", c.ID, commonJSON(c), c.UpdatedAt, ws, c.ToolID)
	} else {
		c.Revision++
		r, err = s.db.ExecContext(ctx, "UPDATE mcp_apps SET config_json=?,revision=?,updated_at=? WHERE workspace_id=? AND id=? AND tool_id=? AND revision=?", commonJSON(c), c.Revision, c.UpdatedAt, ws, c.ID, c.ToolID, c.Revision-1)
	}
	if err != nil {
		return c, err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return c, ErrConflict
	}
	return c, nil
}
func (s *Store) DeleteChart(ctx context.Context, ws, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	eps, err := s.ListEndpoints(ctx, ws)
	if err != nil {
		return err
	}
	for _, ep := range eps {
		if slices.Contains(ep.AppIDs, id) {
			return ErrConflict
		}
	}
	r, err := s.db.ExecContext(ctx, "DELETE FROM mcp_apps WHERE workspace_id=? AND id=?", ws, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
func ChartBindings(charts []model.Chart, ep model.Endpoint) (map[string]model.Chart, error) {
	out := map[string]model.Chart{}
	for _, id := range ep.AppIDs {
		i := slices.IndexFunc(charts, func(c model.Chart) bool { return c.ID == id })
		if i < 0 || !slices.Contains(ep.ToolIDs, charts[i].ToolID) {
			return nil, fmt.Errorf("端点 %s 的应用或关联工具不存在", ep.Slug)
		}
		c := charts[i]
		if _, ok := out[c.ToolID]; ok {
			return nil, fmt.Errorf("同一工具只能绑定一个应用")
		}
		out[c.ToolID] = c
	}
	return out, nil
}
