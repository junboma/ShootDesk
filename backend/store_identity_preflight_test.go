package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRejectedDatabaseKeepsJournalAndBytes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		version, id int
	}{
		{"wrong-product", currentSchema, 0x12345678},
		{"wrong-version", currentSchema + 1, databaseApplicationID},
		{"missing-business-tables", currentSchema, databaseApplicationID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "studio.db")
			foreign, err := sql.Open("sqlite", file)
			must(err)
			_, err = foreign.Exec(fmt.Sprintf("PRAGMA journal_mode=WAL; PRAGMA user_version=%d; PRAGMA application_id=%d; CREATE TABLE foreignData(value TEXT); INSERT INTO foreignData VALUES('preserve-me')", tc.version, tc.id))
			must(err)
			must(foreign.Close())
			must(os.Chmod(file, 0640))
			before, err := os.ReadFile(file)
			must(err)
			info, err := os.Stat(file)
			must(err)
			store, err := openStore(dir)
			if store != nil {
				store.db.Close()
			}
			if err == nil {
				t.Fatal("unrecognized database was accepted")
			}
			after, err := os.ReadFile(file)
			must(err)
			if !bytes.Equal(before, after) {
				t.Fatal("rejected database bytes changed")
			}
			current, err := os.Stat(file)
			must(err)
			eq(t, current.Mode().Perm(), info.Mode().Perm())
			check, err := sql.Open("sqlite", file)
			must(err)
			defer check.Close()
			var mode, value string
			must(check.QueryRow("PRAGMA journal_mode").Scan(&mode))
			must(check.QueryRow("SELECT value FROM foreignData").Scan(&value))
			eq(t, mode, "wal")
			eq(t, value, "preserve-me")
		})
	}
}

func TestIncompleteDatabaseFileIsNotReinitialized(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "studio.db")
	must(os.WriteFile(file, nil, 0640))
	store, err := openStore(dir)
	if store != nil {
		store.db.Close()
	}
	if err == nil {
		t.Fatal("an incomplete existing database must not silently initialize")
	}
	data, err := os.ReadFile(file)
	must(err)
	eq(t, len(data), 0)
}

// A subprocess exits without closing its SQLite connection, reproducing an
// interrupted write rather than mocking the driver's hot-journal recovery.
func TestCurrentDatabaseCrashWriter(t *testing.T) {
	dir := os.Getenv("LUMOTIONFLOW_CRASH_TEST_DIR")
	if dir == "" {
		return
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "studio.db"))
	must(err)
	_, err = db.Exec("PRAGMA cache_size=1; BEGIN IMMEDIATE; UPDATE studio_meta SET settings=json_set(settings,'$.crashRollbackProbe','uncommitted'); CREATE TABLE rollback_probe(payload BLOB); INSERT INTO rollback_probe VALUES(zeroblob(1048576))")
	must(err)
	os.Exit(0)
}

func TestCurrentDatabaseRecoversHotJournal(t *testing.T) {
	dir := t.TempDir()
	store, err := openStore(dir)
	must(err)
	must(store.db.Close())
	child := exec.Command(os.Args[0], "-test.run=^TestCurrentDatabaseCrashWriter$")
	child.Env = append(os.Environ(), "LUMOTIONFLOW_CRASH_TEST_DIR="+dir)
	output, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("crash writer failed: %v %s", err, output)
	}
	journal := filepath.Join(dir, "studio.db-journal")
	info, err := os.Stat(journal)
	must(err)
	if info.Size() <= 512 {
		t.Fatal("crash writer did not leave a rollback journal")
	}
	store, err = openStore(dir)
	must(err)
	defer store.db.Close()
	st, err := store.snapshot()
	must(err)
	if st.Settings["crashRollbackProbe"] != nil {
		t.Fatal("uncommitted business state survived recovery")
	}
	var count int
	must(store.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='rollback_probe'").Scan(&count))
	eq(t, count, 0)
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Fatalf("rollback journal remains after recovery: %v", err)
	}
}
