// Package db opens SQLite or PostgreSQL from a URL and applies migrations.
//
// Queries are written once with "?" placeholders; Rebind converts them to
// PostgreSQL's $n form.
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Dialect int

const (
	SQLite Dialect = iota
	Postgres
)

type DB struct {
	*sql.DB
	Dialect Dialect
}

// Open accepts sqlite://path, sqlite::memory:, postgres:// or postgresql://.
func Open(url string) (*DB, error) {
	var (
		driver, dsn string
		dialect     Dialect
	)
	switch {
	case strings.HasPrefix(url, "sqlite://"), strings.HasPrefix(url, "sqlite:"):
		path := strings.TrimPrefix(strings.TrimPrefix(url, "sqlite://"), "sqlite:")
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		driver, dialect = "sqlite", SQLite
		dsn = path + sep + "_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)"
	case strings.HasPrefix(url, "postgres://"), strings.HasPrefix(url, "postgresql://"):
		driver, dsn, dialect = "pgx", url, Postgres
	default:
		return nil, fmt.Errorf("unsupported database URL %q (want sqlite:// or postgres://)", url)
	}
	sqldb, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if dialect == SQLite {
		// One writer at a time avoids SQLITE_BUSY under concurrent requests.
		sqldb.SetMaxOpenConns(1)
	}
	if err := sqldb.Ping(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return &DB{DB: sqldb, Dialect: dialect}, nil
}

func (d *DB) Migrate(ctx context.Context) error {
	gd := goose.DialectSQLite3
	if d.Dialect == Postgres {
		gd = goose.DialectPostgres
	}
	p, err := goose.NewProvider(gd, d.DB, mustSub(migrations, "migrations"))
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// Rebind rewrites "?" placeholders for the active dialect.
func (d *DB) Rebind(q string) string {
	if d.Dialect != Postgres {
		return q
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(q[i])
	}
	return b.String()
}

func (d *DB) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return d.DB.ExecContext(ctx, d.Rebind(q), args...)
}

func (d *DB) Query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return d.DB.QueryContext(ctx, d.Rebind(q), args...)
}

func (d *DB) QueryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return d.DB.QueryRowContext(ctx, d.Rebind(q), args...)
}

// Tx wraps sql.Tx with the same rebinding helpers.
type Tx struct {
	*sql.Tx
	db *DB
}

func (d *DB) InTx(ctx context.Context, fn func(*Tx) error) error {
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(&Tx{Tx: tx, db: d}); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (t *Tx) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return t.Tx.ExecContext(ctx, t.db.Rebind(q), args...)
}

func (t *Tx) QueryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return t.Tx.QueryRowContext(ctx, t.db.Rebind(q), args...)
}

// Time is stored as fixed-width UTC text so it sorts and compares the same
// way in SQLite and PostgreSQL.
type Time struct{ time.Time }

const timeLayout = "2006-01-02T15:04:05.000000000Z"

func Now() Time { return Time{time.Now().UTC()} }

func (t Time) Value() (driver.Value, error) {
	if t.IsZero() {
		return nil, nil
	}
	return t.UTC().Format(timeLayout), nil
}

func (t *Time) Scan(v any) error {
	switch x := v.(type) {
	case nil:
		t.Time = time.Time{}
		return nil
	case string:
		return t.parse(x)
	case []byte:
		return t.parse(string(x))
	case time.Time:
		t.Time = x.UTC()
		return nil
	}
	return fmt.Errorf("db.Time: cannot scan %T", v)
}

func (t *Time) parse(s string) error {
	if s == "" {
		t.Time = time.Time{}
		return nil
	}
	p, err := time.Parse(timeLayout, s)
	if err != nil {
		p, err = time.Parse(time.RFC3339Nano, s)
	}
	t.Time = p
	return err
}
