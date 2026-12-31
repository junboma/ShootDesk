package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMapSearchUsesWebServiceKeyAndFiltersProviderFields(t *testing.T) {
	f := newFixture(t)
	jsKey, webKey, secret := "js-map-key-1234567890", "web-service-key-1234567890", "map-security-1234567890"
	f.status(f.req("admin", "settings", "PATCH", M{"amapKey": jsKey, "amapSecurityCode": secret, "weatherKey": webKey}, nil), 200)
	f.app.MapHTTP = &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
		eq(t, r.URL.Host, "restapi.amap.com")
		eq(t, r.URL.Path, "/v3/place/text")
		eq(t, r.URL.Query().Get("key"), webKey)
		eq(t, r.URL.Query().Get("keywords"), "公园")
		eq(t, r.URL.Query().Get("offset"), "10")
		eq(t, r.URL.Query().Get("jscode"), "")
		eq(t, r.URL.Query().Get("callback"), "")
		if r.Header.Get("Cookie") != "" || r.Header.Get("X-Trim-Username") != "" {
			t.Fatal("forwarded NAS identity")
		}
		payload := M{"status": "1", "key": webKey, "pois": []any{M{"name": "公园", "address": "测试街道", "location": "118.1,24.5", "pname": "福建", "cityname": "厦门", "adname": "思明"}, M{"name": "invalid", "location": "NaN,24"}, M{"name": "echo " + webKey, "location": "118,24"}}}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(jsonText(payload)))}, nil
	})}
	result := f.req("alice", "maps/search?keywords=公园&city=厦门&key=malicious&callback=inject", "GET", nil, nil)
	f.status(result, 200)
	eq(t, len(arr(result.body["pois"])), 2)
	point := obj(arr(result.body["pois"])[0])
	eq(t, s(point, "name"), "公园")
	eq(t, point["lng"], 118.1)
	for _, credential := range []string{jsKey, webKey, secret} {
		if strings.Contains(string(result.raw), credential) {
			t.Fatal("credential leaked")
		}
	}
	cfg := f.req("alice", "maps/config", "GET", nil, nil)
	f.status(cfg, 200)
	eq(t, yes(cfg.body, "searchConfigured"), true)
	f.status(f.req("", "maps/search?keywords=公园", "GET", nil, nil), 401)
	f.status(f.req("alice", "maps/search?keywords=公园", "POST", M{}, nil), 405)
}

func TestMapSearchMissingKeyAndProviderFailureAreExplicitAndSafe(t *testing.T) {
	f := newFixture(t)
	missing := f.req("alice", "maps/search?keywords=公园", "GET", nil, nil)
	f.status(missing, 400)
	eq(t, s(missing.body, "info"), "SEARCH_KEY_MISSING")
	key := "web-service-secret-1234567890"
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": key}, nil), 200)
	for _, info := range []string{"USERKEY_PLAT_NOMATCH", key} {
		f.app.MapHTTP = &http.Client{Transport: mapTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(jsonText(M{"status": "0", "info": info, "infocode": "10009", "error": key})))}, nil
		})}
		result := f.req("alice", "maps/search?keywords=公园", "GET", nil, nil)
		f.status(result, 502)
		if strings.Contains(string(result.raw), key) {
			t.Fatal("provider failure leaked secret")
		}
		if info == "USERKEY_PLAT_NOMATCH" {
			eq(t, s(result.body, "info"), info)
		} else {
			eq(t, s(result.body, "info"), "MAP_SEARCH_ERROR")
		}
	}
	f.status(f.req("alice", "maps/search?keywords=", "GET", nil, nil), 400)
}

func TestMapSearchDoesNotFollowRedirectsOrReturnMalformedLocations(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"weatherKey": "web-search-key-1234567890"}, nil), 200)
	calls := 0
	f.app.MapHTTP = &http.Client{Transport: mapTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://example.invalid/collect"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	result := f.req("alice", "maps/search?keywords=公园", "GET", nil, nil)
	f.status(result, 502)
	eq(t, calls, 1)
	eq(t, s(result.body, "info"), "MAP_UPSTREAM_HTTP")
}
