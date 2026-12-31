package main

import (
	"fmt"
	"strings"
	"testing"
)

// The full snapshot is the pre-refactor media read path. Use the same database
// and real read interfaces to compare cost independently of NAS/network speed.
func BenchmarkMediaSnapshot(b *testing.B) {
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
	insert := func(table string, count int, row func(int) M) {
		b.Helper()
		stmt, err := tx.Prepare("INSERT INTO " + table + "(id,position,payload) VALUES(?,?,?)")
		if err != nil {
			b.Fatal(err)
		}
		defer stmt.Close()
		for i := 0; i < count; i++ {
			record := row(i)
			if _, err = stmt.Exec(s(record, "id"), i, jsonText(record)); err != nil {
				b.Fatal(err)
			}
		}
	}
	notes := strings.Repeat("synthetic history ", 32)
	insert("members", 1, func(int) M {
		return M{"id": "photographer", "username": "photographer", "role": "photographer", "active": true}
	})
	insert("customers", 3000, func(i int) M { return M{"id": fmt.Sprint("c-", i), "name": "Synthetic client", "notes": notes} })
	insert("bookings", 3000, func(i int) M {
		return M{"id": fmt.Sprint("b-", i), "photographerId": "photographer", "customerId": fmt.Sprint("c-", i), "start": "2026-12-23T10:00", "end": "2026-12-23T12:00", "status": "completed", "notes": notes}
	})
	insert("staffWorkflows", 10000, func(i int) M { return M{"id": fmt.Sprint("w-", i), "kind": "audit", "reason": notes} })
	insert("media", 1, func(int) M { return M{"id": "album", "bookingId": "b-0", "kind": "folder", "path": "/synthetic"} })
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		read func() (State, error)
	}{
		{"full-state-baseline", store.snapshot},
		{"gallery-record", func() (State, error) { return store.mediaSnapshot(mediaRead{kind: "gallery", id: "album"}) }},
		{"customer-image", func() (State, error) { return store.mediaSnapshot(mediaRead{kind: "customer-images", id: "c-0"}) }},
		{"root-directory", func() (State, error) { return store.mediaSnapshot(mediaRead{kind: "gallery"}) }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				st, err := tc.read()
				if err != nil || len(st.Members) != 1 {
					b.Fatalf("read failed: %v", err)
				}
			}
		})
	}
}
