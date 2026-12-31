package main

import "testing"

func TestMoveOneIncomeFlowDoesNotMoveOtherFlows(t *testing.T) {
	f := newFixture(t)
	a := incomeRequest("2026-12-23", "entry", "a", 12000, 0, nil)
	a["location"] = "海边"
	f.status(f.req("alice", "daily-income", "POST", a, nil), 200)
	b := incomeRequest("2026-12-23", "entry", "b", 0, 3000, f.snapshot().DailyIncome[0])
	b["location"] = "海边"
	f.status(f.req("alice", "daily-income", "POST", b, nil), 200)
	row := f.snapshot().DailyIncome[0]
	body := M{"action": "edit-event", "eventId": "a", "expectedUpdatedAt": row["updatedAt"], "location": "公园", "targetUpdatedAt": "", "wechatCents": 12000, "alipayCents": 0}
	f.status(f.req("bob", "daily-income/"+s(row, "id"), "POST", body, nil), 403)
	f.status(f.req("alice", "daily-income/"+s(row, "id"), "POST", body, nil), 200)
	st := f.snapshot()
	eq(t, len(st.DailyIncome), 2)
	eq(t, n(st.DailyIncome[0], "amountCents"), int64(3000))
	eq(t, n(st.DailyIncome[1], "amountCents"), int64(12000))
	eq(t, s(st.DailyIncome[1], "location"), "公园")
	eq(t, n(obj(arr(st.DailyIncome[0]["events"])[1]), "alipayCents"), int64(3000))
	restored := validateBackup(obj(clone[any](st)))
	eq(t, yes(obj(arr(restored.DailyIncome[0]["events"])[0]), "moved"), true)
}
