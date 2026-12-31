package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type mapTransport func(*http.Request) (*http.Response, error)

func (f mapTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMapConfigurationSecretsAndProxy(t *testing.T) {
	f := newFixture(t)
	key, secret := "map-key-1234567890123456", "map-secret-1234567890123456"
	f.status(f.req("", "maps/config", "GET", nil, nil), 401)
	f.status(f.req("alice", "settings", "PATCH", M{"amapKey": key, "amapSecurityCode": secret}, nil), 403)
	f.status(f.req("admin", "settings", "PATCH", M{"amapKey": key, "amapSecurityCode": secret, "amapCity": "杭州"}, nil), 200)
	state := f.req("alice", "state", "GET", nil, nil)
	f.status(state, 200)
	eq(t, state.body["mapConfigured"], true)
	if strings.Contains(string(state.raw), secret) || strings.Contains(jsonText(f.app.Images.backup(f.snapshot())), secret) {
		t.Fatal("map secret exposed")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"amapSecurityCode": "", "amapCity": "上海"}, nil), 200)
	eq(t, f.app.mapSecret(), secret)
	eq(t, s(obj(f.req("admin", "state", "GET", nil, nil).body["settings"]), "amapKey"), key)
	f.status(f.req("admin", "settings", "PATCH", M{"amapKey": "", "amapSecurityCode": "", "amapCity": "上海"}, nil), 200)
	eq(t, s(f.snapshot().Settings, "amapKey"), key)
	eq(t, f.app.mapSecret(), secret)
	f.status(f.req("admin", "settings", "PATCH", M{"amapSecurityCode": "short", "amapCity": "北京"}, nil), 400)
	eq(t, s(f.snapshot().Settings, "amapCity"), "上海")
	f.app.MapHTTP = &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
		eq(t, r.URL.Scheme, "https")
		eq(t, r.URL.Host, "restapi.amap.com")
		eq(t, r.URL.Path, "/v3/place/text")
		eq(t, r.URL.Query().Get("key"), key)
		eq(t, r.URL.Query().Get("jscode"), secret)
		eq(t, r.URL.Query().Get("keywords"), "公园")
		if r.Header.Get("Cookie") != "" || r.Header.Get("X-Trim-Username") != "" {
			t.Error("forwarded application identity")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"status":"1","echo":"` + secret + `"}`))}, nil
	})}
	r := f.req("alice", "maps/_AMapService/v3/place/text?keywords=公园&key=wrong&jscode=wrong", "GET", nil, nil)
	f.status(r, 200)
	if strings.Contains(string(r.raw), secret) {
		t.Fatal("provider echoed secret")
	}
	f.status(f.req("alice", "maps/_AMapService/v3/ip", "GET", nil, nil), 404)
	f.status(f.req("alice", "maps/_AMapService/v3/place/text", "POST", M{}, nil), 405)
	f.status(f.at(f.server.URL+"/not-an-app"+"/api/maps/config", "admin", "GET", nil, nil), 404)
	f.status(f.req("admin", "settings", "PATCH", M{"clearMapSecurityCode": true}, nil), 200)
	eq(t, f.app.mapConfigured(f.snapshot()), false)
	f.status(f.req("alice", "maps/_AMapService/v3/place/text", "GET", nil, nil), 400)
}

func TestMapCoordinatesPermissionsAndConfirmation(t *testing.T) {
	f := newFixture(t)
	p := M{"lng": 120.15, "lat": 30.25, "name": "湖边", "address": "杭州", "coordinateSystem": "WGS84"}
	b := f.req("alice", "bookings", "POST", f.booking("alice", M{"locationPoint": p}), nil)
	f.status(b, 200)
	id := s(b.body, "id")
	saved := item(f.snapshot().Bookings, id)
	eq(t, s(saved, "status"), "confirmed")
	eq(t, s(obj(saved["locationPoint"]), "coordinateSystem"), "GCJ-02")
	visible := f.req("bob", "state", "GET", nil, nil)
	for _, raw := range arr(visible.body["bookings"]) {
		if obj(raw)["locationPoint"] != nil {
			t.Fatal("other photographer can see private map position")
		}
	}
	changed := merge(saved, M{"locationPoint": merge(p, M{"lng": 120.16})})
	f.status(f.req("admin", "bookings/"+id, "PATCH", changed, nil), 200)
	eq(t, s(item(f.snapshot().Bookings, id), "status"), "pending")
	f.status(f.req("admin", "bookings/"+id, "PATCH", merge(changed, M{"locationPoint": M{"lng": 181, "lat": 30}}), nil), 400)
	f.status(f.req("admin", "bookings/"+id, "PATCH", merge(changed, M{"locationPoint": nil}), nil), 200)
	eq(t, item(f.snapshot().Bookings, id)["locationPoint"], nil)
}
