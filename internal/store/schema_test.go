package store

import (
	"strings"
	"testing"
	"testing/fstest"
)

func prepared(t *testing.T) *DB {
	t.Helper()
	db := Open(t.TempDir())
	t.Cleanup(func() { db.Close() })
	if err := db.Prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPrepareTwiceChangesNothing(t *testing.T) {
	db := prepared(t)
	first, err := db.Schema(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
	second, err := db.Schema(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || second.Version != first.Version {
		t.Errorf("versions %d and %d", first.Version, second.Version)
	}
	want := map[string]int64{"ingredients": 2050, "animal_profiles": 12, "baselines": 12, "suppliers": 520, "events": 0}
	for i, table := range second.Tables {
		if table != first.Tables[i] {
			t.Errorf("%v became %v", first.Tables[i], table)
		}
		if n, ok := want[table.Name]; ok && n != table.Rows {
			t.Errorf("%s has %d rows, want %d", table.Name, table.Rows, n)
		}
		delete(want, table.Name)
	}
	if len(want) > 0 {
		t.Errorf("missing tables: %v", want)
	}
}

func TestSchemaProtections(t *testing.T) {
	db := prepared(t)
	s, err := db.Schema(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !s.MoneyOK || !s.ForeignKeys || !s.EventLogProtected {
		t.Errorf("schema = %+v", s)
	}
	var loose int
	err = db.sql.QueryRow(`SELECT count(*) FROM pragma_table_list t, pragma_table_info(t.name) c
		WHERE t.schema = 'main' AND t.type = 'table' AND t.name NOT LIKE 'sqlite_%' AND (NOT t.strict OR c.type NOT IN ('INTEGER', 'TEXT'))`).Scan(&loose)
	if err != nil || loose != 0 {
		t.Errorf("%d columns could hold decimals, %v", loose, err)
	}
	// Every money column must carry its own CHECK, whatever table it is in.
	for _, m := range s.MoneyColumns {
		var ddl string
		if err := db.sql.QueryRow("SELECT sql FROM sqlite_schema WHERE type = 'table' AND name = ?", m.Table).Scan(&ddl); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(ddl, "CHECK ("+m.Column+" >") {
			t.Errorf("%s.%s accepts negative money", m.Table, m.Column)
		}
	}
}

func TestDatabaseRefuses(t *testing.T) {
	db := prepared(t)
	if _, err := db.sql.Exec("INSERT INTO events (day, type, version, request_id, payload) VALUES (1, 'a', 1, 'r1', '{}')"); err != nil {
		t.Fatal(err)
	}
	for name, statement := range map[string]string{
		"delete event":          "DELETE FROM events",
		"update event":          "UPDATE events SET type = 'b'",
		"replace event":         "INSERT OR REPLACE INTO events (seq, day, type, version, payload) VALUES (1, 1, 'b', 1, '{}')",
		"replace by request ID": "INSERT OR REPLACE INTO events (day, type, version, request_id, payload) VALUES (1, 'b', 1, 'r1', '{}')",
		"unknown profile":       "INSERT INTO baselines (profile_id, name, kind, price_minor_per_kg, priced_on, is_default) VALUES (999, 'x', 'fixed', 1, 'x', 0)",
		"minimum above maximum": "UPDATE constraints SET min_value = 2, max_value = 1",
		"negative delivery fee": "UPDATE suppliers SET delivery_fee_minor = -1",
	} {
		if _, err := db.sql.Exec(statement); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestSelfTest(t *testing.T) {
	db := prepared(t)
	check := func(wantEventBlocked bool) {
		t.Helper()
		got, err := db.SelfTest(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 || !got[0].Blocked || !got[1].Blocked || got[2].Blocked != wantEventBlocked {
			t.Errorf("got %+v", got)
		}
	}
	check(true)
	// The test must notice when a protection is missing.
	if _, err := db.sql.Exec("DROP TRIGGER events_no_update"); err != nil {
		t.Fatal(err)
	}
	check(false)
	var left int
	if err := db.sql.QueryRow("SELECT (SELECT count(*) FROM events) + (SELECT count(*) FROM ingredients WHERE code = 'self-test')").Scan(&left); err != nil || left != 0 {
		t.Errorf("self-test left %d rows, %v", left, err)
	}
}

func TestFailedMigrationIsRolledBack(t *testing.T) {
	db := Open(t.TempDir())
	defer db.Close()
	files := fstest.MapFS{
		"0001_good.sql": {Data: []byte("CREATE TABLE a (x INTEGER) STRICT; CREATE TABLE b (x INTEGER) STRICT;")},
		"0002_bad.sql":  {Data: []byte("CREATE TABLE c (x INTEGER) STRICT; CREATE TABLE a (x INTEGER) STRICT;")},
	}
	err := migrate(t.Context(), db.sql, files)
	if err == nil || !strings.Contains(err.Error(), "0002_bad.sql") {
		t.Fatalf("err = %v, want it to name the migration", err)
	}
	s, err := db.Schema(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != 1 || len(s.Tables) != 2 {
		t.Errorf("schema = %+v, want only the first migration", s)
	}
	delete(files, "0002_bad.sql")
	delete(files, "0001_good.sql")
	if err := migrate(t.Context(), db.sql, files); err == nil {
		t.Error("a database from a newer version was accepted")
	}
}
