package main

import "testing"

func TestAvailabilityMidnightBoundary(t *testing.T) {
	f := newFixture(t)
	route := "members/" + f.ids["alice"]
	a := M{"mode": "dates", "weekly": M{}, "overrides": []any{M{"date": "2026-12-23", "slots": []any{M{"start": "00:00", "end": "24:00"}}}}}
	f.status(f.req("alice", route, "PATCH", M{"availability": a}, nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T00:00", "end": "2026-12-23T06:00"}), nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T22:00", "end": "2026-12-23T23:59"}), nil), 200)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	slot := obj(slotsFor(obj(find(restored.Members, f.ids["alice"])["availability"]), "2026-12-23")[0])
	eq(t, s(slot, "end"), "24:00")
	for _, pair := range [][2]string{{"24:00", "24:00"}, {"00:00", "24:01"}, {"00:00", "25:00"}} {
		err := catch(func() { slotsInput([]any{M{"start": pair[0], "end": pair[1]}}) })
		if err == nil {
			t.Fatal("accepted invalid time", pair)
		}
	}
}
