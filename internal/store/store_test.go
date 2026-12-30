package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCreatesDatabase(t *testing.T) {
	// Characters with a meaning in URLs must not change which file is opened.
	dir := filepath.Join(t.TempDir(), "my data #1 50%")
	if err := PrepareDir(dir); err != nil {
		t.Fatal(err)
	}
	db := Open(dir)
	defer db.Close()
	if s := db.Status(t.Context()); s.State != "ok" || s.Engine == "" {
		t.Fatalf("status = %+v", s)
	}
	if _, err := os.Stat(filepath.Join(dir, fileName)); err != nil {
		t.Error(err)
	}
	var journal string
	var foreignKeys int
	if err := db.sql.QueryRow("PRAGMA journal_mode").Scan(&journal); err != nil || journal != "wal" {
		t.Errorf("journal_mode = %q, %v", journal, err)
	}
	if err := db.sql.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, %v", foreignKeys, err)
	}
}

func TestStatusExplainsUnusableFile(t *testing.T) {
	t.Run("not a database", func(t *testing.T) {
		dir := t.TempDir()
		junk := []byte(strings.Repeat("this is not a database ", 100))
		if err := os.WriteFile(filepath.Join(dir, fileName), junk, 0o600); err != nil {
			t.Fatal(err)
		}
		checkProblem(t, dir, "damaged")
	})
	t.Run("a folder", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, fileName), 0o700); err != nil {
			t.Fatal(err)
		}
		checkProblem(t, dir, "could not be opened")
	})
}

func checkProblem(t *testing.T, dir, want string) {
	t.Helper()
	db := Open(dir)
	defer db.Close()
	s := db.Status(t.Context())
	if s.State != "error" || !strings.Contains(s.Problem, want) {
		t.Errorf("status = %+v, want a problem containing %q", s, want)
	}
}

func TestPrepareDirRefusesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrepareDir(file); err == nil {
		t.Error("want an error when the data folder is a file")
	}
}
