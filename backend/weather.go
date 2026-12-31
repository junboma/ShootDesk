package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var weatherCityCode = regexp.MustCompile(`^[0-9]{6}$`)
var weatherKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,128}$`)
var weatherRequests = make(chan struct{}, 4)

type weatherEntry struct {
	at   time.Time
	data M
	key  string
}
type weatherCache struct {
	sync.Mutex
	entries map[string]weatherEntry
	flights map[string]*weatherFlight
}
type weatherFlight struct {
	done    chan struct{}
	data    M
	failure any
}

func weatherSlot() {
	select {
	case weatherRequests <- struct{}{}:
	default:
		fail(429, "天气查询较多，请稍后重试")
	}
}

func (a *App) weatherKey() string {
	var key string
	err := a.Store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='weather'").Scan(&key)
	if err != sql.ErrNoRows {
		must(err)
	}
	return key
}

func (a *App) saveWeatherSecret(u User, tx *sql.Tx, b M) {
	if _, ok := b["weatherKey"]; !ok && !yes(b, "clearWeatherKey") {
		return
	}
	requireAdmin(u)
	key := textField(b, "weatherKey", 128)
	if yes(b, "clearWeatherKey") {
		_, err := tx.Exec("DELETE FROM app_integration_secrets WHERE name='weather'")
		must(err)
	} else if key != "" {
		if !weatherKeyPattern.MatchString(key) {
			fail(400, "请输入有效的高德 Web 服务 Key")
		}
		_, err := tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('weather',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", key)
		must(err)
	}
	a.Weather.Lock()
	a.Weather.entries = nil
	a.Weather.Unlock()
}

// Only fixed provider endpoints are reachable; credentials and upstream errors never leave the server.
func (a *App) weatherFetch(r *http.Request, path string, q url.Values, key string) M {
	if key == "" {
		fail(400, "请管理员先配置高德 Web 服务天气 Key")
	}
	q.Set("key", key)
	q.Set("output", "JSON")
	upstream := url.URL{Scheme: "https", Host: "restapi.amap.com", Path: path, RawQuery: q.Encode()}
	req, err := http.NewRequestWithContext(r.Context(), "GET", upstream.String(), nil)
	must(err)
	client := a.WeatherHTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req)
	if err != nil {
		fail(502, "天气查询失败，请检查 NAS 网络后重试")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 512*1024+1))
	if err != nil || len(body) > 512*1024 || res.StatusCode != 200 {
		fail(502, "天气服务暂不可用，请稍后重试")
	}
	var data M
	if json.Unmarshal(body, &data) != nil || s(data, "status") != "1" {
		fail(502, "高德天气服务返回错误，请检查 Key 类型、天气服务权限与额度")
	}
	return data
}

func weatherFields(raw any, keys ...string) M {
	value, ok := raw.(map[string]any)
	if !ok {
		fail(502, "天气数据格式异常")
	}
	out := M{}
	for _, key := range keys {
		v := s(value, key)
		if len(v) > 200 {
			fail(502, "天气数据格式异常")
		}
		out[key] = v
	}
	return out
}

func (a *App) weatherEndpoint(w http.ResponseWriter, r *http.Request, route string) {
	if r.Method != "GET" {
		fail(405, "天气接口仅支持读取")
	}
	if route == "/api/weather/config" {
		send(w, 200, M{"configured": a.weatherKey() != ""})
		return
	}
	if route != "/api/weather/cities" && route != "/api/weather/forecast" {
		fail(404, "天气接口不存在")
	}
	key := a.weatherKey()
	if key == "" {
		fail(400, "请管理员先配置高德 Web 服务天气 Key")
	}
	if route == "/api/weather/cities" {
		weatherSlot()
		defer func() { <-weatherRequests }()
		keyword := strings.TrimSpace(r.URL.Query().Get("q"))
		if keyword == "" || len([]rune(keyword)) > 40 {
			fail(400, "请填写城市或区县名称")
		}
		data := a.weatherFetch(r, "/v3/config/district", url.Values{"keywords": {keyword}, "subdistrict": {"0"}, "extensions": {"base"}}, key)
		items, _ := data["districts"].([]any)
		result := []M{}
		for _, raw := range items {
			value := weatherFields(raw, "name", "adcode", "level")
			if weatherCityCode.MatchString(s(value, "adcode")) && (s(value, "level") == "city" || s(value, "level") == "district") {
				result = append(result, value)
			}
			if len(result) == 20 {
				break
			}
		}
		send(w, 200, M{"cities": result})
		return
	}
	city := r.URL.Query().Get("city")
	if !weatherCityCode.MatchString(city) {
		fail(400, "请选择城市或区县")
	}
	a.Weather.Lock()
	entry, found := a.Weather.entries[city]
	if found && entry.key == key && time.Since(entry.at) < 10*time.Minute {
		a.Weather.Unlock()
		send(w, 200, entry.data)
		return
	}
	flightKey := city + "/" + key
	if flight := a.Weather.flights[flightKey]; flight != nil {
		a.Weather.Unlock()
		select {
		case <-r.Context().Done():
			fail(408, "天气查询已取消")
		case <-flight.done:
		}
		if flight.failure != nil {
			panic(flight.failure)
		}
		if a.weatherKey() != key {
			fail(409, "天气配置已更新，请重新查询")
		}
		send(w, 200, flight.data)
		return
	}
	flight := &weatherFlight{done: make(chan struct{})}
	if a.Weather.flights == nil {
		a.Weather.flights = map[string]*weatherFlight{}
	}
	a.Weather.flights[flightKey] = flight
	a.Weather.Unlock()
	defer func() {
		failure := recover()
		a.Weather.Lock()
		flight.failure = failure
		delete(a.Weather.flights, flightKey)
		close(flight.done)
		a.Weather.Unlock()
		if failure != nil {
			panic(failure)
		}
	}()
	weatherSlot()
	defer func() { <-weatherRequests }()
	live := a.weatherFetch(r, "/v3/weather/weatherInfo", url.Values{"city": {city}, "extensions": {"base"}}, key)
	forecast := a.weatherFetch(r, "/v3/weather/weatherInfo", url.Values{"city": {city}, "extensions": {"all"}}, key)
	lives, _ := live["lives"].([]any)
	forecasts, _ := forecast["forecasts"].([]any)
	if len(lives) == 0 || len(forecasts) == 0 {
		fail(404, "该地区暂未提供天气，请选择邻近城市")
	}
	current := weatherFields(lives[0], "city", "adcode", "weather", "temperature", "winddirection", "windpower", "humidity", "reporttime")
	f := weatherFields(forecasts[0], "city", "adcode", "reporttime")
	casts, _ := obj(forecasts[0])["casts"].([]any)
	days := []M{}
	for _, cast := range casts {
		days = append(days, weatherFields(cast, "date", "dayweather", "nightweather", "daytemp", "nighttemp", "daywind", "nightwind", "daypower", "nightpower"))
		if len(days) == 4 {
			break
		}
	}
	data := M{"current": current, "days": days, "reporttime": f["reporttime"], "fetchedAt": time.Now().UTC().Format(time.RFC3339), "provider": "高德天气"}
	if s(current, "adcode") != city || s(f, "adcode") != city || s(current, "weather") == "" || s(current, "temperature") == "" || s(current, "reporttime") == "" || len(days) == 0 {
		fail(502, "天气服务返回的数据不完整，请稍后重试")
	}
	if a.weatherKey() != key {
		fail(409, "天气配置已更新，请重新查询")
	}
	if history, err := a.Store.archiveWeatherObservation(city, current); err == nil {
		data["historyRecords"] = history
	}
	a.Weather.Lock()
	if len(a.Weather.entries) >= 32 {
		a.Weather.entries = nil
	}
	if a.Weather.entries == nil {
		a.Weather.entries = map[string]weatherEntry{}
	}
	a.Weather.entries[city] = weatherEntry{at: time.Now(), data: data, key: key}
	flight.data = data
	a.Weather.Unlock()
	send(w, 200, data)
}

func deleteWeatherRecord(st *State, u User, b M) {
	if !manages(u) && !userWorks(u, "photographer") {
		fail(403, "当前角色不能整理天气记录")
	}
	day := dateInput(b["date"])
	city := textField(b, "city", 6)
	if !weatherCityCode.MatchString(city) {
		fail(400, "城市编码无效")
	}
	if s(b, "confirm") != day {
		fail(400, "请输入日期以确认删除天气记录")
	}
	records := merge(obj(st.Settings["weatherRecords"]), M{})
	key := day + "/" + city
	if records[key] == nil {
		fail(404, "天气记录不存在")
	}
	if !manages(u) && s(obj(records[key]), "recordedBy") != memberID(u) {
		fail(403, "只能删除本人记录的天气，请管理员整理其他记录")
	}
	delete(records, key)
	st.Settings["weatherRecords"] = records
}

func weatherRecordInput(raw any) M {
	b := obj(raw)
	day := dateInput(b["date"])
	zone := time.FixedZone("CST", 8*3600)
	if day > time.Now().In(zone).Format("2006-01-02") {
		fail(400, "未来日期只能查看预报，不能记为当天实况")
	}
	city := textField(b, "city", 6)
	if !weatherCityCode.MatchString(city) {
		fail(400, "城市编码无效")
	}
	return M{"winddirection": textField(b, "winddirection", 40), "windpower": textField(b, "windpower", 40), "humidity": textField(b, "humidity", 8), "date": day, "city": city, "cityName": txt(b["cityName"], 60, true), "summary": txt(b["summary"], 500, true), "recordedAt": textField(b, "recordedAt", 40), "recordedBy": textField(b, "recordedBy", 64)}
}

func saveWeatherRecord(st *State, u User, b M) {
	if !manages(u) && !userWorks(u, "photographer") {
		fail(403, "当前角色不能记录天气")
	}
	record := weatherRecordInput(b)
	record["recordedAt"] = time.Now().UTC().Format(time.RFC3339)
	record["recordedBy"] = memberID(u)
	records := merge(obj(st.Settings["weatherRecords"]), M{})
	key := s(record, "date") + "/" + s(record, "city")
	if existing := obj(records[key]); records[key] != nil {
		if !manages(u) && s(existing, "recordedBy") != memberID(u) {
			fail(403, "只能编辑本人记录的天气，请管理员整理其他记录")
		}
		// Editing does not transfer ownership, including administrator corrections.
		if s(existing, "recordedBy") != "weather-auto" {
			record["recordedBy"] = existing["recordedBy"]
		}
	}
	if records[key] == nil && len(records) >= 3660 {
		fail(400, "天气记录已达上限，请先备份并整理记录")
	}
	records[key] = record
	st.Settings["weatherRecords"] = records
}
