package main

import "testing"

func TestDeliveryIndependentFromScheduleAndPayments(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"pricing": M{"mode": "custom", "unitPriceCents": 30000}, "deliveryStatus": "retouching"}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	route := "bookings/" + id
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"status": "completed"}), nil), 200)
	saved := f.snapshot().Bookings[0]
	eq(t, saved["deliveryStatus"], "retouching")
	eq(t, saved["status"], "completed")
	eq(t, bookingNet(f.snapshot(), id), int64(0))
	f.status(f.req("admin", "payments", "POST", M{"bookingId": id, "type": "receipt", "amountCents": 10000, "date": "2026-12-25"}, nil), 200)
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"status": "completed", "deliveryStatus": "delivered"}), nil), 200)
	eq(t, bookingNet(f.snapshot(), id), int64(10000))
	eq(t, f.snapshot().Bookings[0]["status"], "completed")
	eq(t, n(obj(f.snapshot().Bookings[0]["pricing"]), "totalCents"), int64(30000))
	// Existing API clients can omit the new field without clearing progress.
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"status": "cancelled"}), nil), 200)
	eq(t, f.snapshot().Bookings[0]["deliveryStatus"], "delivered")
	eq(t, bookingNet(f.snapshot(), id), int64(10000))
	visible := f.req("bob", "state", "GET", nil, nil)
	f.status(visible, 200)
	if _, exposed := obj(arr(visible.body["bookings"])[0])["deliveryStatus"]; exposed {
		t.Fatal("delivery progress exposed to unrelated photographer")
	}
	f.status(f.req("bob", route, "PATCH", f.booking("alice", M{"deliveryStatus": "selecting"}), nil), 403)
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"deliveryStatus": "invalid"}), nil), 400)
	eq(t, f.snapshot().Bookings[0]["deliveryStatus"], "delivered")
}

func TestDeliveryBackupAndOptionalDefaults(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	st := f.snapshot()
	eq(t, st.Bookings[0]["deliveryStatus"], "untracked")
	st.Bookings[0]["deliveryStatus"] = "ready"
	roundTrip := validateBackup(obj(clone[any](st)))
	eq(t, roundTrip.Bookings[0]["deliveryStatus"], "ready")
	delete(st.Bookings[0], "deliveryStatus")
	defaults := validateBackup(obj(clone[any](st)))
	eq(t, defaults.Bookings[0]["deliveryStatus"], "untracked")
}

func TestReactivatingCancelledOrBlockedBookingRechecksSchedule(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T10:00", "end": "2026-12-23T12:00"}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	f.status(f.req("alice", "bookings/"+id, "PATCH", f.booking("alice", M{"status": "cancelled"}), nil), 200)
	other := f.req("alice", "bookings", "POST", f.booking("alice", M{"title": "占用时段"}), nil)
	f.status(other, 200)
	// The cancelled booking has the same original time as the active booking.
	// Reactivation must not bypass the overlap check.
	f.status(f.req("alice", "bookings/"+id, "PATCH", f.booking("alice", M{"status": "confirmed"}), nil), 409)

	block := f.req("alice", "bookings", "POST", f.booking("alice", M{"title": "休息", "kind": "block", "start": "2026-12-23T20:00", "end": "2026-12-23T21:00"}), nil)
	f.status(block, 200)
	blockID := s(block.body, "id")
	f.status(f.req("alice", "bookings/"+blockID, "PATCH", f.booking("alice", M{"kind": "shoot", "start": "2026-12-23T20:00", "end": "2026-12-23T21:00"}), nil), 409)
}
