package main

import (
	"strings"
	"testing"
)

func incomeRequest(date, action, id string, wx, ali int64, previous M) M {
	return M{"totalEntryChoice": "merge", "date": date, "action": action, "requestId": id, "wechatCents": wx, "alipayCents": ali, "expectedUpdatedAt": s(previous, "updatedAt")}
}

func TestDailyIncomeEntriesTotalsIdempotenceAndScopes(t *testing.T) {
	f := newFixture(t)
	request := incomeRequest("2026-12-23", "entry", "entry1", 10001, 0, nil)
	created := f.req("alice", "daily-income", "POST", request, nil)
	f.status(created, 200)
	f.status(f.req("alice", "daily-income", "POST", request, nil), 200)
	eq(t, len(f.snapshot().DailyIncome), 1)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(10001))
	second := incomeRequest("2026-12-23", "entry", "entry2", 0, 20000, f.snapshot().DailyIncome[0])
	f.status(f.req("alice", "daily-income", "POST", second, nil), 200)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(30001))
	// A stale tab cannot overwrite another registration.
	request["requestId"] = "stale"
	f.status(f.req("alice", "daily-income", "POST", request, nil), 409)
	total := incomeRequest("2026-12-23", "total", "total1", 40000, 50000, f.snapshot().DailyIncome[0])
	f.status(f.req("alice", "daily-income", "POST", total, nil), 200)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(90000))
	third := incomeRequest("2026-12-23", "entry", "entry3", 5000, 0, f.snapshot().DailyIncome[0])
	f.status(f.req("alice", "daily-income", "POST", third, nil), 200)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(95000))
	eq(t, len(arr(f.snapshot().DailyIncome[0]["events"])), 4)
	eq(t, len(f.snapshot().Bookings), 0)
	eq(t, len(f.snapshot().Payments), 0)
	view := f.req("bob", "state", "GET", nil, nil)
	eq(t, len(arr(view.body["dailyIncome"])), 0)
	third["ownerId"] = f.ids["alice"]
	f.status(f.req("bob", "daily-income", "POST", third, nil), 403)
	for _, user := range []string{"alice", "admin", "reception"} {
		stats := f.req(user, "revenue?from=2026-12-01&to=2026-12-31", "GET", nil, nil)
		f.status(stats, 200)
		total := obj(stats.body["total"])
		eq(t, n(total, "netCents"), int64(95000))
		eq(t, n(total, "wechatCents"), int64(45000))
		eq(t, n(total, "alipayCents"), int64(50000))
		eq(t, n(total, "count"), int64(0))
	}
	stats := f.req("bob", "revenue?from=2026-12-01&to=2026-12-31", "GET", nil, nil)
	eq(t, n(obj(stats.body["total"]), "netCents"), int64(0))
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, n(restored.DailyIncome[0], "amountCents"), int64(95000))
	eq(t, len(arr(restored.DailyIncome[0]["events"])), 4)
}

func TestDailyIncomeValidationPermissionsAndClearing(t *testing.T) {
	f := newFixture(t)
	crew := f.req("admin", "members", "POST", memberData("makeup", "makeup"), nil)
	f.status(crew, 200)
	f.status(f.req("makeup", "daily-income", "POST", incomeRequest("2026-12-23", "entry", "crew", 100, 0, nil), nil), 403)
	for _, request := range []M{
		incomeRequest("2199-01-01", "entry", "future", 100, 0, nil),
		incomeRequest("2026-12-23", "entry", "zero", 0, 0, nil),
		incomeRequest("2026-12-23", "entry", "mixed", 100, 100, nil),
		incomeRequest("2026-12-23", "entry", "negative", -100, 0, nil),
		incomeRequest("2026-12-23", "total", "over", 100000000, 1, nil),
	} {
		f.status(f.req("alice", "daily-income", "POST", request, nil), 400)
	}
	eq(t, len(f.snapshot().DailyIncome), 0)
	f.status(f.req("admin", "daily-income", "POST", incomeRequest("2026-12-23", "total", "admin", 100, 200, nil), nil), 200)
	st := f.snapshot()
	eq(t, s(st.DailyIncome[0], "ownerId"), "administration")
	f.status(f.req("admin", "daily-income", "POST", incomeRequest("2026-12-23", "total", "clear", 0, 0, st.DailyIncome[0]), nil), 200)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(0))
	st = f.snapshot()
	duplicate := clone[M](st.DailyIncome[0])
	duplicate["id"] = "duplicate"
	st.DailyIncome = append(st.DailyIncome, duplicate)
	if catch(func() { validateBackup(obj(clone[any](st))) }) == nil {
		t.Fatal("duplicate day in backup must be rejected")
	}
}

func TestDailyIncomeMissingTableRejected(t *testing.T) {
	dir := t.TempDir()
	store, err := openStore(dir)
	must(err)
	_, err = store.db.Exec("DROP TABLE dailyIncome")
	must(err)
	must(store.db.Close())
	reopened, err := openStore(dir)
	if err == nil {
		reopened.db.Close()
		t.Fatal("missing table reset")
	}
	if !strings.Contains(err.Error(), "缺少打野收入表") {
		t.Fatal(err)
	}
}

func TestBookingPaymentMethodsAndCombinedRevenue(t *testing.T) {
	f := newFixture(t)
	b := f.req("admin", "bookings", "POST", f.booking("alice", M{"pricing": M{"mode": "custom", "unitPriceCents": 10000}, "quickReceipt": M{"mode": "partial", "amountCents": 4000, "date": "2026-12-23", "method": "wechat"}}), nil)
	f.status(b, 200)
	eq(t, s(f.snapshot().Payments[0], "method"), "wechat")
	for _, p := range []M{{"type": "receipt", "method": "alipay", "amountCents": 6000}, {"type": "refund", "method": "wechat", "amountCents": 1000}, {"type": "receipt", "amountCents": 100}} {
		p["bookingId"], p["date"] = b.body["id"], "2026-12-23"
		f.status(f.req("admin", "payments", "POST", p, nil), 200)
	}
	f.status(f.req("alice", "daily-income", "POST", incomeRequest("2026-12-23", "entry", "field", 0, 5000, nil), nil), 200)
	stats := f.req("admin", "revenue?from=2026-12-01&to=2026-12-31", "GET", nil, nil)
	total := obj(stats.body["total"])
	eq(t, n(total, "netCents"), int64(14100))
	eq(t, n(total, "wechatCents"), int64(3000))
	eq(t, n(total, "alipayCents"), int64(11000))
	eq(t, n(total, "unknownCents"), int64(100))
	eq(t, n(total, "count"), int64(1))
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(restored.Payments[1], "method"), "alipay")
	invalid := M{"bookingId": b.body["id"], "type": "receipt", "method": "bad", "amountCents": 1, "date": "2026-12-23"}
	f.status(f.req("admin", "payments", "POST", invalid, nil), 400)
}

func TestIncomeLocationsSeparateTotalsAndAssignment(t *testing.T) {
	f := newFixture(t)
	a := incomeRequest("2026-12-23", "entry", "place-a", 10000, 0, nil)
	a["location"] = "海边"
	f.status(f.req("alice", "daily-income", "POST", a, nil), 200)
	b := incomeRequest("2026-12-23", "entry", "place-b", 0, 20000, nil)
	b["location"] = "公园"
	f.status(f.req("alice", "daily-income", "POST", b, nil), 200)
	eq(t, len(f.snapshot().DailyIncome), 2)
	first, second := f.snapshot().DailyIncome[0], f.snapshot().DailyIncome[1]
	setTotal := incomeRequest("2026-12-23", "total", "total-a", 15000, 0, first)
	setTotal["location"] = "海边"
	f.status(f.req("alice", "daily-income", "POST", setTotal, nil), 200)
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(15000))
	eq(t, n(f.snapshot().DailyIncome[1], "amountCents"), int64(20000))
	// Reusing a saved request under a different place cannot duplicate income.
	a["location"] = "广场"
	f.status(f.req("alice", "daily-income", "POST", a, nil), 409)
	eq(t, len(f.snapshot().DailyIncome), 2)
	current := f.snapshot().DailyIncome[0]
	rename := M{"action": "set-location", "location": "公园", "expectedUpdatedAt": current["updatedAt"]}
	f.status(f.req("alice", "daily-income/"+s(current, "id"), "POST", rename, nil), 409)
	rename["location"] = "码头"
	f.status(f.req("bob", "daily-income/"+s(current, "id"), "POST", rename, nil), 403)
	f.status(f.req("alice", "daily-income/"+s(current, "id"), "POST", rename, nil), 200)
	eq(t, s(f.snapshot().DailyIncome[0], "location"), "码头")
	eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(15000))
	eq(t, len(arr(f.snapshot().DailyIncome[0]["events"])), 2)
	f.status(f.req("alice", "daily-income/"+s(current, "id"), "POST", rename, nil), 409)
	stats := f.req("admin", "revenue?from=2026-12-01&to=2026-12-31", "GET", nil, nil)
	eq(t, n(obj(stats.body["total"]), "dailyCents"), int64(35000))
	eq(t, n(obj(stats.body["total"]), "dailyDays"), int64(1))
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, len(restored.DailyIncome), 2)
	eq(t, s(restored.DailyIncome[1], "location"), s(second, "location"))
}

func TestUnsupportedIncomeDatabaseRejected(t *testing.T) {
	for _, version := range []string{"1", "2", "3"} {
		dir := t.TempDir()
		store, err := openStore(dir)
		must(err)
		_, err = store.db.Exec("PRAGMA user_version=" + version)
		must(err)
		must(store.db.Close())
		reopened, err := openStore(dir)
		if err == nil {
			reopened.db.Close()
			t.Fatal("unsupported schema accepted", version)
		}
	}
}
