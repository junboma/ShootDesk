package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// Records preserve the public JSON contract. SQLite stores each entity in its
// own table with indexed, generated columns for relationships and reporting.
const currentSchema = 5
const databaseApplicationID = 0x4c464c4f

type M = map[string]any
type State struct {
	StaffWorkflows    []M    `json:"staffWorkflows"`
	Application       string `json:"application"`
	DailyIncome       []M    `json:"dailyIncome"`
	Contracts         []M    `json:"contracts"`
	ContractTemplates []M    `json:"contractTemplates"`
	ContractExports   []M    `json:"contractExports"`
	Schema            int    `json:"schema"`
	Revision          int64  `json:"revision"`
	Members           []M    `json:"members"`
	Customers         []M    `json:"customers"`
	Bookings          []M    `json:"bookings"`
	Media             []M    `json:"media"`
	Packages          []M    `json:"packages"`
	Payments          []M    `json:"payments"`
	Settings          M      `json:"settings"`
}
type User struct {
	ActionSource string   `json:"-"`
	UID          string   `json:"uid"`
	Username     string   `json:"username"`
	Name         string   `json:"name"`
	MemberID     any      `json:"memberId"`
	Role         string   `json:"role"`
	WorkRoles    []string `json:"workRoles"`
	AuthVersion  int      `json:"-"`
	SessionHash  string   `json:"-"`
}
type appError struct {
	Status  int
	Message string
}

func (e appError) Error() string      { return e.Message }
func fail(status int, message string) { panic(appError{status, message}) }
func catch(fn func()) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(appError); ok {
				err = e
			} else {
				panic(v)
			}
		}
	}()
	fn()
	return
}
func obj(v any) M {
	if v == nil {
		return M{}
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	fail(400, "数据格式不正确")
	return nil
}
func arr(v any) []any {
	if v == nil {
		return []any{}
	}
	if a, ok := v.([]any); ok {
		return a
	}
	fail(400, "列表格式不正确")
	return nil
}
func s(m M, k string) string {
	if m == nil {
		return ""
	}
	v, _ := m[k].(string)
	return v
}
func yes(m M, k string) bool { v, _ := m[k].(bool); return v }
func def(m M, k string, v any) any {
	if x := m[k]; x != nil {
		return x
	}
	return v
}
func txt(v any, max int, required bool) string {
	x, ok := v.(string)
	if !ok {
		fail(400, "文本格式不正确")
	}
	x = strings.TrimSpace(x)
	if len(utf16.Encode([]rune(x))) > max || (required && x == "") {
		fail(400, fmt.Sprintf("请填写有效文本（最多 %d 字）", max))
	}
	return x
}
func textField(m M, k string, max int) string { return txt(def(m, k, ""), max, false) }
func number(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	fail(400, "数值格式不正确")
	return 0
}
func integer(v any, min, max int64, label string) int64 {
	n := number(v)
	if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < float64(min) || n > float64(max) {
		fail(400, label+"超出范围或不是整数")
	}
	return int64(n)
}
func n(m M, k string) int64 {
	if m[k] == nil {
		return 0
	}
	return int64(number(m[k]))
}
func one(v any, choices ...string) string {
	x, ok := v.(string)
	if ok {
		for _, c := range choices {
			if x == c {
				return x
			}
		}
	}
	fail(400, "选项不正确")
	return ""
}

// These patterns are fixed source-code validation rules. Compile once; never
// retain caller-provided patterns in a growing cache.
var validationPatterns = func() map[string]*regexp.Regexp {
	patterns := []string{
		`^#[0-9a-fA-F]{6}$`,
		`^([01]\d|2[0-3]):[0-5]\d$`,
		`^/(docx|docs|wiki|sheets|base|mindnotes)/[^/]+`,
		`^[0-6]$`,
		`^[0-9]+$`,
		`^[0-9]{5}$`,
		`^[A-Z_]{3,64}$`,
		`^[A-Za-z0-9_@.:-]+$`,
		`^[A-Za-z0-9_]+$`,
		`^[a-f0-9]{32}$`,
		`^[a-f0-9]{64}$`,
		`^[a-z0-9][a-z0-9_.@-]{2,63}$`,
		`^[a-zA-Z0-9_-]{1,64}$`,
	}
	compiled := make(map[string]*regexp.Regexp, len(patterns))
	for _, pattern := range patterns {
		compiled[pattern] = regexp.MustCompile(pattern)
	}
	return compiled
}()

func match(pattern, value string) bool {
	compiled, ok := validationPatterns[pattern]
	if !ok {
		// Preserve the helper's original interface for tests or future callers.
		// Unregistered expressions are compiled locally and never cached.
		return regexp.MustCompile(pattern).MatchString(value)
	}
	return compiled.MatchString(value)
}
func merge(a, b M) M {
	r := M{}
	for k, v := range a {
		r[k] = v
	}
	for k, v := range b {
		r[k] = v
	}
	return r
}
func clone[T any](v T) T {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	var out T
	if e = json.Unmarshal(b, &out); e != nil {
		panic(e)
	}
	return out
}
func contains(a any, v string) bool {
	for _, x := range arr(a) {
		if x == v {
			return true
		}
	}
	return false
}
func unique(v any, max int, label string) []any {
	a := arr(v)
	if len(a) > max {
		fail(400, label+"数量过多")
	}
	out := []any{}
	seen := map[string]bool{}
	for _, x := range a {
		v := txt(x, 64, true)
		if !seen[v] {
			out = append(out, v)
			seen[v] = true
		}
	}
	return out
}
func find(rows []M, id string) M {
	for _, r := range rows {
		if s(r, "id") == id {
			return r
		}
	}
	return nil
}
func item(rows []M, id string) M {
	r := find(rows, id)
	if r == nil {
		fail(404, "记录不存在")
	}
	return r
}
func without(rows []M, id string) []M {
	out := []M{}
	for _, r := range rows {
		if s(r, "id") != id {
			out = append(out, r)
		}
	}
	return out
}
func dateInput(v any) string {
	x := txt(v, 10, true)
	d, e := time.Parse("2006-01-02", x)
	if e != nil || d.Format("2006-01-02") != x || x < "2000-01-01" || x > "2199-12-31" {
		fail(400, "日期无效")
	}
	return x
}
func timestamp(v any) string {
	x := txt(v, 16, true)
	d, e := time.Parse("2006-01-02T15:04", x)
	if e != nil || d.Format("2006-01-02T15:04") != x || d.Year() < 2000 || d.Year() > 2199 {
		fail(400, "日期时间无效")
	}
	return x
}
func clock(v any) string {
	x := txt(v, 5, true)
	if !match(`^([01]\d|2[0-3]):[0-5]\d$`, x) {
		fail(400, "时间应为 HH:mm")
	}
	return x
}
func clockEnd(v any) string {
	if v == "24:00" {
		return "24:00"
	}
	return clock(v)
}
func slotsInput(v any) []any {
	a := arr(v)
	if len(a) > 16 {
		fail(400, "每天最多设置 16 个可约时段")
	}
	slots := []M{}
	for _, v := range a {
		m := obj(v)
		start, end := clock(m["start"]), clockEnd(m["end"])
		if start >= end {
			fail(400, "可约结束时间必须晚于开始时间")
		}
		slots = append(slots, M{"start": start, "end": end})
	}
	sort.Slice(slots, func(i, j int) bool { return s(slots[i], "start") < s(slots[j], "start") })
	out := []any{}
	for _, slot := range slots {
		if len(out) > 0 {
			p := obj(out[len(out)-1])
			if s(slot, "start") < s(p, "end") {
				fail(400, "可约时段不能重叠")
			}
			if s(slot, "start") == s(p, "end") {
				p["end"] = slot["end"]
				continue
			}
		}
		out = append(out, slot)
	}
	return out
}
func availability(v any) M {
	a := obj(v)
	mode := one(def(a, "mode", "weekly"), "weekly", "dates")
	weekly := M{}
	if a["weekly"] != nil {
		w := obj(a["weekly"])
		for k := range w {
			if !match(`^[0-6]$`, k) {
				fail(400, "每周可约时间格式不正确")
			}
		}
		for d := 0; d < 7; d++ {
			k := fmt.Sprint(d)
			weekly[k] = slotsInput(w[k])
		}
	} else {
		start, end := clock(def(a, "start", "09:00")), clockEnd(def(a, "end", "18:00"))
		if start >= end {
			fail(400, "可约时间不正确")
		}
		days := a["days"]
		if days == nil {
			days = []any{}
			if mode == "weekly" {
				days = []any{float64(0), float64(1), float64(2), float64(3), float64(4), float64(5), float64(6)}
			}
		}
		seen := map[int64]bool{}
		for _, v := range arr(days) {
			d := integer(v, 0, 6, "星期")
			if seen[d] {
				fail(400, "星期不能重复")
			}
			seen[d] = true
		}
		for d := 0; d < 7; d++ {
			slots := []any{}
			if seen[int64(d)] {
				slots = append(slots, M{"start": start, "end": end})
			}
			weekly[fmt.Sprint(d)] = slots
		}
	}
	overrides := []any{}
	seen := map[string]bool{}
	if len(arr(a["overrides"])) > 500 {
		fail(400, "最多设置 500 个指定日期")
	}
	for _, v := range arr(a["overrides"]) {
		o := obj(v)
		date := dateInput(o["date"])
		if seen[date] {
			fail(400, "指定日期不能重复")
		}
		seen[date] = true
		overrides = append(overrides, M{"date": date, "slots": slotsInput(o["slots"])})
	}
	sort.Slice(overrides, func(i, j int) bool { return s(obj(overrides[i]), "date") < s(obj(overrides[j]), "date") })
	return M{"mode": mode, "weekly": weekly, "overrides": overrides}
}
func slotsFor(a M, date string) []any {
	for _, v := range arr(a["overrides"]) {
		o := obj(v)
		if s(o, "date") == date {
			return arr(o["slots"])
		}
	}
	if s(a, "mode") == "dates" {
		return []any{}
	}
	d, _ := time.Parse("2006-01-02", date)
	return arr(obj(a["weekly"])[fmt.Sprint(int(d.Weekday()))])
}
func imageRef(v any) any {
	if v == nil {
		return nil
	}
	m := obj(v)
	if !match(`^[a-f0-9]{64}$`, s(m, "id")) {
		fail(400, "图片引用格式不正确")
	}
	return M{"id": m["id"], "mime": one(m["mime"], "image/jpeg", "image/png", "image/webp"), "size": integer(m["size"], 1, 2*1024*1024, "图片大小")}
}
func references(v any) []any {
	a := arr(v)
	if len(a) > 6 {
		fail(400, "最多添加 6 张参考 / 备注图片")
	}
	out := []any{}
	for _, v := range a {
		if v == nil {
			fail(400, "备注图片格式不正确")
		}
		m := obj(v)
		r := imageRef(m)
		if r == nil {
			fail(400, "备注图片格式不正确")
		}
		out = append(out, merge(obj(r), M{"caption": textField(m, "caption", 200)}))
	}
	return out
}
func memberInput(b M) M {
	username := txt(b["username"], 64, true)
	for _, r := range username {
		if unicode.IsSpace(r) || r < 32 || strings.ContainsRune(`:/\`, r) {
			fail(400, "人员标识不能包含空白、斜杠或控制字符")
		}
	}
	active, ok := b["active"].(bool)
	if !ok {
		fail(400, "成员状态不正确")
	}
	color := txt(def(b, "color", "#177e75"), 7, true)
	if !match(`^#[0-9a-fA-F]{6}$`, color) {
		fail(400, "颜色不正确")
	}
	out := M{"username": username, "name": personName(b["name"]), "role": one(b["role"], "admin", "coordinator", "member", "photographer", "makeup", "assistant"), "active": active, "color": color, "availability": availability(b["availability"])}
	values := unique(def(b, "workRoles", []any{}), 3, "工作身份")
	for _, value := range values {
		one(value, "photographer", "makeup", "assistant")
	}
	out["workRoles"] = values

	return out
}
func customerInput(b M) M {
	phone, wechat := textField(b, "phone", 80), textField(b, "wechat", 80)
	if phone == "" && wechat == "" {
		fail(400, "微信和手机号请至少填写一项")
	}
	tags := unique(def(b, "tags", []any{}), 20, "客户标签")
	for _, tag := range tags {
		txt(tag, 40, true)
	}
	visualStyles := unique(def(b, "visualStyles", []any{}), 20, "视觉风格标签")
	for _, style := range visualStyles {
		txt(style, 40, true)
	}
	services := unique(customerServiceTags(b), 20, "常用服务")
	for _, raw := range services {
		txt(raw, 40, true)
	}
	labelColors := M{}
	for _, kind := range []string{"source", "tag", "style", "service"} {
		colors := obj(obj(b["labelColors"])[kind])
		if len(colors) > 100 {
			fail(400, "自定义颜色最多 100 项")
		}
		clean := M{}
		for name, raw := range colors {
			limit := 40
			if kind == "service" {
				limit = 1000
			}
			if kind == "source" {
				limit = 60
			}
			key := txt(name, limit, true)
			value := txt(raw, 7, true)
			if !match(`^#[0-9a-fA-F]{6}$`, value) {
				fail(400, "颜色格式不正确")
			}
			clean[key] = value
		}
		labelColors[kind] = clean
	}
	return M{"shootingPreferences": textField(b, "shootingPreferences", 2000), "visualStyles": visualStyles, "shootingRestrictions": textField(b, "shootingRestrictions", 2000), "serviceTags": services, "deliveryRequirements": textField(b, "deliveryRequirements", 2000), "labelColors": labelColors, "name": txt(b["name"], 80, true), "phone": phone, "wechat": wechat, "source": textField(b, "source", 60), "tags": tags, "notes": textField(b, "notes", 4000), "avatar": imageRef(b["avatar"]), "referenceImages": references(b["referenceImages"])}
}
func priceSnapshot(v any) M {
	b := obj(v)
	if v == nil || s(b, "mode") == "none" {
		return M{"mode": "none", "totalCents": int64(0)}
	}
	if s(b, "mode") == "mutual" {
		return M{"mode": "mutual", "totalCents": int64(0)}
	}
	if s(b, "mode") == "custom" {
		amount := integer(b["unitPriceCents"], 0, 100000000, "自定义费用")
		return M{"mode": "custom", "unitPriceCents": amount, "totalCents": amount}
	}
	mode := one(b["mode"], "package", "per_photo")
	unit := integer(b["unitPriceCents"], 0, 100000000, "单价")
	quantity := integer(def(b, "quantity", 1), 1, 100000, "计费张数")
	extra := integer(def(b, "extraPhotos", 0), 0, 100000, "加片张数")
	extraPrice := integer(def(b, "extraPhotoPriceCents", 0), 0, 100000000, "加片单价")
	total := unit * quantity
	if mode == "package" {
		total = unit + extra*extraPrice
	}
	integer(total, 0, 100000000000, "总费用")
	return M{"mode": mode, "packageId": textField(b, "packageId", 64), "packageName": textField(b, "packageName", 100), "unitPriceCents": unit, "quantity": quantity, "extraPhotos": extra, "extraPhotoPriceCents": extraPrice, "includedPhotos": integer(def(b, "includedPhotos", 0), 0, 100000, "套餐包含张数"), "totalCents": total}
}
func packageInput(b M) M {
	published, ok := b["published"].(bool)
	if !ok {
		fail(400, "套餐展示状态不正确")
	}
	var originals any
	if b["originalPhotos"] != nil {
		originals = integer(b["originalPhotos"], 0, 100000, "底片张数")
	}
	return M{"name": txt(b["name"], 100, true), "description": textField(b, "description", 5000), "billing": one(b["billing"], "package", "per_photo"), "priceCents": integer(b["priceCents"], 0, 100000000, "套餐价格 / 单张价格"), "includedPhotos": integer(def(b, "includedPhotos", 0), 0, 100000, "精修张数"), "originalPhotos": originals, "serviceNotes": textField(b, "serviceNotes", 2000), "notices": textField(b, "notices", 4000), "extraPhotoPriceCents": integer(def(b, "extraPhotoPriceCents", 0), 0, 100000000, "加片单价"), "durationMinutes": integer(def(b, "durationMinutes", 60), 5, 1440, "建议拍摄分钟数"), "published": published, "cover": imageRef(b["cover"]), "feishuUrl": feishuDocumentURL(textField(b, "feishuUrl", 2000))}
}
func quote(st State, v, previous any) M {
	b := obj(v)
	if v == nil || s(b, "mode") == "none" {
		return priceSnapshot(nil)
	}
	if s(b, "mode") == "custom" || s(b, "mode") == "mutual" {
		return priceSnapshot(b)
	}
	if previous != nil && b["unitPriceCents"] != nil {
		var snap M
		err := catch(func() { snap = priceSnapshot(b) })
		if err == nil && reflect.DeepEqual(clone(snap), clone(obj(previous))) {
			return obj(previous)
		}
	}
	if s(b, "packageId") != "" && s(b, "packageId") == s(obj(previous), "packageId") {
		old := obj(previous)
		return priceSnapshot(merge(old, M{"quantity": def(b, "quantity", old["quantity"]), "extraPhotos": def(b, "extraPhotos", old["extraPhotos"]), "extraPhotoPriceCents": def(b, "extraPhotoPriceCents", old["extraPhotoPriceCents"])}))
	}
	if s(b, "packageId") != "" {
		p := find(st.Packages, s(b, "packageId"))
		if p == nil || !yes(p, "published") {
			fail(400, "套餐不存在或已下架")
		}
		return priceSnapshot(M{"mode": p["billing"], "packageId": p["id"], "packageName": p["name"], "unitPriceCents": p["priceCents"], "includedPhotos": p["includedPhotos"], "extraPhotoPriceCents": def(b, "extraPhotoPriceCents", p["extraPhotoPriceCents"]), "quantity": def(b, "quantity", 1), "extraPhotos": def(b, "extraPhotos", 0)})
	}
	if s(b, "mode") != "per_photo" {
		fail(400, "请选择拍摄套餐")
	}
	return priceSnapshot(merge(b, M{"packageName": "按张计费", "packageId": ""}))
}
func bookingInput(b M) M {
	start, end := timestamp(b["start"]), timestamp(b["end"])
	if start >= end {
		fail(400, "结束时间必须晚于开始时间")
	}
	if start[:10] != end[:10] {
		fail(400, "首版预约请在同一天内安排；跨天拍摄请分开建单")
	}
	services := unique(def(b, "serviceTypes", []any{}), 20, "服务类型")
	for _, raw := range services {
		txt(raw, 40, true)
	}
	kind := one(def(b, "kind", "shoot"), "shoot", "block")
	status := "confirmed"
	delivery := "untracked"
	makeup := ""
	assistants := unique(b["assistantIds"], 20, "助理")
	if kind != "block" {
		status = one(def(b, "status", "pending"), "pending", "confirmed", "completed", "cancelled")
		delivery = one(def(b, "deliveryStatus", "untracked"), "untracked", "selecting", "retouching", "ready", "delivered")
		makeup = textField(b, "makeupArtistId", 64)
	} else {
		assistants = []any{}
	}
	preparation, checklist, clientConfirmation := preparationInput(b["preparation"]), checklistInput(b["checklist"]), clientConfirmationInput(b["clientConfirmation"])
	costs := costsInput(b["costs"])
	if kind == "block" && len(costs) > 0 {
		fail(400, "休息时段不能登记拍摄成本")
	}
	if kind == "block" {
		services = []any{}
		preparation, checklist, clientConfirmation = preparationInput(nil), []any{}, pendingClientConfirmation()
	}
	return merge(staffBookingFields(b), M{"title": txt(b["title"], 100, true), "photographerId": txt(b["photographerId"], 64, true), "customerId": textField(b, "customerId", 64), "start": start, "end": end, "kind": kind, "status": status, "deliveryStatus": delivery, "deadlines": deadlinesInput(b["deadlines"]), "makeupArtistId": makeup, "assistantIds": assistants, "category": txt(def(b, "category", "人像写真"), 40, false), "location": textField(b, "location", 200), "locationPoint": locationPoint(b["locationPoint"]), "notes": textField(b, "notes", 4000), "crewNotes": textField(b, "crewNotes", 4000), "pricing": priceSnapshot(b["pricing"]), "costs": costs, "serviceTypes": services, "preparation": preparation, "checklist": checklist, "clientConfirmation": clientConfirmation})
}
func safeURL(x string, settings bool) {
	if x == "" {
		return
	}
	u, e := url.Parse(x)
	if e != nil || !u.IsAbs() || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || (settings && (u.RawQuery != "" || u.ForceQuery || u.Fragment != "")) {
		fail(400, "请填写不含账号密码的完整 HTTP(S) 地址")
	}
}
func mediaInput(b M) M {
	u, path := textField(b, "url", 2000), textField(b, "path", 2000)
	safeURL(u, false)
	if u == "" && path == "" {
		fail(400, "请填写相册链接或文件夹路径")
	}
	out := M{"title": txt(b["title"], 100, true), "purpose": one(b["purpose"], "client", "sample"), "kind": one(b["kind"], "album", "folder"), "url": u, "path": path, "bookingId": textField(b, "bookingId", 64), "notes": textField(b, "notes", 2000), "category": textField(b, "category", 60), "tags": unique(def(b, "tags", []any{}), 30, "标签"), "photographerId": textField(b, "photographerId", 64), "customerId": textField(b, "customerId", 64), "makeupArtistId": textField(b, "makeupArtistId", 64), "assistantIds": unique(def(b, "assistantIds", []any{}), 20, "助理"), "location": textField(b, "location", 200), "locationPoint": locationPoint(b["locationPoint"]), "shotAt": textField(b, "shotAt", 30)}
	if raw, ok := b["files"]; ok {
		out["files"] = gallerySelection(raw)
	}
	return out

}
func settingsInput(v any) M {
	b := obj(v)
	out := M{}
	if value, ok := b["staffCollaborationEnabled"]; ok {
		flag, valid := value.(bool)
		if !valid {
			fail(400, "协作启用值无效")
		}
		out["staffCollaborationEnabled"] = flag
	}
	if raw, ok := b["weatherRecords"]; ok {
		records := obj(raw)
		if len(records) > 3660 {
			fail(400, "天气记录数量过多")
		}
		clean := M{}
		for key, raw := range records {
			record := weatherRecordInput(raw)
			if key != s(record, "date")+"/"+s(record, "city") {
				fail(400, "天气记录标识无效")
			}
			clean[key] = record
		}
		out["weatherRecords"] = clean
	}
	if _, ok := b["notificationEnabled"]; ok {
		out["notificationEnabled"] = yes(b, "notificationEnabled")
	}
	if _, ok := b["notificationProvider"]; ok {
		out["notificationProvider"] = one(def(b, "notificationProvider", "feishu"), "feishu", "dingtalk", "wecom")
	}
	if _, ok := b["amapKey"]; ok {
		out["amapKey"] = textField(b, "amapKey", 128)
	}
	if _, ok := b["amapCity"]; ok {
		out["amapCity"] = textField(b, "amapCity", 60)
	}
	if key := s(out, "amapKey"); key != "" && !amapCredential.MatchString(key) {
		fail(400, "高德 Key 格式不正确")
	}
	if raw, ok := b["incomePlaces"]; ok {
		terms := obj(raw)
		clean := M{}
		if len(terms) > 500 {
			fail(400, "地点最多500个")
		}
		for name, value := range terms {
			row := obj(value)
			color := textField(row, "color", 7)
			if color != "" && !match(`^#[0-9a-fA-F]{6}$`, color) {
				fail(400, "地点颜色格式不正确")
			}
			clean[txt(name, 120, true)] = M{"color": color, "archived": yes(row, "archived")}
		}
		out["incomePlaces"] = clean
	}
	if raw, ok := b["costTypes"]; ok {
		terms := obj(raw)
		clean := M{}
		if len(terms) > 500 {
			fail(400, "最多500个成本分类")
		}
		for name, value := range terms {
			row := obj(value)
			key := txt(name, 40, true)
			color := textField(row, "color", 7)
			if color != "" && !match(`^#[0-9a-fA-F]{6}$`, color) {
				fail(400, "成本分类颜色格式不正确")
			}
			clean[key] = M{"color": color, "archived": yes(row, "archived")}
		}
		out["costTypes"] = clean
	}
	if raw, ok := b["bookingServices"]; ok {
		terms := obj(raw)
		clean := M{}
		if len(terms) > 500 {
			fail(400, "最多500个服务类型")
		}
		for name, value := range terms {
			key := txt(name, 40, true)
			color := txt(value, 7, false)
			if color != "" && !match(`^#[0-9a-fA-F]{6}$`, color) {
				fail(400, "颜色格式不正确")
			}
			clean[key] = color
		}
		out["bookingServices"] = clean
	}
	if raw, ok := b["shootTags"]; ok {
		terms := obj(raw)
		clean := M{}
		if len(terms) > 500 {
			fail(400, "最多500个拍摄标签")
		}
		for name, value := range terms {
			key := txt(name, 40, true)
			color := txt(value, 7, false)
			if color != "" && !match(`^#[0-9a-fA-F]{6}$`, color) {
				fail(400, "颜色格式不正确")
			}
			clean[key] = color
		}
		out["shootTags"] = clean
	}
	if raw, ok := b["customerTaxonomy"]; ok {
		catalog := M{}
		for _, kind := range []string{"source", "tag", "style", "service"} {
			terms := obj(obj(raw)[kind])
			clean := M{}
			if len(terms) > 500 {
				fail(400, "来源或标签过多")
			}
			limit := 40
			if kind == "service" {
				limit = 1000
			}
			if kind == "source" {
				limit = 60
			}
			for name, value := range terms {
				key := txt(name, limit, true)
				color := txt(value, 7, false)
				if color != "" && !match(`^#[0-9a-fA-F]{6}$`, color) {
					fail(400, "颜色格式不正确")
				}
				clean[key] = color
			}
			catalog[kind] = clean
		}
		out["customerTaxonomy"] = catalog
	}
	for _, key := range []string{"galleryCategories", "galleryTags"} {
		if _, ok := b[key]; !ok {
			continue
		}
		terms := unique(def(b, key, []any{}), 500, "分类或标签")
		if key == "galleryCategories" {
			for _, raw := range terms {
				txt(raw, 60, true)
			}
		}
		out[key] = terms
	}

	if root := textField(b, "galleryRoot", 2000); root != "" {
		out["galleryRoot"] = root
	}
	if raw, ok := b["galleryPresentation"]; ok {
		prefs := obj(raw)
		if len(prefs) > 2000 {
			fail(400, "图集展示设置过多")
		}
		clean := M{}
		for key, v := range prefs {
			if len(key) != 64 {
				fail(400, "图集展示标识无效")
			}
			value := obj(v)
			clean[key] = M{"pinned": yes(value, "pinned"), "rank": integer(def(value, "rank", 0), -1000000000, 1000000000, "排序位置")}
			if raw, ok := value["covers"]; ok {
				covers := gallerySelection(raw)
				if len(covers) > 4 {
					fail(400, "拼图封面最多选择 4 张")
				}
				obj(clean[key])["covers"] = covers
			}
		}
		out["galleryPresentation"] = clean
	}
	return out
}
func paymentInput(b M) M {
	return M{"bookingId": txt(b["bookingId"], 64, true), "photographerId": txt(b["photographerId"], 64, true), "type": one(b["type"], "receipt", "refund"), "method": one(def(b, "method", "unknown"), "wechat", "alipay", "unknown"), "amountCents": integer(b["amountCents"], 1, 100000000, "收退款金额（分）"), "date": dateInput(b["date"]), "notes": textField(b, "notes", 500)}
}
func manages(u User) bool    { return u.Role == "admin" || u.Role == "coordinator" }
func memberID(u User) string { x, _ := u.MemberID.(string); return x }
func owns(u User, b M) bool {
	return manages(u) || (userWorks(u, "photographer") && s(b, "photographerId") == memberID(u))
}
func assigned(u User, b M) bool {
	id := memberID(u)
	return id != "" && (s(b, "makeupArtistId") == id || contains(b["assistantIds"], id))
}
func requireAdmin(u User) {
	if u.Role != "admin" {
		fail(403, "此操作仅管理员可用")
	}
}
func identity(st State, uid, username string, admin bool) User {
	if uid == "" || username == "" {
		fail(401, "请通过飞牛桌面登录后打开应用")
	}
	var m M
	for _, v := range st.Members {
		if s(v, "username") == username {
			m = v
			break
		}
	}
	if !admin && (m == nil || !yes(m, "active")) {
		fail(403, "尚未加入工作室，请联系管理员绑定 NAS 用户名")
	}
	u := User{UID: uid, Username: username, Name: username, Role: "admin"}
	if m != nil {
		u.Name = s(m, "name")
		u.MemberID = m["id"]
		u.WorkRoles = memberWorkRoles(m)
	}
	if !admin {
		u.Role = s(m, "role")
	}
	return u
}
func staffIDs(b M) []string {
	out := []string{}
	seen := map[string]bool{}
	if id := s(b, "makeupArtistId"); id != "" {
		seen[id] = true
		out = append(out, id)
	}
	for _, raw := range arr(b["assistantIds"]) {
		id := raw.(string)
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func bookingNet(st State, id string) int64 {
	var net int64
	for _, p := range st.Payments {
		if s(p, "bookingId") == id {
			if s(p, "type") == "receipt" {
				net += n(p, "amountCents")
			} else {
				net -= n(p, "amountCents")
			}
		}
	}
	return net
}
func ensureBooking(st State, b M, u User) {
	if !owns(u, b) {
		fail(403, "只能创建或调整自己的预约")
	}
	prev := find(st.Bookings, s(b, "id"))
	// A cancelled appointment or a block has no active schedule reservation.
	// Re-enabling it or turning it into a shoot must run availability and
	// overlap checks again, even when its timestamps are unchanged.
	same := prev != nil && s(prev, "photographerId") == s(b, "photographerId") && s(prev, "start") == s(b, "start") && s(prev, "end") == s(b, "end") && s(prev, "kind") == s(b, "kind") && s(prev, "status") != "cancelled" && s(b, "status") != "cancelled"
	cancelling := prev != nil && s(prev, "photographerId") == s(b, "photographerId") && s(b, "status") == "cancelled"
	p := find(st.Members, s(b, "photographerId"))
	if p == nil || (!cancelling && (!yes(p, "active") || !memberWorks(p, "photographer"))) {
		fail(400, "请选择启用中的摄影师")
	}
	if s(b, "customerId") != "" {
		c := find(st.Customers, s(b, "customerId"))
		if c == nil || !customerAccess(st, u, c) {
			fail(400, "客户不存在或无权访问")
		}
	}
	if s(b, "kind") == "shoot" && s(b, "status") != "cancelled" && !same {
		if !scheduleCovers(p, s(b, "start"), s(b, "end")) {
			fail(409, "预约必须完整落在摄影师当天的一个可约时段内，不能跨越休息间隔")
		}
	}
	for _, raw := range arr(b["assistantIds"]) {
		if !memberWorks(find(st.Members, raw.(string)), "assistant") {
			fail(400, "请选择具有助理身份的成员")
		}
	}
	for _, id := range staffIDs(b) {
		m := find(st.Members, id)
		role := "assistant"
		if id == s(b, "makeupArtistId") {
			role = "makeup"
		}
		old := prev != nil && (s(prev, "makeupArtistId") == id || contains(prev["assistantIds"], id))
		if m == nil || !memberWorks(m, role) || (!yes(m, "active") && !(old && same)) {
			fail(400, "请选择对应角色的启用成员")
		}
		if s(b, "status") != "cancelled" {
			if !(old && same) {
				if !scheduleCovers(m, s(b, "start"), s(b, "end")) {
					fail(409, s(m, "name")+" 当天没有覆盖本次拍摄的可约时段")
				}
			}

		}
	}
	newPersonnelSchedule(st).ensure(b)
}
func visibleState(st State, u User) M {
	members, customers, bookings, media, packages, payments := []M{}, []M{}, []M{}, []M{}, []M{}, []M{}
	access := newBusinessAccess(st, u)
	for _, m := range st.Members {
		v := merge(m, M{})
		if !manages(u) && s(m, "id") != memberID(u) {
			delete(v, "username")
		}
		members = append(members, v)
	}
	for _, c := range st.Customers {
		if access.customer(c) {
			customers = append(customers, c)
		}
	}
	for _, b := range st.Bookings {
		var v M
		if owns(u, b) {
			v = merge(b, M{"editable": true})
		} else {
			v = M{}
			for _, k := range []string{"id", "photographerId", "start", "end", "kind", "status"} {
				v[k] = b[k]
			}
			v["editable"] = false
			v["title"] = "团队拍摄"
			if s(b, "kind") == "block" {
				v["title"] = "休息 / 不可约"
			}
			v["category"] = ""
			if assigned(u, b) {
				for _, k := range []string{"makeupArtistId", "assistantIds", "title", "category", "location", "locationPoint"} {
					v[k] = b[k]
				}
				v["notes"] = b["crewNotes"]
				v["assigned"] = true
			}
		}
		if owns(u, b) || assigned(u, b) {
			for _, key := range []string{"staffManaged", "staffVersion", "staffRound", "responsibleId", "specifiedMemberIds", "cancellationReason"} {
				if b[key] != nil {
					v[key] = b[key]
				}
			}
			v["confirmations"] = confirmationState(b)
			v["awaitingIds"] = awaiting(b)
			v["canConfirm"] = containsStrings(awaiting(b), memberID(u))
		}
		bookings = append(bookings, v)
	}
	for _, m := range st.Media {
		if access.readMedia(m) {
			media = append(media, merge(m, M{"selectionKey": gallerySelectionKey(m["files"])}))
		}
	}
	for _, p := range st.Packages {
		if manages(u) || yes(p, "published") {
			packages = append(packages, p)
		}
	}
	for _, p := range st.Payments {
		if manages(u) || (userWorks(u, "photographer") && s(p, "photographerId") == memberID(u)) {
			payments = append(payments, p)
		}
	}
	settings := merge(st.Settings, M{})
	if !manages(u) {
		prefs := M{}
		for _, raw := range media {
			m := obj(raw)
			key := galleryDisplayKey(s(st.Settings, "galleryRoot"), "media:"+s(m, "id"))
			if value := obj(st.Settings["galleryPresentation"])[key]; value != nil {
				prefs[key] = value
			}
		}
		settings["galleryPresentation"] = prefs
	}
	dailyIncome := []M{}
	for _, row := range st.DailyIncome {
		if dailyIncomeAccess(u, row) {
			dailyIncome = append(dailyIncome, row)
		}
	}
	contracts, templates, exports := []any{}, []any{}, []any{}
	for _, r := range st.Contracts {
		if contractAccess(u, r) {
			contracts = append(contracts, r)
		}
	}
	for _, r := range st.ContractTemplates {
		if contractAccess(u, r) {
			templates = append(templates, r)
		}
	}
	for _, r := range st.ContractExports {
		if contractAccess(u, r) {
			exports = append(exports, r)
		}
	}
	return M{"features": M{"deadlineReminders": true}, "dailyIncome": dailyIncome, "contracts": contracts, "contractTemplates": templates, "contractExports": exports, "revision": st.Revision, "user": u, "members": members, "customers": customers, "bookings": bookings, "media": media, "packages": packages, "payments": payments, "settings": settings, "timezone": "Asia/Shanghai"}
}
func emptyState() State {
	return State{StaffWorkflows: []M{}, Application: "lumotionflow", DailyIncome: []M{}, Contracts: []M{}, ContractTemplates: []M{}, ContractExports: []M{}, Schema: currentSchema, Members: []M{}, Customers: []M{}, Bookings: []M{}, Media: []M{}, Packages: []M{}, Payments: []M{}, Settings: M{"notificationProvider": "feishu", "notificationEnabled": false}}
}
func (st *State) collection(k string) *[]M {
	switch k {
	case "staffWorkflows":
		return &st.StaffWorkflows
	case "dailyIncome":
		return &st.DailyIncome
	case "contracts":
		return &st.Contracts
	case "contractTemplates":
		return &st.ContractTemplates
	case "contractExports":
		return &st.ContractExports
	case "members":
		return &st.Members
	case "customers":
		return &st.Customers
	case "bookings":
		return &st.Bookings
	case "media":
		return &st.Media
	case "packages":
		return &st.Packages
	case "payments":
		return &st.Payments
	}
	panic("invalid collection")
}

var collections = []string{"staffWorkflows", "dailyIncome", "members", "customers", "bookings", "media", "packages", "payments", "contracts", "contractTemplates", "contractExports"}

func validateBackup(v any) State {
	b := obj(v)
	if s(b, "application") != "lumotionflow" {
		fail(400, "仅支持 拍摄档期 当前格式备份")
	}
	integer(b["schema"], currentSchema, currentSchema, "备份版本")
	if b["dailyIncome"] == nil {
		fail(400, "备份缺少打野收入记录")
	}
	st := emptyState()
	st.Revision = integer(b["revision"], 0, 9007199254740991, "修订号")
	ids := map[string]bool{}
	for _, key := range collections {
		if b[key] == nil {
			fail(400, "备份数据结构不正确")
		}
		a := arr(b[key])
		limit := 30000
		if key == "staffWorkflows" {
			limit = 100000
		}
		if key == "packages" {
			limit = 1000
		}
		if key == "payments" {
			limit = 100000
		}
		if key == "contractTemplates" {
			limit = 1000
		}
		if key == "contractExports" {
			limit = 50000
		}
		if len(a) > limit {
			fail(400, "备份数据过多")
		}
		for _, v := range a {
			r := obj(v)
			id := txt(r["id"], 64, true)
			if ids[id] {
				fail(400, "备份中存在重复编号")
			}
			ids[id] = true
			var fields M
			switch key {
			case "staffWorkflows":
				fields = staffBusinessInput(r)
			case "dailyIncome":
				fields = dailyIncomeInput(r)
			case "contracts", "contractTemplates", "contractExports":
				fields = contractInput(r)
				preserveContractSigning(fields, r)
				fields["ownerId"] = txt(r["ownerId"], 64, true)
				if key == "contractExports" {
					fields["contractId"] = txt(r["contractId"], 64, true)
					fields["text"] = txt(r["text"], 500000, true)
					fields["exportedBy"] = textField(r, "exportedBy", 64)
				}
			case "members":
				fields = memberInput(r)
				if target := textField(r, "mergedInto", 64); target != "" {
					fields["mergedInto"] = target
				}
			case "customers":
				fields = customerInput(r)
				fields["ownerId"] = txt(r["ownerId"], 64, true)
			case "bookings":
				fields = bookingInput(r)
				restoreStaffBooking(fields, r)
				if raw, ok := r["confirmations"]; ok {
					c := obj(raw)
					clean := M{}
					for id, value := range c {
						if id != s(fields, "photographerId") && id != s(fields, "makeupArtistId") && !contains(fields["assistantIds"], id) {
							fail(400, "备份确认人员无效")
						}
						if value == nil {
							clean[id] = nil
							continue
						}
						stamp := txt(value, 50, true)
						if _, e := time.Parse(time.RFC3339Nano, stamp); e != nil {
							fail(400, "备份确认时间无效")
						}
						clean[id] = stamp
					}
					fields["confirmations"] = clean
				}
			case "media":
				fields = mediaInput(r)
				fields["ownerId"] = txt(r["ownerId"], 64, true)
			case "packages":
				fields = packageInput(r)
			case "payments":
				fields = paymentInput(r)
				if r["reassignedFromPhotographerId"] != nil {
					fields["reassignedFromPhotographerId"] = textField(r, "reassignedFromPhotographerId", 64)
				}
			}
			fields = merge(fields, M{"id": id, "createdAt": textField(r, "createdAt", 40), "updatedAt": textField(r, "updatedAt", 40)})
			*st.collection(key) = append(*st.collection(key), fields)
		}
	}
	st.Settings = settingsInput(b["settings"])
	members := map[string]M{}
	users := map[string]bool{}
	for _, m := range st.Members {
		if users[s(m, "username")] {
			fail(400, "备份中存在重复人员标识")
		}
		users[s(m, "username")] = true
		members[s(m, "id")] = m
	}
	for _, m := range st.Members {
		if s(m, "mergedInto") == "" {
			continue
		}
		if yes(m, "active") {
			fail(400, "已合并历史人员必须停用")
		}
		seen := map[string]bool{s(m, "id"): true}
		for target := s(m, "mergedInto"); target != ""; target = s(members[target], "mergedInto") {
			if seen[target] || members[target] == nil {
				fail(400, "备份人员合并关联无效或存在循环")
			}
			seen[target] = true
		}
	}
	validOwner := func(id string) bool { return id == "administration" || members[id] != nil }
	dailyKeys := map[string]bool{}
	for _, row := range st.DailyIncome {
		key := jsonText([]string{s(row, "ownerId"), s(row, "date"), s(row, "location")})
		if !validOwner(s(row, "ownerId")) || dailyKeys[key] {
			fail(400, "打野收入归属无效或同一天同地点记录重复")
		}
		dailyKeys[key] = true
	}
	for _, rows := range [][]M{st.Contracts, st.ContractTemplates, st.ContractExports} {
		for _, r := range rows {
			if !validOwner(s(r, "ownerId")) {
				fail(400, "合同归属无效")
			}
		}
	}
	for _, c := range st.Customers {
		if !validOwner(s(c, "ownerId")) {
			fail(400, "备份客户归属无效")
		}
	}
	bookings := map[string]M{}
	for _, b := range st.Bookings {
		p := members[s(b, "photographerId")]
		if p == nil || !memberWorks(p, "photographer") || (s(b, "customerId") != "" && find(st.Customers, s(b, "customerId")) == nil) {
			fail(400, "备份预约关联无效")
		}
		bookings[s(b, "id")] = b
		for _, raw := range arr(b["assistantIds"]) {
			if !memberWorks(members[raw.(string)], "assistant") {
				fail(400, "备份助理身份无效")
			}
		}
		for _, id := range staffIDs(b) {
			role := "assistant"
			if id == s(b, "makeupArtistId") {
				role = "makeup"
			}
			if members[id] == nil || !memberWorks(members[id], role) {
				fail(400, "备份协作人员关联无效")
			}
		}
	}
	nets := map[string]int64{}
	for _, p := range st.Payments {
		b := bookings[s(p, "bookingId")]
		if b == nil || s(b, "kind") != "shoot" || s(p, "photographerId") != s(b, "photographerId") {
			fail(400, "收退款关联无效")
		}
		amount := n(p, "amountCents")
		if s(p, "type") == "refund" {
			amount = -amount
		}
		nets[s(b, "id")] += amount
	}
	for _, net := range nets {
		if net < 0 {
			fail(400, "备份退款超过收款")
		}
	}
	for _, m := range st.Media {
		if !validOwner(s(m, "ownerId")) || (s(m, "bookingId") != "" && bookings[s(m, "bookingId")] == nil) {
			fail(400, "备份相册关联无效")
		}
	}
	byPerson := map[string][]M{}
	for _, b := range st.Bookings {
		if s(b, "status") == "cancelled" {
			continue
		}
		for _, id := range bookingParticipants(b) {
			byPerson[id] = append(byPerson[id], b)
		}
	}
	for _, rows := range byPerson {
		sort.Slice(rows, func(i, j int) bool { return s(rows[i], "start") < s(rows[j], "start") })
		for i := 1; i < len(rows); i++ {
			if s(rows[i], "start") < s(rows[i-1], "end") {
				fail(400, "备份中存在档期冲突")
			}
		}
	}
	return st
}

// Read explicit personnel confirmations.
func confirmationState(b M) M {
	out := M{}
	if b == nil {
		return out
	}
	raw := b["confirmations"]
	for _, id := range confirmationParticipants(b) {
		if id == "" {
			continue
		}
		out[id] = obj(raw)[id]
	}
	return out
}
func awaiting(b M) []string {
	out := []string{}
	if s(b, "kind") != "shoot" || s(b, "status") != "pending" {
		return out
	}
	c := confirmationState(b)
	for _, id := range confirmationParticipants(b) {
		if id != "" && s(c, id) == "" && !containsStrings(out, id) {
			out = append(out, id)
		}
	}
	return out
}
func applyConfirmation(next, prev M, u User, now string) {
	if s(next, "kind") != "shoot" {
		delete(next, "confirmations")
		return
	}
	c := confirmationState(prev)
	changed := prev == nil
	if prev != nil {
		for _, k := range []string{"start", "end", "location"} {
			if s(next, k) != s(prev, k) {
				changed = true
			}
		}
		if !reflect.DeepEqual(next["locationPoint"], prev["locationPoint"]) {
			changed = true
		}
		if s(prev, "status") == "cancelled" && s(next, "status") != "cancelled" {
			changed = true
		}
	}
	if changed {
		c = M{}
	}
	clean := M{}
	for _, id := range confirmationParticipants(next) {
		if id == "" {
			continue
		}
		clean[id] = c[id]
		if id == memberID(u) && (prev == nil || changed) {
			clean[id] = now
		}
	}
	next["confirmations"] = clean
	if s(next, "status") == "cancelled" {
		return
	}
	all := true
	for _, id := range confirmationParticipants(next) {
		if id != "" && s(clean, id) == "" {
			all = false
		}
	}
	if !all {
		if s(next, "status") == "completed" {
			fail(409, "摄影师和化妆师全部确认后，才能标记拍摄已完成")
		}
		next["status"] = "pending"
	} else if s(next, "status") != "completed" {
		next["status"] = "confirmed"
	}
}

func containsStrings(values []string, id string) bool {
	for _, v := range values {
		if v == id && id != "" {
			return true
		}
	}
	return false
}
