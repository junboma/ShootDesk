package main

import "testing"

func TestEntryAfterTotalRequiresExplicitMerge(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "daily-income", "POST", incomeRequest("2026-12-23", "total", "total", 12000, 0, nil), nil), 200)
	r := f.snapshot().DailyIncome[0]
	entry := incomeRequest("2026-12-23", "entry", "entry", 0, 3000, r)
	delete(entry, "totalEntryChoice")
	f.status(f.req("alice", "daily-income", "POST", entry, nil), 409)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(12000))
	eq(t, len(arr(f.snapshot().DailyIncome[0]["events"])), 1)
	entry["totalEntryChoice"] = "discard"
	f.status(f.req("alice", "daily-income", "POST", entry, nil), 409)
	entry["totalEntryChoice"] = "merge"
	f.status(f.req("alice", "daily-income", "POST", entry, nil), 200)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(15000))
}
