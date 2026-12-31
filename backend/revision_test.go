package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestRevisionPollDoesNotReadBusinessCollections(t *testing.T) {
	f := newFixture(t)
	before := f.snapshot().Revision
	_, err := f.store.db.Exec("DROP TABLE booking_staff")
	must(err)
	_, err = f.store.db.Exec("DROP TABLE bookings")
	must(err)
	poll := func(user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", prefix+"/api/revision", nil)
		if user != "" {
			req.Header.Set("X-Trim-Userid", user)
			req.Header.Set("X-Trim-Username", user)
		}
		w := httptest.NewRecorder()
		f.app.private().ServeHTTP(w, req)
		return w
	}
	eq(t, poll("").Code, 401)
	r := poll("alice")
	eq(t, r.Code, 200)
	var body M
	must(json.Unmarshal(r.Body.Bytes(), &body))
	eq(t, int(n(body, "revision")), before)
	if len(body) != 1 {
		t.Fatal("poll leaked private state")
	}
	_, err = f.store.db.Exec(`UPDATE members SET payload=json_set(payload,'$.active',json('false')) WHERE id=?`, f.ids["alice"])
	must(err)
	eq(t, poll("alice").Code, 403)
}

func TestIndependentToolsDoNotReadBusinessCollections(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.db.Exec("DROP TABLE booking_staff")
	must(err)
	_, err = f.store.db.Exec("DROP TABLE bookings")
	must(err)
	request := func(route, user string) int {
		r := httptest.NewRequest("GET", prefix+"/api/"+route, nil)
		if user != "" {
			r.Header.Set("X-Trim-Userid", user)
			r.Header.Set("X-Trim-Username", user)
			if user == "admin" {
				r.Header.Set("X-Trim-Isadmin", "true")
			}
		}
		w := httptest.NewRecorder()
		f.app.private().ServeHTTP(w, r)
		return w.Code
	}
	for _, route := range []string{"weather/config", "notifications/jobs"} {
		eq(t, request(route, ""), 401)
		eq(t, request(route, "admin"), 200)
	}
	eq(t, request("notifications/jobs", "alice"), 403)
	eq(t, request("weather/config", "alice"), 200)
	_, err = f.store.db.Exec(`UPDATE members SET payload=json_set(payload,'$.active',json('false')) WHERE id=?`, f.ids["alice"])
	must(err)
	eq(t, request("weather/config", "alice"), 403)
}
