package main

import "testing"

func TestCostsSettlementReportingAndPrivacy(t *testing.T) {
	f := newFixture(t)
	costs := []any{M{"category": "场地费", "amountCents": 10000, "status": "paid"}, M{"category": "化妆师", "amountCents": 20000}}
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"pricing": M{"mode": "custom", "unitPriceCents": 100000}, "costs": costs}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	route := "bookings/" + id
	stats := func() M {
		r := f.req("admin", "revenue?from=2026-12-23&to=2026-12-23", "GET", nil, nil)
		f.status(r, 200)
		return obj(r.body["total"])
	}
	total := stats()
	eq(t, n(total, "costCents"), int64(30000))
	eq(t, n(total, "paidCostCents"), int64(10000))
	eq(t, n(total, "unpaidCostCents"), int64(20000))
	eq(t, n(total, "estimatedProfitCents"), int64(70000))
	eq(t, n(total, "netCents"), int64(0))
	view := f.req("bob", "state", "GET", nil, nil)
	f.status(view, 200)
	if _, exposed := obj(arr(view.body["bookings"])[0])["costs"]; exposed {
		t.Fatal("costs exposed to another photographer")
	}
	f.status(f.req("bob", route, "PATCH", M{"costs": []any{}}, nil), 403)
	f.status(f.req("alice", route, "DELETE", M{}, nil), 409)
	f.status(f.req("admin", route, "PATCH", f.booking("bob", nil), nil), 409)
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"status": "cancelled"}), nil), 200)
	total = stats()
	eq(t, n(total, "costCents"), int64(30000))
	eq(t, n(total, "estimatedProfitCents"), int64(-30000))
	restored := validateBackup(obj(clone[any](f.snapshot())))
	cost, paid := bookingCosts(find(restored.Bookings, id))
	eq(t, cost, int64(30000))
	eq(t, paid, int64(10000))
	f.status(f.req("alice", route, "PATCH", M{"costs": []any{}}, nil), 200)
	eq(t, n(stats(), "costCents"), int64(0))
}

func TestCostsRejectInvalidAmountsAndBlockEntries(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "bookings", "POST", f.booking("alice", nil), nil)
	f.status(created, 200)
	route := "bookings/" + s(created.body, "id")
	for _, amount := range []any{0, -1, 1.5, 100000001, "100"} {
		f.status(f.req("alice", route, "PATCH", M{"costs": []any{M{"category": "门票", "amountCents": amount}}}, nil), 400)
	}
	f.status(f.req("alice", route, "PATCH", M{"costs": []any{M{"category": "自定义支出", "amountCents": 1, "status": "paid"}}}, nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"kind": "block", "start": "2026-12-24T10:00", "end": "2026-12-24T11:00", "costs": []any{M{"category": "门票", "amountCents": 100}}}), nil), 400)
}
