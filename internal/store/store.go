// Package store owns the SQLite database file.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
)

const fileName = "feedoptima.db"

// Status is safe to show to users: Problem never holds raw error text.
type Status struct {
	State   string `json:"state"` // "ok" or "error"
	Path    string `json:"path"`
	Engine  string `json:"engine,omitempty"`
	Problem string `json:"problem,omitempty"`
}

type DB struct {
	path string
	sql  *sql.DB
}

// PrepareDir creates the data folder and checks that files can be written there.
func PrepareDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("the data folder %q cannot be created: %w", dir, err)
	}
	probe, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return fmt.Errorf("the data folder %q cannot be written to: %w", dir, err)
	}
	probe.Close()
	return os.Remove(probe.Name())
}

// Open prepares the database in dir. It does not fail when the file is
// unusable: Status reports the problem, so the app can explain it on screen.
func Open(dir string) *DB {
	path, err := filepath.Abs(filepath.Join(dir, fileName))
	if err != nil {
		path = filepath.Join(dir, fileName)
	}
	db, err := driver.Open(dsn(path))
	if err != nil {
		slog.Error("cannot open database", "path", path, "error", err)
	}
	return &DB{path: path, sql: db}
}

func dsn(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // Windows drive letters
	}
	u := url.URL{Scheme: "file", OmitHost: true, Path: p}
	u.RawQuery = "_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=foreign_keys(1)"
	return u.String()
}

// Status asks SQLite to read the file, so a damaged database is noticed.
func (d *DB) Status(ctx context.Context) Status {
	s := Status{State: "error", Path: d.path}
	if d.sql == nil {
		s.Problem = "The database file could not be opened."
		return s
	}
	var tables int
	err := d.sql.QueryRowContext(ctx, "SELECT sqlite_version(), (SELECT count(*) FROM sqlite_schema)").Scan(&s.Engine, &tables)
	if err != nil {
		slog.Error("database check failed", "path", d.path, "error", err)
		s.Engine = ""
		s.Problem = explain(err)
		return s
	}
	s.State = "ok"
	return s
}

func explain(err error) string {
	switch {
	case errors.Is(err, sqlite3.NOTADB), errors.Is(err, sqlite3.CORRUPT):
		return "The file is damaged or is not a SQLite database."
	case errors.Is(err, sqlite3.CANTOPEN):
		return "The file could not be opened. Check that it is a file and that you are allowed to read and write it."
	case errors.Is(err, sqlite3.READONLY), errors.Is(err, sqlite3.PERM):
		return "The file is read-only."
	case errors.Is(err, sqlite3.BUSY), errors.Is(err, sqlite3.LOCKED):
		return "Another program is using the file."
	case errors.Is(err, sqlite3.FULL):
		return "The disk is full."
	default:
		return "The database did not answer."
	}
}

func (d *DB) Close() error {
	if d.sql == nil {
		return nil
	}
	return d.sql.Close()
}
