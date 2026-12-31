package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// POI text search uses a server-side Web Service key, independently of the
// browser JS key used for drawing the map. Only fixed parameters/endpoints
// are sent upstream; no NAS cookies, user headers or credentials are returned.
func (a *App) mapSearch(w http.ResponseWriter, r *http.Request) {
	keyword := txt(r.URL.Query().Get("keywords"), 120, true)
	city := txt(r.URL.Query().Get("city"), 60, false)
	key := a.weatherKey()
	if key == "" {
		send(w, 400, M{"info": "SEARCH_KEY_MISSING", "error": "请管理员先配置高德Web服务Key（天气与地点搜索）"})
		return
	}
	select {
	case mapRequests <- struct{}{}:
		defer func() { <-mapRequests }()
	default:
		fail(429, "地图查询较多，请稍后重试")
	}
	query := url.Values{"key": {key}, "keywords": {keyword}, "offset": {"10"}, "page": {"1"}, "extensions": {"base"}, "output": {"JSON"}}
	if city != "" && city != "全国" {
		query.Set("city", city)
		query.Set("citylimit", "false")
	}
	target := url.URL{Scheme: "https", Host: "restapi.amap.com", Path: "/v3/place/text", RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
	must(err)
	client := &http.Client{Timeout: 10 * time.Second}
	if a.MapHTTP != nil {
		*client = *a.MapHTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		send(w, 502, M{"info": "MAP_NETWORK_ERROR", "error": "NAS无法连接高德地点搜索服务"})
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		send(w, 502, M{"info": "MAP_UPSTREAM_HTTP", "error": "高德地点搜索服务暂不可用"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024+1))
	var data M
	if err != nil || len(body) > 1024*1024 || json.Unmarshal(body, &data) != nil {
		send(w, 502, M{"info": "MAP_INVALID_RESPONSE", "error": "高德地点搜索响应无效"})
		return
	}
	if s(data, "status") != "1" {
		// Do not relay provider messages which may echo request credentials.
		info, code := s(data, "info"), s(data, "infocode")
		if !match(`^[A-Z_]{3,64}$`, info) || strings.Contains(info, key) {
			info = "MAP_SEARCH_ERROR"
		}
		if !match(`^[0-9]{5}$`, code) {
			code = ""
		}
		send(w, 502, M{"info": info, "infocode": code, "error": "高德未完成地点搜索"})
		return
	}
	pois := []M{}
	for _, raw := range arr(data["pois"]) {
		p := obj(raw)
		parts := strings.Split(s(p, "location"), ",")
		if len(parts) != 2 {
			continue
		}
		lng, e1 := strconv.ParseFloat(parts[0], 64)
		lat, e2 := strconv.ParseFloat(parts[1], 64)
		if e1 != nil || e2 != nil || math.IsNaN(lng) || math.IsNaN(lat) || math.IsInf(lng, 0) || math.IsInf(lat, 0) || math.Abs(lng) > 180 || math.Abs(lat) > 90 {
			continue
		}
		name, address := s(p, "name"), strings.Join([]string{s(p, "pname"), s(p, "cityname"), s(p, "adname"), s(p, "address")}, "")
		if len([]rune(name)) > 200 || len([]rune(address)) > 600 {
			continue
		}
		pois = append(pois, M{"name": strings.ReplaceAll(name, key, "[redacted]"), "address": strings.ReplaceAll(address, key, "[redacted]"), "lng": lng, "lat": lat})
		if len(pois) == 10 {
			break
		}
	}
	send(w, 200, M{"pois": pois})
}
