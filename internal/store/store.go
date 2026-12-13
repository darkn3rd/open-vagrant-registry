// Package store holds all persistence for the registry: the
// organization → project → registry → box → version → provider →
// architecture tree, plus users, service principals and tokens.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/darkn3rd/open-vagrant-registry/internal/db"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
)

type Store struct {
	db *db.DB
}

func New(d *db.DB) *Store { return &Store{db: d} }

func (s *Store) DB() *db.DB { return s.db }

func newID() string { return uuid.NewString() }

type scanner interface{ Scan(...any) error }

// mapErr turns driver errors into ErrNotFound / ErrConflict.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrConflict
	}
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrConflict
	}
	return err
}

func affectedOrNotFound(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func ptrTime(t db.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	v := t.Time
	return &v
}

// Page is an offset/limit window used by every list call.
type Page struct {
	Offset int
	Limit  int
}

func (p Page) norm() Page {
	if p.Limit <= 0 || p.Limit > 1000 {
		p.Limit = 100
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

// fetch returns limit+1 rows so callers can tell whether a next page exists.
func (p Page) sql() (string, []any) {
	p = p.norm()
	return " LIMIT ? OFFSET ?", []any{p.Limit + 1, p.Offset}
}

// trim cuts the extra probe row and reports whether there is more.
func trim[T any](items []T, p Page) ([]T, bool) {
	p = p.norm()
	if len(items) > p.Limit {
		return items[:p.Limit], true
	}
	return items, false
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRow(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v, mapErr(err)
}

// DeleteSetting removes key; a missing key is not an error.
func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM settings WHERE key = ?`, key)
	return err
}

// SetSettingIfAbsent stores value unless key already has one, and returns
// whichever value ends up stored.
func (s *Store) SetSettingIfAbsent(ctx context.Context, key, value string) (string, error) {
	_, err := s.db.Exec(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO NOTHING`, key, value)
	if err != nil {
		return "", err
	}
	return s.GetSetting(ctx, key)
}
