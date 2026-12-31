package main

import "testing"

func TestBookingQuickReceiptAtomicAndNoDuplicate(t *testing.T) {
	f := newFixture(t)
	create := f.booking("alice", M{"pricing": M{"mode": "custom", "unitPriceCents": 100000}, "quickReceipt": M{"mode": "partial", "amountCents": 20000, "date": "2026-12-23"}})
	denied := f.req("alice", "bookings", "POST", create, nil)
	f.status(denied, 403)
	eq(t, len(f.snapshot().Bookings), 0)
	eq(t, len(f.snapshot().Payments), 0)
	created := f.req("admin", "bookings", "POST", create, nil)
	f.status(created, 200)
	id := s(created.body, "id")
	eq(t, bookingNet(f.snapshot(), id), int64(20000))
	patch := f.booking("alice", M{"pricing": M{"mode": "custom", "unitPriceCents": 100000}, "quickReceipt": M{"mode": "paid", "date": "2026-12-23"}})
	f.status(f.req("admin", "bookings/"+id, "PATCH", patch, nil), 200)
	eq(t, bookingNet(f.snapshot(), id), int64(100000))
	eq(t, len(f.snapshot().Payments), 2)
	f.status(f.req("admin", "bookings/"+id, "PATCH", patch, nil), 200)
	eq(t, len(f.snapshot().Payments), 2)
	bad := f.booking("alice", M{"title": "不应保存", "pricing": M{"mode": "custom", "unitPriceCents": 100000}, "quickReceipt": M{"mode": "partial", "amountCents": 100, "date": "2026-12-23"}})
	f.status(f.req("admin", "bookings/"+id, "PATCH", bad, nil), 400)
	eq(t, s(f.snapshot().Bookings[0], "title"), "人像拍摄")
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, bookingNet(restored, id), int64(100000))
}

func TestQuickReceiptRejectsUnpricedCancelledAndInvalid(t *testing.T) {
	for _, fields := range []M{
		{"pricing": M{"mode": "none"}, "quickReceipt": M{"mode": "paid", "date": "2026-12-23"}},
		{"pricing": M{"mode": "mutual"}, "quickReceipt": M{"mode": "paid", "date": "2026-12-23"}},
		{"status": "cancelled", "pricing": M{"mode": "custom", "unitPriceCents": 10000}, "quickReceipt": M{"mode": "paid", "date": "2026-12-23"}},
		{"pricing": M{"mode": "custom", "unitPriceCents": 10000}, "quickReceipt": M{"mode": "partial", "amountCents": 20000, "date": "2026-12-23"}},
		{"pricing": M{"mode": "custom", "unitPriceCents": 10000}, "quickReceipt": M{"mode": "paid", "date": "2199-01-01"}},
	} {
		f := newFixture(t)
		f.status(f.req("admin", "bookings", "POST", f.booking("alice", fields), nil), 400)
		eq(t, len(f.snapshot().Payments), 0)
		eq(t, len(f.snapshot().Bookings), 0)
	}
}
