package server

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Tests run on SQLite and a local directory by default. Set
//
//	OVR_TEST_DATABASE_URL=postgres://user:pass@localhost:5432/db?sslmode=disable
//	OVR_TEST_STORAGE_URL=s3://bucket?endpoint=http://localhost:9000&use_path_style=true&region=us-east-1
//
// to run them against PostgreSQL and S3-compatible storage. Each test gets
// its own PostgreSQL schema and storage prefix.

func testDatabaseURL(t *testing.T, dir string) string {
	base := os.Getenv("OVR_TEST_DATABASE_URL")
	if base == "" {
		return "sqlite://" + filepath.ToSlash(filepath.Join(dir, "t.db"))
	}
	schema := "t_" + randHex()
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if a, err := sql.Open("pgx", base); err == nil {
			a.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
			a.Close()
		}
	})
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "search_path=" + schema
}

func testStorageURL(t *testing.T, dir string) string {
	base := os.Getenv("OVR_TEST_STORAGE_URL")
	if base == "" {
		return filepath.Join(dir, "boxes")
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "prefix=" + "t-" + randHex() + "/"
}

func randHex() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}
