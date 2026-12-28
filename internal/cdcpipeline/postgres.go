package cdcpipeline

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/redSun64/LakeRelay/internal/model"
)

func cdcSlotName(jobID string) string {
	return "ads_cdc_" + shortHash(jobID)
}

func cdcPublicationName(jobID string) string {
	return "ads_pub_" + shortHash(jobID)
}

func shortHash(s string) string {
	h := fmt.Sprintf("%x", fnvHash(s))
	for len(h) < 12 {
		h = "0" + h
	}
	return h[:12]
}

func fnvHash(s string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

type postgresConnector struct {
	conn        model.Connection
	job         model.CDCJob
	password    string
	db          *sql.DB
	dsn         string
	replDSN     string
	slotName    string
	publication string
}

func pgConnString(c model.Connection, password string, replication bool) string {
	u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), Path: "/" + c.Database}
	u.User = url.UserPassword(c.Username, password)
	q := u.Query()
	ssl := strings.ToLower(strings.TrimSpace(c.SSLMode))
	if ssl == "" {
		ssl = "prefer"
	}
	q.Set("sslmode", ssl)
	q.Set("connect_timeout", "10")
	if replication {
		q.Set("replication", "database")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func newPostgresConnector(conn model.Connection, job model.CDCJob, password string) (Connector, error) {
	if err := validateSyncConnection(conn); err != nil {
		return nil, err
	}
	c := &postgresConnector{
		conn: conn, job: job, password: password,
		dsn:         pgConnString(conn, password, false),
		replDSN:     pgConnString(conn, password, true),
		slotName:    cdcSlotName(job.ID),
		publication: cdcPublicationName(job.ID),
	}
	if job.SlotName != "" {
		c.slotName = job.SlotName
	}
	if job.PublicationName != "" {
		c.publication = job.PublicationName
	}
	db, err := sql.Open("pgx", c.dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(3)
	c.db = db
	return c, nil
}

func (c *postgresConnector) Close() error {
	if c.db != nil {
		return c.db.Close()
	}
	return nil
}

func (c *postgresConnector) schemaName() string {
	if strings.TrimSpace(c.job.SourceSchema) != "" {
		return c.job.SourceSchema
	}
	if strings.TrimSpace(c.conn.Schema) != "" {
		return c.conn.Schema
	}
	return "public"
}

func pgTypeToDuck(dataType string) string {
	switch strings.ToLower(strings.TrimSpace(dataType)) {
	case "smallint", "integer", "bigint":
		return "BIGINT"
	case "numeric", "decimal", "real", "double precision":
		return "DOUBLE"
	case "boolean":
		return "BOOLEAN"
	case "date":
		return "DATE"
	case "timestamp without time zone", "timestamp with time zone":
		return "TIMESTAMP"
	case "bytea":
		return "VARCHAR"
	default:
		return "VARCHAR"
	}
}

func (c *postgresConnector) LoadSchema(ctx context.Context) ([]model.Column, []string, error) {
	schema := c.schemaName()
	rows, err := c.db.QueryContext(ctx, `SELECT column_name, data_type, is_nullable FROM information_schema.columns
		WHERE table_schema=$1 AND table_name=$2 ORDER BY ordinal_position`, schema, c.job.SourceTable)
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
		cols = append(cols, model.Column{Name: name, Type: pgTypeToDuck(dataType), Nullable: strings.EqualFold(nullable, "YES")})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(cols) == 0 {
		return nil, nil, fmt.Errorf("源表 %s.%s 不存在或没有可读列", schema, c.job.SourceTable)
	}
	pkRows, err := c.db.QueryContext(ctx, `SELECT a.attname FROM pg_index i
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		WHERE i.indisprimary AND i.indrelid = ($1)::regclass
		ORDER BY array_position(i.indkey, a.attnum)`, quotePGIdent(schema)+"."+quotePGIdent(c.job.SourceTable))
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

func quotePGIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
