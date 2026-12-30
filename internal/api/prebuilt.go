package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
)

// Pin the database and access boundary, not volatile status, passwords or schema discovery revisions.
func prebuiltBinding(c model.Connection) string {
	b, _ := json.Marshal([]any{c.Kind, c.Host, c.Port, c.Database, c.Schema, c.Username, c.TenantPolicy.Enabled})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

type prebuiltGroups map[string]map[string]model.Connection

func (s *Server) prebuiltGroups(ctx context.Context, ws, auth string, keys []string) (prebuiltGroups, error) {
	groups := prebuiltGroups{}
	if len(keys) == 0 {
		return groups, nil
	}
	if auth != "token" {
		return nil, fmt.Errorf("预置工具必须使用端点令牌")
	}
	for _, key := range keys {
		id, op, ok := strings.Cut(key, "::")
		kind, action, _ := strings.Cut(op, ":")
		if !ok || (kind != "mysql" && kind != "postgres") || (action != "list_tables" && action != "execute_sql") {
			return nil, fmt.Errorf("不支持该预置工具")
		}
		c, err := s.store.GetConnection(ctx, ws, id)
		if err != nil || c.Kind != kind || c.Purpose != "direct" || c.Database == "" || c.TenantPolicy.Enabled && kind != "mysql" {
			return nil, fmt.Errorf("预置工具需要有效的 MySQL 或 PostgreSQL 分析直连")
		}
		if kind == "mysql" {
			c.Schema = c.Database
		} else if strings.TrimSpace(c.Schema) == "" {
			c.Schema = "public"
		}
		if !direct.BusinessSchema(c.Schema) {
			return nil, fmt.Errorf("预置工具只支持业务库和业务 Schema")
		}
		name := kind + "_" + action
		if groups[name] == nil {
			groups[name] = map[string]model.Connection{}
		}
		if _, exists := groups[name][c.Database]; exists {
			return nil, fmt.Errorf("同一预置工具不能重复绑定同名库 %s", c.Database)
		}
		groups[name][c.Database] = c
	}
	return groups, nil
}

func (s *Server) addPrebuilt(server *mcp.Server, mc *mcpReqCtx) {
	for name, dbs := range mc.prebuilt {
		names := slices.Sorted(maps.Keys(dbs))
		props := map[string]any{"database": map[string]any{"type": "string", "enum": names, "description": "仅限此端点授权的数据库"}}
		required := []string{}
		if len(names) > 1 {
			required = append(required, "database")
		}
		desc := "列出已授权数据库的表和字段，不返回样本行。"
		execute := strings.HasSuffix(name, "_execute_sql")
		if execute {
			desc = "在指定库执行单条只读 SELECT，最多 500 行。使用基本 SELECT、JOIN、聚合及子查询，不支持 CTE、变量或任意函数。先用 list_tables 核对字段。可指定 chart，x 为维度，y 为数值列别名数组。"
			required = append(required, "sql")
			props["sql"] = map[string]any{"type": "string", "maxLength": 32768}
			props["chart"] = chartSchemaProperty()
		}
		schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		tool := &mcp.Tool{Name: name, Description: desc, InputSchema: schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
		if execute {
			s.attachChart(server, tool, model.Chart{ID: "dynamic-" + name, Kind: "table", Name: "动态查询结果"}, mc.release.ID)
		}
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			start := time.Now()
			result, err := s.callPrebuilt(ctx, mc, dbs, execute, req.Params.Arguments)
			level, detail := "info", "完成"
			if err != nil {
				level = "error"
				detail = "失败"
				result = toolError(err.Error())
			} else {
				s.store.IncrementEndpointCall(ctx, mc.endpoint.ID, float64(time.Since(start).Milliseconds()))
			}
			s.audit(mc.ws.ID, "mcp", level, mc.actor, "mcp_prebuilt", name, time.Since(start).Milliseconds(), mc.endpoint.Slug+" "+detail)
			return result, nil
		})
	}
}

func (s *Server) callPrebuilt(ctx context.Context, mc *mcpReqCtx, dbs map[string]model.Connection, execute bool, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var a struct {
		Database string
		SQL      string
		Chart    *chartOverride
	}
	if len(raw) > 0 && json.Unmarshal(raw, &a) != nil {
		return nil, fmt.Errorf("查询参数格式错误")
	}
	if !execute && (a.SQL != "" || a.Chart != nil) {
		return nil, fmt.Errorf("表清单工具不接受查询或图表参数")
	}
	if err := validateChartOverride(a.Chart); err != nil {
		return nil, err
	}
	if a.Database == "" && len(dbs) == 1 {
		for db := range dbs {
			a.Database = db
		}
	}
	c, ok := dbs[a.Database]
	if !ok {
		return nil, fmt.Errorf("请选择已授权数据库")
	}
	if c.TenantPolicy.Enabled && mc.tenant == "" {
		return nil, fmt.Errorf("缺少有效租户身份")
	}
	c.TenantPolicy.CrossDatabaseConnections = nil
	c.CrossDatabasePolicies = nil
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out := map[string]any{"database": c.Database}
	var meta mcp.Meta
	if !execute {
		tables, err := direct.TestConnection(ctx, c, "", s.cfg.DataDir, true)
		if err != nil {
			return nil, fmt.Errorf("无法读取库表元数据")
		}
		list := []any{}
		for _, t := range tables {
			if t.Schema != c.Schema {
				continue
			}
			if c.TenantPolicy.Enabled && direct.CheckTenantSQL(c, "SELECT * FROM `"+strings.ReplaceAll(t.Name, "`", "``")+"`", []model.TableMeta{t}) != nil {
				continue
			}
			list = append(list, map[string]any{"schema": t.Schema, "name": t.Name, "columns": t.Columns, "comment": t.Comment})
		}
		out["tables"] = list
	} else {
		sql, err := direct.ScopedSQL(c, a.SQL)
		if err != nil {
			return nil, err
		}
		pw, err := direct.ResolveConnectionPassword(c, s.cfg.DataDir, "")
		if err != nil {
			return nil, fmt.Errorf("无法加载凭据")
		}
		res, err := s.pools.QueryPreview(direct.WithMCPTenant(ctx, mc.tenant), c, pw, sql, nil, 500)
		if err != nil {
			return nil, fmt.Errorf("查询失败，请检查字段、租户规则和 SQL 语法")
		}
		out["columns"], out["rows"], out["rowCount"], out["truncated"] = res.Columns, res.Rows, res.RowCount, res.Truncated
		chart, err := resolveEffectiveChart(nil, a.Chart, res.Columns, "动态查询结果")
		if err != nil {
			return nil, err
		}
		out["chart"] = chart
		if mc.endpoint.ChartExport {
			export := map[string]any{"database": c.Database, "sql": sql}
			if option := buildChartExportOption(chart, res.Rows); option != nil {
				export["option"] = option
			}
			meta = mcp.Meta{"chartExport": export}
		}
	}
	b, err := json.Marshal(out)
	if err != nil || len(b) > 4<<20 {
		return nil, fmt.Errorf("查询结果过大，请缩小查询范围")
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}, StructuredContent: out, Meta: meta}, nil
}
