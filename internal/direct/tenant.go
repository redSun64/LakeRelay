package direct

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/pingcap/tidb/pkg/parser"
	"github.com/pingcap/tidb/pkg/parser/ast"
	"github.com/pingcap/tidb/pkg/parser/format"
	_ "github.com/pingcap/tidb/pkg/parser/test_driver"
	"github.com/redSun64/LakeRelay/internal/model"
)

type mcpTenantKey struct{}

func IsMCPRequest(ctx context.Context) bool {
	_, ok := ctx.Value(mcpTenantKey{}).(string)
	return ok
}

func WithMCPTenant(ctx context.Context, tenant string) context.Context {
	return context.WithValue(ctx, mcpTenantKey{}, tenant)
}

var (
	intTenantRE = regexp.MustCompile(`^-?[0-9]+$`)
	sqlStrEsc   = strings.NewReplacer(`\`, `\\`, `'`, `\'`)
)

func tenantPredicate(col model.Column, tenant string, preflight bool) (string, error) {
	id := ident(col.Name)
	dataType := strings.ToLower(strings.TrimSpace(col.Type))
	switch dataType {
	case "tinyint", "smallint", "mediumint", "int", "bigint":
		if intTenantRE.MatchString(tenant) {
			return fmt.Sprintf("%s = %s", id, tenant), nil
		}
		if preflight {
			return fmt.Sprintf("%s = 0", id), nil
		}
		return "", fmt.Errorf("租户值 %q 与数值列 %s 类型不匹配", tenant, col.Name)
	case "char", "varchar", "tinytext", "text", "mediumtext", "longtext", "binary", "varbinary":
		if !strings.ContainsRune(tenant, 0) {
			// Equality lets MySQL/MariaDB use the tenant index; BINARY re-checks exact
			// bytes against case-insensitive collations and PAD SPACE comparisons.
			return fmt.Sprintf("%s = '%s' AND CAST(%s AS BINARY) = X'%x'", id, sqlStrEsc.Replace(tenant), id, tenant), nil
		}
	}
	// Hex encoding preserves exact tenant bytes without adding placeholders to user SQL.
	return fmt.Sprintf("CAST(%s AS BINARY) = X'%x'", id, tenant), nil
}

type tenantTableKey struct{ database, name string }

func tableRef(c model.Connection, t *ast.TableName) tenantTableKey {
	db := t.Schema.O
	if db == "" {
		db = c.Database
	}
	return tenantTableKey{db, t.Name.O}
}

type tenantVisitor struct {
	c         model.Connection
	tenant    string
	preflight bool
	tables    map[tenantTableKey]model.TableMeta
	ctes      map[string]bool
	seen      map[*ast.TableName]bool
	sources   []*ast.TableSource
	err       error
}

func (v *tenantVisitor) Enter(n ast.Node) (ast.Node, bool) {
	switch x := n.(type) {
	case *ast.CommonTableExpression:
		v.ctes[x.Name.O] = true
	case *ast.TableSource:
		if t, ok := x.Source.(*ast.TableName); ok {
			v.seen[t] = true
			v.sources = append(v.sources, x)
		}
	case *ast.TableName:
		if !v.seen[x] {
			v.err = fmt.Errorf("不支持该表访问方式")
		}
	case *ast.SelectStmt:
		if x.SelectIntoOpt != nil || x.LockInfo != nil || x.Kind != ast.SelectStmtKindSelect {
			v.err = fmt.Errorf("仅支持普通 SELECT")
		}
	}
	return n, v.err != nil
}
func (v *tenantVisitor) Leave(n ast.Node) (ast.Node, bool) {
	return n, v.err == nil
}
func ident(x string) string { return quoteIdentFor(model.FamilyMySQL, x) }
func (v *tenantVisitor) filter(s *ast.TableSource, t *ast.TableName) error {
	name := t.Name.O
	key := tableRef(v.c, t)
	table, exists := v.tables[key]
	if !exists && t.Schema.O == "" && v.ctes[name] {
		return nil
	}
	if !exists || v.ctes[name] || len(t.IndexHints) > 0 || len(t.PartitionNames) > 0 {
		return fmt.Errorf("无法确认表 %s 的隔离规则", name)
	}
	p := v.c.TenantPolicy
	if key.database != v.c.Database {
		p = v.c.CrossDatabasePolicies[key.database]
	}
	if slices.Contains(p.PublicTables, name) {
		return nil
	}
	field := p.TableOverrides[name]
	var matches []string
	for _, col := range table.Columns {
		if field != "" {
			if col.Name == field {
				matches = append(matches, col.Name)
			}
			continue
		}
		if strings.EqualFold(col.Name, p.DefaultColumn) || slices.ContainsFunc(p.ColumnAliases, func(a string) bool { return strings.EqualFold(a, col.Name) }) {
			matches = append(matches, col.Name)
		}
	}
	if len(matches) != 1 {
		return fmt.Errorf("请确认表 %s 的租户字段", name)
	}
	var matchedCol model.Column
	for _, col := range table.Columns {
		if col.Name == matches[0] {
			matchedCol = col
			break
		}
	}
	pred, err := tenantPredicate(matchedCol, v.tenant, v.preflight)
	if err != nil {
		return err
	}
	q := fmt.Sprintf("SELECT * FROM %s.%s WHERE %s", ident(key.database), ident(name), pred)
	sub, err := parser.New().ParseOneStmt(q, "", "")
	if err != nil {
		return err
	}
	s.Source = sub.(*ast.SelectStmt)
	if s.AsName.O == "" {
		s.AsName = t.Name
	}
	return nil
}
func rewriteTenantSQL(c model.Connection, tenant, sql string, lookup func([]string) ([]model.TableMeta, error)) (string, error) {
	return rewriteTenantSQLMode(c, tenant, sql, false, func(_ string, n []string) ([]model.TableMeta, error) { return lookup(n) })
}

func rewriteTenantSQLMode(c model.Connection, tenant, sql string, preflight bool, lookup func(string, []string) ([]model.TableMeta, error)) (string, error) {
	if tenant == "" || c.Database == "" || strings.Contains(sql, "/*!") || strings.Contains(sql, "/*T!") {
		return "", fmt.Errorf("缺少租户或不支持的 SQL")
	}
	stmt, err := parser.New().ParseOneStmt(sql, "", "")
	if err != nil {
		return "", fmt.Errorf("无法安全解析租户查询: %w", err)
	}
	switch stmt.(type) {
	case *ast.SelectStmt, *ast.SetOprStmt:
	default:
		return "", fmt.Errorf("仅支持查询")
	}
	v := tenantVisitor{c: c, tenant: tenant, preflight: preflight, tables: map[tenantTableKey]model.TableMeta{}, ctes: map[string]bool{}, seen: map[*ast.TableName]bool{}}
	if _, ok := stmt.Accept(&v); !ok || v.err != nil {
		return "", fmt.Errorf("租户隔离失败: %v", v.err)
	}
	groups := map[string][]string{}
	for t := range v.seen {
		k := tableRef(c, t)
		if k.database != c.Database && (!c.TenantPolicy.Enabled || c.TenantPolicy.CrossDatabaseConnections[k.database] == "" || !c.CrossDatabasePolicies[k.database].Enabled) {
			return "", fmt.Errorf("隔离查询未授权跨库访问 %s", k.database)
		}
		groups[k.database] = append(groups[k.database], k.name)
	}
	for db, names := range groups {
		tables, err := lookup(db, names)
		if err != nil {
			return "", err
		}
		for _, t := range tables {
			if t.Schema == db {
				v.tables[tenantTableKey{db, t.Name}] = t
			}
		}
	}
	for _, s := range v.sources {
		if err := v.filter(s, s.Source.(*ast.TableName)); err != nil {
			return "", err
		}
	}
	var b strings.Builder
	err = stmt.Restore(format.NewRestoreCtx(format.DefaultRestoreFlags|format.RestoreStringEscapeBackslash, &b))
	return b.String(), err
}

// Resolve only referenced tables inside the same transaction as the data query.
// Do not trust saved discovery results after column changes.
func tenantColumns(ctx context.Context, q queryer, database string, names []string) ([]model.TableMeta, error) {
	if len(names) == 0 {
		return nil, nil
	}
	args := []any{database}
	for _, name := range names {
		args = append(args, name)
	}
	rows, err := q.QueryContext(ctx, "SELECT TABLE_NAME,COLUMN_NAME,DATA_TYPE FROM information_schema.COLUMNS WHERE BINARY TABLE_SCHEMA=? AND TABLE_NAME IN (?"+strings.Repeat(",?", len(names)-1)+") ORDER BY BINARY TABLE_NAME,ORDINAL_POSITION", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []model.TableMeta
	for rows.Next() {
		var name, col, dataType string
		if err := rows.Scan(&name, &col, &dataType); err != nil {
			return nil, err
		}
		if len(tables) == 0 || tables[len(tables)-1].Name != name {
			tables = append(tables, model.TableMeta{Name: name, Schema: database})
		}
		t := &tables[len(tables)-1]
		t.Columns = append(t.Columns, model.Column{Name: col, Type: dataType})
	}
	return tables, rows.Err()
}

func CheckTenantSQL(c model.Connection, sql string, tables []model.TableMeta) error {
	if connFamily(c) != model.FamilyMySQL {
		return fmt.Errorf("租户隔离仅支持 MySQL 直连")
	}
	_, err := rewriteTenantSQLMode(c, "preflight", sql, true, func(string, []string) ([]model.TableMeta, error) { return tables, nil })
	return err
}
