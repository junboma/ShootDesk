package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWeatherSecretProviderCacheAndRecords(t *testing.T) {
	f := newFixture(t)
	key := "weather-key-1234567890123456"
	f.status(f.req("", "weather/config", "GET", nil, nil), 401)
	f.status(f.req("alice", "settings", "PATCH", M{"weatherKey": key}, nil), 403)
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": key}, nil), 200)
	f.status(f.req("alice", "weather/config", "GET", nil, nil), 200)
	eq(t, s(f.req("admin", "state", "GET", nil, nil).body, "weatherKey"), key)
	if strings.Contains(string(f.req("alice", "state", "GET", nil, nil).raw), key) || strings.Contains(jsonText(f.app.Images.backup(f.snapshot())), key) {
		t.Fatal("weather key exposed")
	}
	calls := 0
	f.app.WeatherHTTP = &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		eq(t, r.URL.Host, "restapi.amap.com")
		eq(t, r.URL.Query().Get("key"), key)
		if r.Header.Get("Cookie") != "" || r.Header.Get("X-Trim-Username") != "" {
			t.Fatal("identity forwarded")
		}
		body := `{"status":"1","lives":[{"city":"杭州","adcode":"330100","weather":"阴","temperature":"0","reporttime":"2026-12-26 12:00:00"}]}`
		if r.URL.Path == "/v3/config/district" {
			body = `{"status":"1","districts":[{"name":"杭州","adcode":"330100","level":"city"}]}`
		} else if r.URL.Query().Get("extensions") == "all" {
			body = `{"status":"1","forecasts":[{"city":"杭州","adcode":"330100","reporttime":"2026-12-26 11:00:00","casts":[{"date":"2026-12-26","dayweather":"晴","nightweather":"阴","daytemp":"8","nighttemp":"0"}]}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	f.status(f.req("alice", "weather/cities?q=杭州", "GET", nil, nil), 200)
	f.status(f.req("alice", "weather/forecast?city=https://evil.test", "GET", nil, nil), 400)
	f.status(f.req("alice", "weather/forecast?city=330100", "GET", nil, nil), 200)
	f.status(f.req("alice", "weather/forecast?city=330100", "GET", nil, nil), 200)
	eq(t, calls, 3)
	record := M{"date": "2020-01-01", "city": "330100", "cityName": "杭州", "summary": "晴，拍摄现场微风", "recordedAt": "forged", "recordedBy": "forged"}
	f.status(f.req("admin", "members", "POST", memberData("weather-assistant", "assistant"), nil), 200)
	f.status(f.req("weather-assistant", "weather-record", "POST", record, nil), 403)
	f.status(f.req("alice", "weather-record", "POST", record, nil), 200)
	saved := obj(obj(f.snapshot().Settings["weatherRecords"])["2020-01-01/330100"])
	eq(t, s(saved, "recordedBy"), f.ids["alice"])
	if s(saved, "recordedAt") == "forged" {
		t.Fatal("client forged timestamp")
	}
	future := time.Now().Add(48 * time.Hour).Format("2006-01-02")
	f.status(f.req("alice", "weather-record", "POST", merge(record, M{"date": future}), nil), 400)
	f.status(f.req("alice", "weather-record", "POST", merge(record, M{"summary": ""}), nil), 400)
	f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "上海"}, nil), 200)
	eq(t, s(obj(obj(f.snapshot().Settings["weatherRecords"])["2020-01-01/330100"]), "summary"), "晴，拍摄现场微风")
	f.status(f.req("admin", "settings", "PATCH", M{"clearWeatherKey": true}, nil), 200)
	f.status(f.req("alice", "weather/forecast?city=330100", "GET", nil, nil), 400)
}

func TestWeatherKeyVisibleOnlyToAdministratorAndBlankSavePreserves(t *testing.T) {
	f := newFixture(t)
	key := "weather-saved-key-1234567890"
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": key}, nil), 200)
	for _, user := range []string{"alice", "reception"} {
		r := f.req(user, "state", "GET", nil, nil)
		f.status(r, 200)
		if _, present := r.body["weatherKey"]; present || strings.Contains(string(r.raw), key) {
			t.Fatal("non-admin received weather key")
		}
	}
	for _, user := range []string{"admin", "alice", "reception"} {
		r := f.req(user, "weather/config", "GET", nil, nil)
		f.status(r, 200)
		if strings.Contains(string(r.raw), key) {
			t.Fatal("public weather configuration returned key")
		}
	}
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": ""}, nil), 200)
	eq(t, s(f.req("admin", "state", "GET", nil, nil).body, "weatherKey"), key)
	if strings.Contains(string(f.req("admin", "backup", "GET", nil, nil).raw), key) {
		t.Fatal("key entered business backup")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"clearWeatherKey": true}, nil), 200)
	eq(t, s(f.req("admin", "state", "GET", nil, nil).body, "weatherKey"), "")
}

func TestWeatherProviderFailureAndAssets(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": "weather-key-1234567890123456"}, nil), 200)
	f.app.WeatherHTTP = &http.Client{Transport: mapTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"0","info":"secret echoed"}`)), Header: http.Header{}}, nil
	})}
	r := f.req("alice", "weather/forecast?city=330100", "GET", nil, nil)
	f.status(r, 502)
	if strings.Contains(string(r.raw), "secret echoed") {
		t.Fatal("provider error leaked")
	}
	for _, name := range []string{"lunar.js", "weather.js"} {
		f.status(f.at(f.server.URL+prefix+"/"+name, "alice", "GET", nil, nil), 200)
	}
}

func TestWeatherCredentialChangesDuringFetch(t *testing.T) {
	for _, disable := range []bool{false, true} {
		t.Run(map[bool]string{false: "rotation", true: "disabled"}[disable], func(t *testing.T) {
			f := newFixture(t)
			oldKey, newKey := "weather-old-key-123456", "weather-new-key-123456"
			f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": oldKey}, nil), 200)
			calls := 0
			f.app.WeatherHTTP = &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				expected := newKey
				if calls <= 2 {
					expected = oldKey
				}
				eq(t, r.URL.Query().Get("key"), expected)
				if calls == 1 {
					payload := M{"weatherKey": newKey}
					if disable {
						payload = M{"clearWeatherKey": true}
					}
					f.status(f.req("admin", "settings", "PATCH", payload, nil), 200)
				}
				body := `{"status":"1","lives":[{"city":"杭州","adcode":"330100","weather":"晴","temperature":"8","reporttime":"2026-12-26 12:00:00"}]}`
				if r.URL.Query().Get("extensions") == "all" {
					body = `{"status":"1","forecasts":[{"city":"杭州","adcode":"330100","reporttime":"2026-12-26 11:00:00","casts":[{"date":"2026-12-26","dayweather":"晴","nightweather":"阴","daytemp":"8","nighttemp":"0"}]}]}`
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
			})}
			f.status(f.req("alice", "weather/forecast?city=330100", "GET", nil, nil), 409)
			// Simulate an old in-flight response arriving after the clear operation.
			f.app.Weather.Lock()
			f.app.Weather.entries = map[string]weatherEntry{"330100": {at: time.Now(), data: M{"stale": true}, key: oldKey}}
			f.app.Weather.Unlock()
			want := 200
			if disable {
				want = 400
			}
			result := f.req("alice", "weather/forecast?city=330100", "GET", nil, nil)
			f.status(result, want)
			if yes(result.body, "stale") {
				t.Fatal("stale credential cache used")
			}
			if !disable {
				eq(t, calls, 4)
			} else {
				eq(t, calls, 2)
			}
		})
	}
}
