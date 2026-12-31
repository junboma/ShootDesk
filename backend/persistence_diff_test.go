package main

import (
	"fmt"
	"testing"
)

func TestPersistenceDiffKeepsOrderDeletionAndNestedUpdates(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"first", "second", "third"} {
		f.status(f.req("alice", "customers", "POST", M{"name": name, "phone": "1"}, nil), 200)
	}
	before := f.snapshot()
	_, err := f.store.change(fmt.Sprint(before.Revision), func(st *State) {
		first, third := st.Customers[0], st.Customers[2]
		third["notes"] = "updated alongside reorder"
		st.Customers = []M{third, first}
	})
	must(err)
	current := f.snapshot()
	eq(t, len(current.Customers), 2)
	eq(t, s(current.Customers[0], "id"), s(before.Customers[2], "id"))
	eq(t, s(current.Customers[1], "id"), s(before.Customers[0], "id"))
	eq(t, s(current.Customers[0], "notes"), "updated alongside reorder")
	// An unrelated settings save must not rewrite entity payloads.
	_, err = f.store.db.Exec(`CREATE TRIGGER reject_customer_rewrite BEFORE UPDATE ON customers BEGIN SELECT RAISE(ABORT,'unexpected customer update'); END`)
	must(err)
	f.status(f.req("admin", "settings", "PATCH", M{"studioName": "unchanged entities"}, nil), 200)
	eq(t, f.snapshot().Customers, current.Customers)
	// A failed changed-row write still rolls back deletions and the revision.
	current = f.snapshot()
	_, err = f.store.change(fmt.Sprint(current.Revision), func(st *State) { st.Customers = st.Customers[:1]; st.Customers[0]["notes"] = "must rollback" })
	if err == nil {
		t.Fatal("forced SQL failure committed")
	}
	eq(t, f.snapshot(), current)
}
