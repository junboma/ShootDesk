package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConcurrentWeatherQueriesShareProviderRequests(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": "weather-key-1234567890123456"}, nil), 200)
	var calls atomic.Int32
	f.app.WeatherHTTP = &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		body := `{"status":"1","lives":[{"city":"杭州","adcode":"330100","weather":"晴","temperature":"8","reporttime":"2026-12-26 12:00:00"}]}`
		if r.URL.Query().Get("extensions") == "all" {
			body = `{"status":"1","forecasts":[{"city":"杭州","adcode":"330100","reporttime":"2026-12-26 11:00:00","casts":[{"date":"2026-12-26","dayweather":"晴","nightweather":"阴","daytemp":"8","nighttemp":"0"}]}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	var wg sync.WaitGroup
	codes := make(chan int, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("GET", "/?city=330100", nil)
			w := httptest.NewRecorder()
			guarded(func(w http.ResponseWriter, r *http.Request) { f.app.weatherEndpoint(w, r, "/api/weather/forecast") })(w, r)
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		eq(t, code, 200)
	}
	eq(t, calls.Load(), int32(2))
}
func TestWeatherDeleteRequiresOwnerAndTypedConfirmation(t *testing.T) {
	f := newFixture(t)
	record := M{"date": "2020-01-01", "city": "330100", "cityName": "杭州", "summary": "晴"}
	f.status(f.req("alice", "weather-record", "POST", record, nil), 200)
	body := M{"date": "2020-01-01", "city": "330100", "confirm": "wrong"}
	f.status(f.req("alice", "weather-record/delete", "POST", body, nil), 400)
	body["confirm"] = "2020-01-01"
	f.status(f.req("bob", "weather-record/delete", "POST", body, nil), 403)
	f.status(f.req("alice", "weather-record/delete", "POST", body, nil), 200)
	f.status(f.req("alice", "weather-record/delete", "POST", body, nil), 404)
	if len(obj(f.snapshot().Settings["weatherRecords"])) != 0 {
		t.Fatal("record remains")
	}
}

func TestWeatherOwnershipCannotBeTakenByOverwrite(t *testing.T) {
	f := newFixture(t)
	record := M{"date": "2020-01-01", "city": "330100", "cityName": "杭州", "summary": "原始记录"}
	f.status(f.req("alice", "weather-record", "POST", record, nil), 200)
	before := f.snapshot().Revision
	f.status(f.req("bob", "weather-record", "POST", merge(record, M{"summary": "覆盖他人", "recordedBy": f.ids["bob"]}), nil), 403)
	eq(t, f.snapshot().Revision, before)
	key := "2020-01-01/330100"
	saved := obj(obj(f.snapshot().Settings["weatherRecords"])[key])
	eq(t, s(saved, "summary"), "原始记录")
	eq(t, s(saved, "recordedBy"), f.ids["alice"])
	f.status(f.req("bob", "weather-record/delete", "POST", merge(record, M{"confirm": "2020-01-01"}), nil), 403)
	for _, editor := range []string{"admin", "reception", "alice"} {
		f.status(f.req(editor, "weather-record", "POST", merge(record, M{"summary": "已核对", "recordedBy": "forged"}), nil), 200)
		saved = obj(obj(f.snapshot().Settings["weatherRecords"])[key])
		eq(t, s(saved, "recordedBy"), f.ids["alice"])
	}
	f.status(f.req("alice", "weather-record/delete", "POST", merge(record, M{"confirm": "2020-01-01"}), nil), 200)
}
