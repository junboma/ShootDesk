package main

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkDeadlineRead(b *testing.B) {
	store, err := openStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.db.Close()
	tx, err := store.db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	member := M{"id": "p", "name": "Photographer", "username": "p", "role": "photographer"}
	if _, err = tx.Exec("INSERT INTO members(id,position,payload) VALUES('p',0,?)", jsonText(member)); err != nil {
		b.Fatal(err)
	}
	booking := M{"id": "b", "kind": "shoot", "status": "completed", "photographerId": "p", "start": "2026-12-01T09:00", "end": "2026-12-01T10:00", "deadlines": M{"deliveryDate": "2026-12-30", "advanceDays": "3"}}
	if _, err = tx.Exec("INSERT INTO bookings(id,position,payload) VALUES('b',0,?)", jsonText(booking)); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		id := fmt.Sprint("media-", i)
		if _, err = tx.Exec("INSERT INTO media(id,position,payload) VALUES(?,?,?)", id, i, jsonText(M{"id": id, "notes": strings.Repeat("x", 1024)})); err != nil {
			b.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	for _, kind := range []string{"full-state", "deadline-only"} {
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				tx, err := store.db.Begin()
				if err != nil {
					b.Fatal(err)
				}
				if kind == "full-state" {
					_, err = readState(tx)
				} else {
					_, err = readDeadlineState(tx, "")
				}
				tx.Rollback()
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
