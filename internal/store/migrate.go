package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/Joshfyn/feedoptima/internal/seed"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Prepare brings the schema up to date and loads the seed data once.
func (d *DB) Prepare(ctx context.Context) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	if err := migrate(ctx, d.sql, files); err != nil {
		return err
	}
	return inTx(ctx, d.sql, func(tx *sql.Tx) error {
		added, err := seed.Load(ctx, tx)
		if err != nil {
			return fmt.Errorf("loading seed data failed, and nothing was added: %w", err)
		}
		if added {
			slog.Info("seed data loaded")
		}
		return nil
	})
}

// migrate runs each new file in its own transaction. The schema version is the
// number of files applied, kept in SQLite's user_version, which rolls back too.
func migrate(ctx context.Context, db *sql.DB, files fs.FS) error {
	names, err := fs.Glob(files, "*.sql") // sorted by name
	if err != nil {
		return err
	}
	current, err := schemaVersion(ctx, db)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if current > len(names) {
		return fmt.Errorf("the database has schema version %d, but this version of FeedOptima only knows version %d. Use a newer FeedOptima", current, len(names))
	}
	for i := current; i < len(names); i++ {
		script, err := fs.ReadFile(files, names[i])
		if err != nil {
			return err
		}
		err = inTx(ctx, db, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(script)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s failed, and the database was left as it was: %w", names[i], err)
		}
		slog.Info("migration applied", "name", names[i])
	}
	return nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func schemaVersion(ctx context.Context, q queryer) (version int, err error) {
	err = q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	return version, err
}

func inTx(ctx context.Context, db *sql.DB, f func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after a commit
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
