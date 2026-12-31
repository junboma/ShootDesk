package main

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

const staffInboxDedupQuery = "SELECT count(*) FROM app_staff_inbox WHERE id=? OR (kind='message' AND ?='message' AND app_revision=? AND message_id=? AND open_id=?)"
const staffInboxMessageIndex = "CREATE INDEX IF NOT EXISTS app_staff_inbox_message ON app_staff_inbox(app_revision,message_id,open_id) WHERE kind='message'"

func inboxLookupPlan(t testing.TB, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+staffInboxDedupQuery, "new-event", "message", "revision", "new-message", "open")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err = rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(plan, "; ")
}

func TestStaffInboxMessageLookupIndexSurvivesLegacyReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A pre-upgrade database may contain duplicate message combinations;
	// this is a non-unique lookup index, not a changed admission rule.
	_, err = store.db.Exec("INSERT INTO app_staff_inbox(id,app_revision,tenant,open_id,message_id,kind,body,status,created_at) VALUES('one','revision','tenant','open','message','message','{}','done',0),('two','revision','tenant','open','message','message','{}','done',1),('action','revision','tenant','open','message','action','{}','done',2)")
	if err != nil {
		store.db.Close()
		t.Fatal(err)
	}
	_, err = store.db.Exec("DROP INDEX IF EXISTS app_staff_inbox_message")
	store.db.Close()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		store, err = openStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		plan := inboxLookupPlan(t, store.db)
		if !strings.Contains(plan, "app_staff_inbox_message") || strings.Contains(plan, "SCAN app_staff_inbox") {
			store.db.Close()
			t.Fatalf("message deduplication lacks indexed lookup: %s", plan)
		}
		var count int
		must(store.db.QueryRow(staffInboxDedupQuery, "missing", "message", "revision", "message", "open").Scan(&count))
		eq(t, count, 2)
		must(store.db.QueryRow(staffInboxDedupQuery, "action", "action", "revision", "message", "open").Scan(&count))
		eq(t, count, 1)
		must(store.db.QueryRow(staffInboxDedupQuery, "missing", "action", "revision", "message", "open").Scan(&count))
		eq(t, count, 0)
		store.db.Close()
	}
}

func BenchmarkStaffInboxDedupHistory(b *testing.B) {
	store, err := openStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { store.db.Close() })
	tx, err := store.db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO app_staff_inbox(id,app_revision,tenant,open_id,message_id,kind,body,status,created_at) VALUES(?,'revision','tenant','open',?,'message','{}','done',?)")
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100000; i++ {
		if _, err = stmt.Exec(fmt.Sprint("event-", i), fmt.Sprint("message-", i), i); err != nil {
			b.Fatal(err)
		}
	}
	stmt.Close()
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"baseline-scan", "message-index"} {
		if mode == "baseline-scan" {
			_, err = store.db.Exec("DROP INDEX IF EXISTS app_staff_inbox_message")
		} else {
			_, err = store.db.Exec(staffInboxMessageIndex)
		}
		if err != nil {
			b.Fatal(err)
		}
		b.Logf("%s: %s", mode, inboxLookupPlan(b, store.db))
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var count int
				if err := store.db.QueryRow(staffInboxDedupQuery, "new-event", "message", "revision", "new-message", "open").Scan(&count); err != nil {
					b.Fatal(err)
				}
				if count != 0 {
					b.Fatal("unexpected duplicate")
				}
			}
		})
	}
}
