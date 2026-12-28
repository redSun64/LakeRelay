package cdcpipeline

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	driver "github.com/go-sql-driver/mysql"

	"github.com/redSun64/LakeRelay/internal/model"
)

type mysqlConnector struct {
	conn     model.Connection
	job      model.CDCJob
	password string
	db       *sql.DB
}

func mysqlConnConfig(c model.Connection, password string) *driver.Config {
	cfg := driver.NewConfig()
	cfg.User = c.Username
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	cfg.DBName = c.Database
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout = 10 * time.Second
	cfg.ReadTimeout = 0
	cfg.WriteTimeout = 0
	cfg.AllowNativePasswords = true
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	return cfg
}

func (c *mysqlConnector) mysqlDSN() string {
	cfg := mysqlConnConfig(c.conn, c.password)
	return cfg.FormatDSN()
}

func newMySQLConnector(conn model.Connection, job model.CDCJob, password string) (Connector, error) {
	if err := validateSyncConnection(conn); err != nil {
		return nil, err
	}
	c := &mysqlConnector{conn: conn, job: job, password: password}
	db, err := sql.Open("mysql", c.mysqlDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	c.db = db
	return c, nil
}

func (c *mysqlConnector) Close() error {
	if c.db != nil {
		return c.db.Close()
	}
	return nil
}

func (c *mysqlConnector) schemaName() string {
	if strings.TrimSpace(c.job.SourceSchema) != "" {
		return c.job.SourceSchema
	}
	return c.conn.Database
}

func (c *mysqlConnector) LoadSchema(ctx context.Context) ([]model.Column, []string, error) {
	schema := c.schemaName()
	rows, err := c.db.QueryContext(ctx, `SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE FROM information_schema.columns
		WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION`, schema, c.job.SourceTable)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	cols := []model.Column{}
	for rows.Next() {
		var name, dataType, nullable string
		if err := rows.Scan(&name, &dataType, &nullable); err != nil {
			return nil, nil, err
		}
		cols = append(cols, model.Column{Name: name, Type: mysqlTypeToDuck(dataType), Nullable: strings.EqualFold(nullable, "YES")})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(cols) == 0 {
		return nil, nil, fmt.Errorf("源表 %s.%s 不存在或没有可读列", schema, c.job.SourceTable)
	}
	pkRows, err := c.db.QueryContext(ctx, `SELECT COLUMN_NAME FROM information_schema.key_column_usage
		WHERE TABLE_SCHEMA=? AND TABLE_NAME=? AND CONSTRAINT_NAME='PRIMARY' ORDER BY ORDINAL_POSITION`, schema, c.job.SourceTable)
	if err != nil {
		return nil, nil, err
	}
	defer pkRows.Close()
	pks := []string{}
	for pkRows.Next() {
		var name string
		if err := pkRows.Scan(&name); err != nil {
			return nil, nil, err
		}
		pks = append(pks, name)
	}
	return cols, pks, pkRows.Err()
}

func mysqlTypeToDuck(dataType string) string {
	switch strings.ToLower(strings.TrimSpace(dataType)) {
	case "tinyint", "smallint", "mediumint", "int", "integer", "bigint", "year":
		return "BIGINT"
	case "decimal", "numeric", "float", "double", "real":
		return "DOUBLE"
	case "bit":
		return "BIGINT"
	case "bool", "boolean":
		return "BOOLEAN"
	case "date":
		return "DATE"
	case "datetime", "timestamp":
		return "TIMESTAMP"
	default:
		return "VARCHAR"
	}
}

func quoteMySQLIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}
