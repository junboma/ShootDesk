package main

import (
	"database/sql"
	"io"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var amapCredential = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,128}$`)
var mapRequests = make(chan struct{}, 4)

func (a *App) mapSecret() string {
	var value string
	err := a.Store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='amap'").Scan(&value)
	if err != sql.ErrNoRows {
		must(err)
	}
	return value
}

func (a *App) mapConfigured(st State) bool {
	return s(st.Settings, "amapKey") != "" && a.mapSecret() != ""
}

func (a *App) saveMapSecret(u User, tx *sql.Tx, b M) {
	if _, ok := b["amapSecurityCode"]; !ok && !yes(b, "clearMapSecurityCode") {
		return
	}
	requireAdmin(u)
	code := textField(b, "amapSecurityCode", 128)
	if yes(b, "clearMapSecurityCode") {
		_, err := tx.Exec("DELETE FROM app_integration_secrets WHERE name='amap'")
		must(err)
	} else if code != "" {
		if !amapCredential.MatchString(code) {
			fail(400, "高德安全密钥格式不正确")
		}
		_, err := tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('amap',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", code)
		must(err)
	}
}

func (a *App) mapsEndpoint(w http.ResponseWriter, r *http.Request, st State, u User, route string) {
	if r.Method != "GET" {
		fail(405, "地图接口仅支持读取")
	}
	if route == "/api/maps/config" {
		send(w, 200, M{"configured": a.mapConfigured(st), "key": s(st.Settings, "amapKey"), "city": s(st.Settings, "amapCity"), "searchConfigured": a.weatherKey() != ""})
		return
	}
	if route == "/api/maps/search" {
		a.mapSearch(w, r)
		return
	}
	if route == "/api/maps/picker" {
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// Third-party map scripts run only in this dedicated document.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://webapi.amap.com https://*.amap.com 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://*.amap.com https://*.autonavi.com; connect-src 'self' https://*.amap.com https://*.autonavi.com; worker-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'self'; form-action 'self'")
		a.serveAsset(w, r, filepath.Join(a.WWW, "map-picker.html"))
		return
	}
	path := strings.TrimPrefix(route, "/api/maps/_AMapService")
	// Only the SDK services used by the picker are available; never a general proxy.
	host := "restapi.amap.com"
	switch path {
	case "/v4/map/styles":
		host = "webapi.amap.com"
	case "/v3/place/text", "/v5/place/text", "/v3/geocode/regeo":
	default:
		fail(404, "地图接口不存在")
	}
	if !strings.HasPrefix(route, "/api/maps/_AMapService/") {
		fail(404, "地图接口不存在")
	}
	secret := a.mapSecret()
	if secret == "" || s(st.Settings, "amapKey") == "" {
		fail(400, "请先在设置中配置高德地图")
	}
	if len(r.URL.RawQuery) > 8192 {
		fail(400, "地图请求过长")
	}
	select {
	case mapRequests <- struct{}{}:
		defer func() { <-mapRequests }()
	default:
		fail(429, "地图请求较多，请稍后重试")
	}
	q := r.URL.Query()
	q.Set("key", s(st.Settings, "amapKey"))
	q.Set("jscode", secret)
	upstream := url.URL{Scheme: "https", Host: host, Path: path, RawQuery: q.Encode()}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstream.String(), nil)
	must(err)
	// Preserve only the page origin for the provider's domain whitelist check.
	if ref, err := url.Parse(r.Header.Get("Referer")); err == nil && (ref.Scheme == "http" || ref.Scheme == "https") && ref.Host != "" && ref.User == nil {
		req.Header.Set("Referer", ref.Scheme+"://"+ref.Host+"/")
	}
	client := a.MapHTTP
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req)
	if err != nil {
		fail(502, "无法连接高德地图，请检查 NAS 网络后重试")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		fail(502, "高德地图服务暂不可用")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 4*1024*1024+1))
	if err != nil || len(body) > 4*1024*1024 {
		fail(502, "地图响应异常，请稍后重试")
	}
	// Some provider errors echo request credentials. Do not relay those values.
	text := strings.ReplaceAll(string(body), secret, "[redacted]")
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.WriteHeader(200)
	_, _ = io.WriteString(w, text)
}

func locationPoint(v any) any {
	if v == nil {
		return nil
	}
	p := obj(v)
	lng, lok := p["lng"].(float64)
	lat, aok := p["lat"].(float64)
	if !lok || !aok || math.IsNaN(lng) || math.IsNaN(lat) || math.IsInf(lng, 0) || math.IsInf(lat, 0) || lng < -180 || lng > 180 || lat < -90 || lat > 90 {
		fail(400, "地图坐标不正确")
	}
	return M{"lng": lng, "lat": lat, "coordinateSystem": "GCJ-02", "address": textField(p, "address", 200), "name": textField(p, "name", 100)}
}
