package main

import "testing"

func TestScheduleAuditWholeIntervalAndRest(t *testing.T) {
	for _, test := range []struct {
		name, start, end string
		code             int
	}{
		{"超出开放结束", "11:00", "13:00", 409}, {"早于开放开始", "08:30", "10:00", 409},
		{"跨休息间隔", "11:00", "14:30", 409}, {"完全在休息中", "12:15", "13:00", 409},
		{"精确边界", "09:00", "12:00", 200}, {"下午合法", "14:00", "15:00", 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			a := M{"mode": "dates", "overrides": []any{M{"date": "2026-12-23", "slots": []any{M{"start": "09:00", "end": "12:00"}, M{"start": "14:00", "end": "18:00"}}}}}
			f.status(f.req("alice", "members/"+f.ids["alice"], "PATCH", M{"availability": a}, nil), 200)
			f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T" + test.start, "end": "2026-12-23T" + test.end}), nil), test.code)
		})
	}
	f := newFixture(t)
	block := f.req("alice", "bookings", "POST", f.booking("alice", M{"kind": "block", "start": "2026-12-23T12:00", "end": "2026-12-23T14:00"}), nil)
	f.status(block, 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T11:00", "end": "2026-12-23T13:00"}), nil), 409)
	legal := f.req("alice", "bookings", "POST", f.booking("alice", nil), nil)
	f.status(legal, 200)
	f.status(f.req("alice", "bookings/"+s(legal.body, "id"), "PATCH", f.booking("alice", M{"start": "2026-12-23T11:00", "end": "2026-12-23T13:00"}), nil), 409)
	eq(t, s(f.snapshot().Bookings[1], "end"), "2026-12-23T12:00")
}
