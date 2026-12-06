package store

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"

	_ "go.mau.fi/util/dbutil/litestream"
)

// The people table as the Messenger-only versions created it, before schema versions.
const unversionedPeople = `
CREATE TABLE people (
    id INTEGER PRIMARY KEY,
    fbid TEXT NOT NULL UNIQUE,
    is_self INTEGER NOT NULL DEFAULT 0,
    name TEXT,
    avatar_sha256 TEXT,
    updated_at INTEGER NOT NULL
);
INSERT INTO people (fbid, is_self, name, updated_at) VALUES ('100', 1, 'Me', 1), ('200', 0, 'Alice', 1);
`

func TestMigratesUnversionedDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.db")
	db, err := sql.Open("sqlite3-fk-wal", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(unversionedPeople); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	for range 2 {
		st, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var remoteID string
		if err = st.db.QueryRow("SELECT remote_id FROM people WHERE is_self").Scan(&remoteID); err != nil || remoteID != "100" {
			t.Fatalf("self after migration: %q, %v", remoteID, err)
		}
		version, _, err := st.GetKV(t.Context(), schemaVersionKey)
		if err != nil || version != strconv.Itoa(len(migrations)) {
			t.Fatalf("schema version %q, %v", version, err)
		}
		_ = st.Close()
	}
}

func TestNewDatabaseStartsAtLatestVersion(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	version, _, err := st.GetKV(t.Context(), schemaVersionKey)
	if err != nil || version != strconv.Itoa(len(migrations)) {
		t.Fatalf("schema version %q, %v", version, err)
	}
}

// A database from before the network's own forms were kept gets their columns.
func TestMigratesToNativeEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"DROP INDEX raw_events_event", "ALTER TABLE raw_events DROP COLUMN native_type",
		"ALTER TABLE raw_events DROP COLUMN native", "ALTER TABLE message_edits DROP COLUMN event_id",
		"UPDATE kv SET value = '4' WHERE key = '" + schemaVersionKey + "'",
	} {
		if _, err = st.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = st.Close()

	if st, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, c := range [][2]string{{"raw_events", "native_type"}, {"raw_events", "native"}, {"message_edits", "event_id"}} {
		var exists bool
		err = st.db.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_table_info(?) WHERE name = ?)", c[0], c[1]).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("%s.%s missing after migration: %v", c[0], c[1], err)
		}
	}
	var index bool
	if err = st.db.QueryRow("SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE name = 'raw_events_event')").Scan(&index); err != nil || !index {
		t.Fatalf("raw_events_event missing after migration: %v", err)
	}
}
