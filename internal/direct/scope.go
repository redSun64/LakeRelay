package direct

import (
	"fmt"
	"github.com/pingcap/tidb/pkg/parser"
	"github.com/pingcap/tidb/pkg/parser/ast"
	"github.com/pingcap/tidb/pkg/parser/format"
	"slices"
	"strings"

	"github.com/pingcap/tidb/pkg/parser/mysql"
	"github.com/redSun64/LakeRelay/internal/engine"
	"github.com/redSun64/LakeRelay/internal/model"
)

// Inspect all nested sources including joins and subqueries. Only dynamic
// queries are restricted to the common analytical SELECT subset.
type sourceVisitor struct {
	dynamic bool
	schema  string
	refs    []string
	err     error
	tables  int
}

func (v *sourceVisitor) Leave(n ast.Node) (ast.Node, bool) { return n, v.err == nil }
func (v *sourceVisitor) Enter(n ast.Node) (ast.Node, bool) {
	switch x := n.(type) {
	case *ast.TableName:
		v.tables++
		if x.Schema.O != "" && !slices.Contains(v.refs, x.Schema.O) {
			v.refs = append(v.refs, x.Schema.O)
		}
		if v.dynamic {
			if x.Schema.O != "" && x.Schema.O != v.schema {
				v.err = fmt.Errorf("预置工具仅允许查询指定库或 Schema")
			}
			if len(x.PartitionNames) > 0 || len(x.IndexHints) > 0 || x.AsOf != nil || x.TableSample != nil {
				v.err = fmt.Errorf("不支持该表访问方式")
			}
			x.Schema = ast.NewCIStr(v.schema)
		}
	case *ast.SelectStmt:
		if x.SelectIntoOpt != nil || x.LockInfo != nil || x.Kind != ast.SelectStmtKindSelect {
			v.err = fmt.Errorf("仅支持普通 SELECT")
		}
	case *ast.VariableExpr, *ast.CommonTableExpression, *ast.TableOptimizerHint, ast.ParamMarkerExpr:
		if v.dynamic {
			v.err = fmt.Errorf("预置工具不支持变量、CTE、占位符或优化器提示")
		}
	case *ast.FuncCallExpr:
		if v.dynamic && (x.Schema.O != "" || !slices.Contains(strings.Fields("abs round floor ceil ceiling coalesce ifnull nullif if greatest least lower upper length char_length concat substring substr trim date date_format date_trunc year month day now current_date curdate"), x.FnName.L)) {
			v.err = fmt.Errorf("预置工具不支持函数 %s", x.FnName.O)
		}
	}
	return n, v.err != nil
}
func inspectSQL(q string, v *sourceVisitor, pg bool) (ast.StmtNode, error) {
	p := parser.New()
	if pg {
		p.SetSQLMode(mysql.ModeANSIQuotes | mysql.ModeNoBackslashEscapes)
	}
	stmt, err := p.ParseOneStmt(q, "", "")
	if err != nil {
		return nil, fmt.Errorf("无法解析 SELECT: %w", err)
	}
	switch stmt.(type) {
	case *ast.SelectStmt, *ast.SetOprStmt:
	default:
		return nil, fmt.Errorf("仅支持 SELECT")
	}
	stmt.Accept(v)
	return stmt, v.err
}
func DatabaseReferences(q string) ([]string, error) {
	v := &sourceVisitor{}
	_, err := inspectSQL(q, v, false)
	return v.refs, err
}
func ScopedSQL(c model.Connection, q string) (string, error) {
	if len(q) > 32768 || strings.ContainsAny(q, "\\\x00") || strings.Contains(q, "/*") {
		return "", fmt.Errorf("SQL 过长或包含不支持的字符")
	}
	if err := engine.ValidateSQL(q); err != nil {
		return "", err
	}
	pg := c.Kind == "postgres"
	schema := c.Database
	flags := format.DefaultRestoreFlags | format.RestoreStringEscapeBackslash
	if pg {
		schema = c.Schema
		if schema == "" {
			schema = "public"
		}
		flags = format.RestoreStringSingleQuotes | format.RestoreNameDoubleQuotes | format.RestoreKeyWordUppercase
	}
	if !BusinessSchema(schema) {
		return "", fmt.Errorf("请绑定业务数据库和 Schema")
	}
	v := &sourceVisitor{dynamic: true, schema: schema}
	stmt, err := inspectSQL(q, v, pg)
	if err != nil {
		return "", err
	}
	if v.tables == 0 {
		return "", fmt.Errorf("查询必须引用业务表")
	}
	var b strings.Builder
	if err = stmt.Restore(format.NewRestoreCtx(flags, &b)); err != nil {
		return "", err
	}
	return b.String(), nil
}

func BusinessSchema(schema string) bool {
	return !(schema == "" || strings.HasPrefix(strings.ToLower(schema), "pg_") || slices.Contains([]string{"mysql", "sys", "performance_schema", "information_schema"}, strings.ToLower(schema)))
}
