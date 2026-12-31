package main

import "testing"

func TestIncomePlaceManagement(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "income-places", "POST", M{"action": "create", "name": "海边", "color": "#aa7733"}, nil), 200)
	f.status(f.req("bob", "income-places", "POST", M{"action": "hide", "name": "海边"}, nil), 403)
	r := incomeRequest("2026-12-23", "entry", "place-managed", 12000, 0, nil)
	r["location"] = "海边"
	f.status(f.req("alice", "daily-income", "POST", r, nil), 200)
	f.status(f.req("admin", "income-places", "POST", M{"action": "update", "name": "海边", "target": "码头", "color": "#336699"}, nil), 200)
	eq(t, s(f.snapshot().DailyIncome[0], "location"), "码头")
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(12000))
	f.status(f.req("admin", "income-places", "POST", M{"action": "hide", "name": "码头"}, nil), 200)
	eq(t, yes(obj(obj(f.snapshot().Settings["incomePlaces"])["码头"]), "archived"), true)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(obj(obj(restored.Settings["incomePlaces"])["码头"]), "color"), "#336699")
	f.status(f.req("admin", "income-places", "POST", M{"action": "restore", "name": "码头"}, nil), 200)
	eq(t, yes(obj(obj(f.snapshot().Settings["incomePlaces"])["码头"]), "archived"), false)
}
