package main

import "testing"

func TestIncomeLocationCollisionResolution(t *testing.T) {
	for _, mode := range []string{"sum", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			first := incomeRequest("2026-12-23", "total", "first", 12000, 0, nil)
			f.status(f.req("alice", "daily-income", "POST", first, nil), 200)
			second := incomeRequest("2026-12-23", "total", "second", 0, 8000, nil)
			second["location"] = "海边"
			f.status(f.req("alice", "daily-income", "POST", second, nil), 200)
			source, target := f.snapshot().DailyIncome[0], f.snapshot().DailyIncome[1]
			payload := M{"action": "set-location", "location": "海边", "resolution": mode, "expectedUpdatedAt": source["updatedAt"], "targetId": target["id"], "targetUpdatedAt": target["updatedAt"]}
			route := "daily-income/" + s(source, "id")
			f.status(f.req("alice", route, "POST", payload, nil), 409)
			payload["confirmed"] = true
			f.status(f.req("bob", route, "POST", payload, nil), 403)
			payload["targetUpdatedAt"] = "stale"
			f.status(f.req("alice", route, "POST", payload, nil), 409)
			eq(t, n(f.snapshot().DailyIncome[0], "amountCents"), int64(12000))
			payload["targetUpdatedAt"] = target["updatedAt"]
			f.status(f.req("alice", route, "POST", payload, nil), 200)
			st := f.snapshot()
			eq(t, n(st.DailyIncome[0], "amountCents"), int64(0))
			want := int64(8000)
			if mode == "sum" {
				want = 20000
			}
			eq(t, n(st.DailyIncome[1], "amountCents"), want)
			eq(t, len(arr(st.DailyIncome[0]["events"])), 2)
			eq(t, len(arr(st.DailyIncome[1]["events"])), 2)
			restored := validateBackup(obj(clone[any](st)))
			eq(t, n(restored.DailyIncome[1], "amountCents"), want)
			if s(obj(arr(restored.DailyIncome[0]["events"])[1]), "notes") == "" {
				t.Fatal("missing resolution history")
			}
			f.status(f.req("alice", route, "POST", payload, nil), 409)
		})
	}
}
