package main

import (
	"fmt"
	"testing"
)

func TestPerformanceVisibilityRetainsRoleAndRelationshipRules(t *testing.T) {
	st := emptyState()
	st.Customers = []M{{"id": "own", "ownerId": "p"}, {"id": "linked", "ownerId": "other"}, {"id": "hidden", "ownerId": "other"}}
	st.Bookings = []M{{"id": "mine", "photographerId": "p", "customerId": "linked", "status": "cancelled", "assistantIds": []any{}}, {"id": "other", "photographerId": "other", "customerId": "hidden", "assistantIds": []any{}}}
	st.Media = []M{{"id": "sample", "purpose": "sample"}, {"id": "own", "ownerId": "p"}, {"id": "linked", "bookingId": "mine"}, {"id": "hidden", "bookingId": "other", "ownerId": "p"}, {"id": "dangling", "bookingId": "missing", "ownerId": "p"}}
	ids := func(value any) []string {
		out := []string{}
		for _, row := range value.([]M) {
			out = append(out, s(row, "id"))
		}
		return out
	}
	for _, tc := range []struct {
		role             string
		customers, media []string
	}{
		{"photographer", []string{"own", "linked"}, []string{"sample", "own", "linked"}},
		{"makeup", []string{}, []string{"sample"}},
		{"admin", []string{"own", "linked", "hidden"}, []string{"sample", "own", "linked", "hidden", "dangling"}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			out := visibleState(st, User{Role: tc.role, WorkRoles: []string{tc.role}, MemberID: "p"})
			eq(t, ids(out["customers"]), tc.customers)
			eq(t, ids(out["media"]), tc.media)
		})
	}
	st.Bookings[0]["photographerId"] = "other"
	out := visibleState(st, User{Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: "p"})
	eq(t, ids(out["customers"]), []string{"own"})
	eq(t, ids(out["media"]), []string{"sample", "own"})
}

func TestPerformanceStoredDraftKeepsNestedChangesAndRollback(t *testing.T) {
	f := newFixture(t)
	st := f.snapshot()
	_, err := f.store.change(fmt.Sprint(st.Revision), func(draft *State) {
		draft.Members[0]["extra"] = M{"rows": []any{M{"value": "before"}}, "empty": []any{}, "null": nil}
	})
	must(err)
	st = f.snapshot()
	_, err = f.store.change(fmt.Sprint(st.Revision), func(draft *State) {
		obj(arr(obj(draft.Members[0]["extra"])["rows"])[0])["value"] = "after"
	})
	must(err)
	current := f.snapshot()
	eq(t, s(obj(arr(obj(current.Members[0]["extra"])["rows"])[0]), "value"), "after")
	eq(t, obj(current.Members[0]["extra"])["empty"], []any{})
	_, err = f.store.change(fmt.Sprint(current.Revision), func(draft *State) {
		obj(arr(obj(draft.Members[0]["extra"])["rows"])[0])["value"] = "must rollback"
		fail(409, "test rollback")
	})
	if err == nil {
		t.Fatal("failed mutation committed")
	}
	eq(t, f.snapshot(), current)
}

func TestPerformanceStaffLinksFollowOnlyCurrentAssignments(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		for _, id := range []string{"a", "b"} {
			st.Bookings = append(st.Bookings, merge(f.booking("alice", nil), M{"id": id, "makeupArtistId": f.ids["bob"], "assistantIds": []any{f.ids["reception"]}}))
		}
	})
	must(err)
	_, err = f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		st.Bookings[0]["notes"] = "only notes"
		st.Bookings[0]["makeupArtistId"] = f.ids["reception"]
		st.Bookings[0]["assistantIds"] = []any{}
		st.Bookings = st.Bookings[:1]
	})
	must(err)
	var booking, member string
	must(f.store.db.QueryRow("SELECT booking_id,member_id FROM booking_staff").Scan(&booking, &member))
	eq(t, booking, "a")
	eq(t, member, f.ids["reception"])
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM booking_staff").Scan(&count))
	eq(t, count, 1)
}
