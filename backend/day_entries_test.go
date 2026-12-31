package main

import (
	"testing"
	"time"
)

func TestWeatherObservationArchivePersistsAndProtectsManual(t *testing.T) {
	f := newFixture(t)
	day := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	current := M{"reporttime": day + " 10:00:00", "city": "厦门", "weather": "晴", "temperature": "20"}
	history, err := f.store.archiveWeatherObservation("350200", current)
	must(err)
	if history[day+"/350200"] == nil {
		t.Fatal("missing archive")
	}
	eq(t, s(obj(f.snapshot().Settings["weatherRecords"])[day+"/350200"].(map[string]any), "recordedBy"), "weather-auto")
	f.status(f.req("alice", "weather-record", "POST", M{"date": day, "city": "350200", "cityName": "厦门", "summary": "手动现场记录"}, nil), 403)
	f.status(f.req("admin", "weather-record", "POST", M{"date": day, "city": "350200", "cityName": "厦门", "summary": "手动现场记录"}, nil), 200)
	history, err = f.store.archiveWeatherObservation("350200", current)
	must(err)
	eq(t, s(obj(history[day+"/350200"]), "summary"), "手动现场记录")
}
func TestEditIncomeEventOnlyChangesChosenFlowAndFinalBalance(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "daily-income", "POST", incomeRequest("2026-12-23", "entry", "one", 12000, 0, nil), nil), 200)
	f.status(f.req("alice", "daily-income", "POST", incomeRequest("2026-12-23", "entry", "two", 0, 3000, f.snapshot().DailyIncome[0]), nil), 200)
	row := f.snapshot().DailyIncome[0]
	payload := M{"action": "edit-event", "eventId": "one", "expectedUpdatedAt": row["updatedAt"], "wechatCents": 13000, "alipayCents": 0}
	route := "daily-income/" + s(row, "id")
	f.status(f.req("bob", route, "POST", payload, nil), 403)
	f.status(f.req("alice", route, "POST", payload, nil), 200)
	row = f.snapshot().DailyIncome[0]
	eq(t, n(row, "amountCents"), int64(16000))
	eq(t, n(obj(arr(row["events"])[1]), "alipayCents"), int64(3000))
	f.status(f.req("alice", route, "POST", payload, nil), 409)
}
