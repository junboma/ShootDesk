package main

import "testing"

func TestCostTypeManagementKeepsAmountsAndSettlement(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"costs": []any{M{"category": "场地费", "amountCents": 12000, "status": "paid", "payee": "场地方", "notes": "两小时"}, M{"category": "门票", "amountCents": 3000, "status": "unpaid"}}}), nil)
	f.status(created, 200)
	change := func(who, action, name, target, color string) response {
		return f.req(who, "cost-types", "POST", M{"action": action, "name": name, "target": target, "color": color}, nil)
	}
	f.status(change("alice", "update", "场地费", "场租", "#123456"), 403)
	f.status(change("admin", "update", "场地费", "场租", "#123456"), 200)
	f.status(change("admin", "merge", "门票", "场租", ""), 200)
	b := f.snapshot().Bookings[0]
	total, paid := bookingCosts(b)
	eq(t, total, int64(15000))
	eq(t, paid, int64(12000))
	eq(t, len(arr(b["costs"])), 2)
	eq(t, s(obj(arr(b["costs"])[0]), "payee"), "场地方")
	eq(t, s(obj(arr(b["costs"])[0]), "notes"), "两小时")
	f.status(change("admin", "delete", "场租", "", ""), 200)
	eq(t, yes(obj(costTypeCatalog(f.snapshot())["场租"]), "archived"), true)
	eq(t, s(obj(arr(f.snapshot().Bookings[0]["costs"])[0]), "category"), "场租")
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(obj(costTypeCatalog(restored)["场租"]), "color"), "#123456")
	eq(t, yes(obj(costTypeCatalog(restored)["场租"]), "archived"), true)
	f.status(change("admin", "restore", "场租", "", ""), 200)
	eq(t, yes(obj(costTypeCatalog(f.snapshot())["场租"]), "archived"), false)
	f.status(change("alice", "create", "保险费", "", "#654321"), 200)
	f.status(change("admin", "create", "场租", "", "#111111"), 409)
	f.status(change("admin", "update", "场租", "场租", "red"), 400)
	total, paid = bookingCosts(f.snapshot().Bookings[0])
	eq(t, total, int64(15000))
	eq(t, paid, int64(12000))
}
