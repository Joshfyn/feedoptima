package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ncruces/go-sqlite3"
)

type Table struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

type MoneyColumn struct {
	Table  string `json:"table"`
	Column string `json:"column"`
	Type   string `json:"type"`
	OK     bool   `json:"ok"`
}

type Schema struct {
	Version           int           `json:"version"`
	Tables            []Table       `json:"tables"`
	MoneyColumns      []MoneyColumn `json:"money_columns"`
	MoneyOK           bool          `json:"money_ok"`
	ForeignKeys       bool          `json:"foreign_keys"`
	EventLogProtected bool          `json:"event_log_protected"`
}

// Schema reads the real database, not the migration files, so it also notices
// a table that was changed by hand.
func (d *DB) Schema(ctx context.Context) (Schema, error) {
	var s Schema
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return s, err
	}
	defer tx.Rollback()

	if s.Version, err = schemaVersion(ctx, tx); err != nil {
		return s, err
	}
	if err := tx.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&s.ForeignKeys); err != nil {
		return s, err
	}
	var triggers int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type = 'trigger'
		AND name IN ('events_no_update', 'events_no_delete', 'events_no_replace')`).Scan(&triggers)
	if err != nil {
		return s, err
	}
	s.EventLogProtected = triggers == 3

	rows, err := tx.QueryContext(ctx, `SELECT t.name, c.name, c.type, t.strict
		FROM pragma_table_list t, pragma_table_info(t.name) c
		WHERE t.schema = 'main' AND t.type = 'table' AND t.name NOT LIKE 'sqlite_%'
		ORDER BY t.name, c.cid`)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	s.MoneyOK = true
	for rows.Next() {
		var table, column, kind string
		var strict bool
		if err := rows.Scan(&table, &column, &kind, &strict); err != nil {
			return s, err
		}
		if n := len(s.Tables); n == 0 || s.Tables[n-1].Name != table {
			s.Tables = append(s.Tables, Table{Name: table})
		}
		ok := kind == "INTEGER" && strict
		if strings.Contains(column, "_minor") {
			s.MoneyColumns = append(s.MoneyColumns, MoneyColumn{Table: table, Column: column, Type: kind, OK: ok})
			s.MoneyOK = s.MoneyOK && ok
		}
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	for i := range s.Tables {
		// The name comes from the schema and is quoted.
		name := `"` + strings.ReplaceAll(s.Tables[i].Name, `"`, `""`) + `"`
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+name).Scan(&s.Tables[i].Rows); err != nil {
			return s, err
		}
	}
	s.MoneyOK = s.MoneyOK && len(s.MoneyColumns) > 0
	return s, nil
}

type Attempt struct {
	Name    string `json:"name"`
	Blocked bool   `json:"blocked"`
}

// SelfTest tries three things the database must refuse. Everything happens in
// a transaction that is always rolled back.
func (d *DB) SelfTest(ctx context.Context) ([]Attempt, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	const event = "INSERT INTO events (day, type, version, payload) VALUES (1, 'self-test', 1, '{}')"
	if _, err := tx.ExecContext(ctx, event); err != nil {
		return nil, fmt.Errorf("add an event to test with: %w", err)
	}
	const ingredient = `INSERT INTO ingredients (code, name, category, origin, source, price_minor_per_kg, import_share_ppm)
		VALUES ('self-test', 'Self-test', 'Self-test', 'curated', 'Self-test', %s, 0)`
	tests := []struct{ name, statement string }{
		{"Save a negative price", fmt.Sprintf(ingredient, "-100")},
		{"Save a price with a fraction of a kobo", fmt.Sprintf(ingredient, "100.5")},
		{"Edit an event", "UPDATE events SET day = 2 WHERE type = 'self-test'"},
	}
	var attempts []Attempt
	for _, t := range tests {
		_, err := tx.ExecContext(ctx, t.statement)
		if err != nil && !errors.Is(err, sqlite3.CONSTRAINT) {
			return nil, fmt.Errorf("%s: %w", t.name, err)
		}
		attempts = append(attempts, Attempt{Name: t.name, Blocked: err != nil})
	}
	return attempts, nil
}
