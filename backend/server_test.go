package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fixture struct {
	t              *testing.T
	store          *Store
	app            *App
	server, public *httptest.Server
	ids            map[string]string
}
type response struct {
	code    int
	body    M
	raw     []byte
	headers http.Header
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	store, e := openStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { store.db.Close() })
	www, e := filepath.Abs("../package/app/www")
	if e != nil {
		t.Fatal(e)
	}
	a := &App{testIdentity: true, Store: store, Images: Images{dir: filepath.Join(store.dir, "images")}, WWW: www}
	t.Cleanup(a.Preview.jobs.close)
	t.Cleanup(a.Preview.videoJobs.close)
	f := &fixture{t: t, store: store, app: a, server: httptest.NewServer(a.private()), public: httptest.NewServer(a.public()), ids: map[string]string{}}
	t.Cleanup(f.server.Close)
	t.Cleanup(f.public.Close)
	for _, pair := range [][2]string{{"alice", "photographer"}, {"bob", "photographer"}, {"reception", "coordinator"}} {
		r := f.req("admin", "members", "POST", memberData(pair[0], pair[1]), nil)
		f.status(r, 200)
		f.ids[pair[0]] = s(r.body, "id")
	}
	return f
}
func memberData(name, role string) M {
	return M{"name": name, "username": name, "role": role, "active": true, "color": "#177e75"}
}
func packageData(extra M) M {
	return merge(M{"name": "人像写真", "description": "自然光拍摄，含精修", "billing": "package", "priceCents": 69900, "includedPhotos": 9, "originalPhotos": 30, "extraPhotoPriceCents": 3000, "durationMinutes": 90, "published": true}, extra)
}
func (f *fixture) booking(who string, extra M) M {
	return merge(M{"title": "人像拍摄", "photographerId": f.ids[who], "start": "2026-12-23T10:00", "end": "2026-12-23T12:00", "kind": "shoot", "status": "confirmed", "location": "秘密地点", "notes": "私密备注"}, extra)
}
func (f *fixture) snapshot() State {
	f.t.Helper()
	st, e := f.store.snapshot()
	if e != nil {
		f.t.Fatal(e)
	}
	return st
}
func (f *fixture) req(user, route, method string, payload M, headers map[string]string) response {
	f.t.Helper()
	return f.at(f.server.URL+prefix+"/api/"+route, user, method, payload, headers)
}
func (f *fixture) at(url, user, method string, payload M, headers map[string]string) response {
	f.t.Helper()
	var reader io.Reader
	if payload != nil {
		reader = strings.NewReader(jsonText(payload))
	}
	r, e := http.NewRequest(method, url, reader)
	if e != nil {
		f.t.Fatal(e)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-LumotionFlow-Request", "1")
	r.Header.Set("If-Match", fmt.Sprint(f.snapshot().Revision))
	if user != "" {
		r.Header.Set("X-Trim-Userid", user)
		r.Header.Set("X-Trim-Username", user)
		if user == "admin" {
			r.Header.Set("X-Trim-Isadmin", "true")
		}
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	res, e := http.DefaultClient.Do(r)
	if e != nil {
		f.t.Fatal(e)
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(res.Body)
	if e != nil {
		f.t.Fatal(e)
	}
	out := response{code: res.StatusCode, raw: raw, headers: res.Header}
	json.Unmarshal(raw, &out.body)
	return out
}
func (f *fixture) status(r response, code int) {
	f.t.Helper()
	if r.code != code {
		f.t.Fatalf("status %d, want %d: %s", r.code, code, r.raw)
	}
}
func eq(t *testing.T, got, want any) {
	t.Helper()
	if jsonText(got) != jsonText(want) {
		t.Fatalf("got %s, want %s", jsonText(got), jsonText(want))
	}
}
func expectError(t *testing.T, status int, fn func()) {
	t.Helper()
	e := catch(fn)
	if e == nil {
		t.Fatal("expected validation error")
	}
	if a, ok := e.(appError); !ok || a.Status != status {
		t.Fatalf("error %v", e)
	}
}

func TestGatewayRolesAndMemberState(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("", "state", "GET", nil, nil), 401)
	f.status(f.req("outsider", "state", "GET", nil, nil), 403)
	f.status(f.req("admin", "state", "GET", nil, nil), 200)
	f.status(f.req("reception", "members", "POST", memberData("evil", "admin"), nil), 403)
	f.status(f.req("alice", "members/"+f.ids["alice"], "PATCH", M{"role": "admin"}, nil), 403)
	f.status(f.req("reception", "backup", "GET", nil, nil), 403)
	f.status(f.req("alice", "restore", "POST", M{}, nil), 403)
	f.status(f.req("admin", "members", "POST", memberData("alice", "photographer"), nil), 409)
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", merge(memberData("bob", "photographer"), M{"active": false}), nil), 200)
	f.status(f.req("bob", "state", "GET", nil, nil), 403)
}

func TestCustomerSourceAndTagsAreSavedAndValidated(t *testing.T) {
	f := newFixture(t)
	r := f.req("alice", "customers", "POST", M{"name": "小林", "wechat": "lin", "source": "小红书", "tags": []any{"重点客户", "熟客", "重点客户"}}, nil)
	f.status(r, 200)
	id := s(r.body, "id")
	customer := find(f.snapshot().Customers, id)
	eq(t, customer["source"], "小红书")
	eq(t, customer["tags"], []any{"重点客户", "熟客"})
	r = f.req("alice", "customers/"+id, "PATCH", M{"name": "小林", "wechat": "lin", "source": "朋友介绍", "tags": []any{"高客单"}}, nil)
	f.status(r, 200)
	customer = find(f.snapshot().Customers, id)
	eq(t, customer["source"], "朋友介绍")
	eq(t, customer["tags"], []any{"高客单"})
	f.status(f.req("bob", "customers/"+id, "PATCH", M{"name": "小林", "wechat": "lin", "source": "抖音", "tags": []any{"重点客户"}}, nil), 403)
	expectError(t, 400, func() {
		customerInput(M{"name": "小林", "wechat": "lin", "tags": []any{strings.Repeat("标", 41)}})
	})
	expectError(t, 400, func() {
		customerInput(M{"name": "小林", "wechat": "lin", "tags": []any{"熟客", "一次性", "高客单", "重点", "付费", "维护", "转介绍", "沉默", "高频", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}})
	})
}

func TestWorkspaceEditorModulesAreServed(t *testing.T) {
	f := newFixture(t)
	for _, asset := range []string{"editing.js", "conflicts.js", "mobile.js", "booking-view.js", "preparation.js", "workflow.js"} {
		r := f.at(f.server.URL+prefix+"/"+asset, "", "GET", nil, nil)
		f.status(r, http.StatusOK)
		if !strings.Contains(string(r.raw), "export ") {
			t.Fatalf("%s did not return the JavaScript module", asset)
		}
	}
	r := f.at(f.server.URL+prefix+"/mobile.css", "", "GET", nil, nil)
	f.status(r, http.StatusOK)
	if !strings.Contains(string(r.raw), ".phone-month-grid") {
		t.Fatal("phone stylesheet was not served")
	}
	r = f.at(f.server.URL+prefix+"/workflow.css", "", "GET", nil, nil)
	f.status(r, http.StatusOK)
	if !strings.Contains(string(r.raw), ".work-task-grid") {
		t.Fatal("workflow stylesheet was not served")
	}
}
func TestBookingOwnershipAndReassignment(t *testing.T) {
	f := newFixture(t)
	b := f.req("alice", "bookings", "POST", f.booking("alice", nil), nil)
	f.status(b, 200)
	route := "bookings/" + s(b.body, "id")
	f.status(f.req("bob", route, "DELETE", M{}, nil), 403)
	f.status(f.req("alice", route, "PATCH", f.booking("bob", nil), nil), 403)
	f.status(f.req("alice", "bookings", "POST", f.booking("bob", nil), nil), 403)
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"start": "2026-12-23T13:00", "end": "2026-12-23T14:00"}), nil), 200)
	f.status(f.req("reception", route, "PATCH", f.booking("bob", nil), nil), 200)
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", memberData("bob", "assistant"), nil), 409)
}
func TestConflictsBlocksCancellationAndAdjacency(t *testing.T) {
	f := newFixture(t)
	a := f.req("alice", "bookings", "POST", f.booking("alice", M{"kind": "block", "title": "休息"}), nil)
	f.status(a, 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 409)
	f.status(f.req("bob", "bookings", "POST", f.booking("bob", nil), nil), 200)
	f.status(f.req("alice", "bookings/"+s(a.body, "id"), "DELETE", M{}, nil), 200)
	b := f.req("alice", "bookings", "POST", f.booking("alice", nil), nil)
	f.status(b, 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T12:00", "end": "2026-12-23T13:00"}), nil), 200)
	f.status(f.req("alice", "bookings/"+s(b.body, "id"), "PATCH", f.booking("alice", M{"status": "cancelled"}), nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
}
func TestCustomerPrivacyContactsAndAssignment(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "customers", "POST", M{"name": "无联系方式"}, nil), 400)
	c := f.req("reception", "customers", "POST", M{"name": "客户", "wechat": "wx_test", "notes": "客户隐私"}, nil)
	f.status(c, 200)
	cid := s(c.body, "id")
	b := f.req("reception", "bookings", "POST", f.booking("alice", M{"customerId": cid}), nil)
	f.status(b, 200)
	alice := f.req("alice", "state", "GET", nil, nil)
	eq(t, len(arr(alice.body["customers"])), 1)
	bob := f.req("bob", "state", "GET", nil, nil)
	eq(t, len(arr(bob.body["customers"])), 0)
	hidden := obj(arr(bob.body["bookings"])[0])
	eq(t, hidden["title"], "团队拍摄")
	for _, k := range []string{"notes", "customerId", "location", "pricing", "createdAt", "crewNotes"} {
		if _, ok := hidden[k]; ok {
			t.Fatal("leaked " + k)
		}
	}
	f.status(f.req("bob", "customers/"+cid, "PATCH", M{"name": "恶改", "phone": "1"}, nil), 403)
	f.status(f.req("alice", "customers/"+cid, "PATCH", M{"name": "客户", "phone": "1"}, nil), 200)
	f.status(f.req("alice", "customers/"+cid, "PATCH", M{"name": "客户", "phone": "", "wechat": ""}, nil), 400)
	f.status(f.req("admin", "customers/"+cid, "DELETE", M{}, nil), 409)
}
func TestMediaPermissionsAndOriginalsUntouched(t *testing.T) {
	f := newFixture(t)
	original := filepath.Join(f.store.dir, "original.jpg")
	os.WriteFile(original, []byte("original"), 0600)
	b := f.req("reception", "bookings", "POST", f.booking("alice", nil), nil)
	fields := M{"title": "客片", "purpose": "client", "kind": "folder", "path": original, "bookingId": b.body["id"], "url": "https://nas.example.test/album"}
	m := f.req("reception", "media", "POST", fields, nil)
	f.status(m, 200)
	eq(t, len(arr(f.req("alice", "state", "GET", nil, nil).body["media"])), 1)
	eq(t, len(arr(f.req("bob", "state", "GET", nil, nil).body["media"])), 0)
	f.status(f.req("bob", "media/"+s(m.body, "id"), "DELETE", M{}, nil), 403)
	f.status(f.req("alice", "bookings/"+s(b.body, "id"), "DELETE", M{}, nil), 409)
	f.status(f.req("reception", "bookings/"+s(b.body, "id"), "PATCH", f.booking("bob", nil), nil), 200)
	eq(t, len(arr(f.req("alice", "state", "GET", nil, nil).body["media"])), 0)
	f.status(f.req("bob", "media/"+s(m.body, "id"), "DELETE", M{}, nil), 200)
	raw, e := os.ReadFile(original)
	if e != nil {
		t.Fatal(e)
	}
	eq(t, string(raw), "original")
	f.status(f.req("alice", "media", "POST", merge(fields, M{"bookingId": "", "purpose": "sample"}), nil), 200)
	eq(t, len(arr(f.req("bob", "state", "GET", nil, nil).body["media"])), 1)
}
func TestInvalidTimesURLsAndRequestOrigin(t *testing.T) {
	f := newFixture(t)
	for _, extra := range []M{{"start": "2026-02-30T10:00"}, {"end": "2026-12-23T09:00"}, {"end": "2026-12-24T12:00"}, {"start": "2026-12-23T9:00"}} {
		f.status(f.req("alice", "bookings", "POST", f.booking("alice", extra), nil), 400)
	}
	for _, url := range []string{"javascript:alert(1)", "file:///etc/passwd", "https://user:password@example.test", "relative"} {
		f.status(f.req("alice", "media", "POST", M{"title": "坏链接", "purpose": "client", "kind": "album", "url": url}, nil), 400)
	}
	f.status(f.req("alice", "media", "POST", M{"title": "空引用", "purpose": "sample", "kind": "album"}, nil), 400)
	for _, h := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"X-LumotionFlow-Request": ""}, {"Content-Type": "text/plain"}} {
		r := f.req("alice", "customers", "POST", M{"name": "跨站", "phone": "1"}, h)
		if r.code != 403 && r.code != 415 {
			t.Fatalf("unexpected %d", r.code)
		}
	}
}
func TestFixedWeeklyAndFlexibleAvailability(t *testing.T) {
	f := newFixture(t)
	weekly := M{}
	for i := 0; i < 7; i++ {
		weekly[fmt.Sprint(i)] = []any{}
	}
	weekly["3"] = []any{M{"start": "09:30", "end": "11:30"}, M{"start": "14:00", "end": "17:15"}}
	a := M{"mode": "weekly", "weekly": weekly, "overrides": []any{M{"date": "2026-12-24", "slots": []any{M{"start": "19:15", "end": "21:00"}}}}}
	route := "members/" + f.ids["alice"]
	f.status(f.req("alice", route, "PATCH", M{"availability": a}, nil), 200)
	f.status(f.req("bob", route, "PATCH", M{"availability": a}, nil), 403)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-23T11:00", "end": "2026-12-23T14:30"}), nil), 409)
	fields := f.booking("alice", M{"start": "2026-12-23T09:30", "end": "2026-12-23T11:30"})
	b := f.req("alice", "bookings", "POST", fields, nil)
	f.status(b, 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-24T19:15", "end": "2026-12-24T20:00"}), nil), 200)
	a["mode"] = "dates"
	f.status(f.req("alice", route, "PATCH", M{"availability": a}, nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-30T09:30", "end": "2026-12-30T11:00"}), nil), 409)
	f.status(f.req("alice", "bookings/"+s(b.body, "id"), "PATCH", merge(fields, M{"notes": "关闭排班仍可改备注"}), nil), 200)
	a["mode"] = "weekly"
	f.status(f.req("alice", route, "PATCH", M{"availability": a}, nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-30T09:30", "end": "2026-12-30T11:00"}), nil), 200)
	weekly["3"] = []any{M{"start": "09:00", "end": "12:00"}, M{"start": "10:00", "end": "13:00"}}
	f.status(f.req("alice", route, "PATCH", M{"availability": a}, nil), 400)
	for _, value := range []M{{"mode": "unknown"}, {"overrides": []any{M{"date": "2026-02-30", "slots": []any{}}}}} {
		f.status(f.req("alice", route, "PATCH", M{"availability": value}, nil), 400)
	}
}
func TestWeekendAndDatesOnlyDefaults(t *testing.T) {
	f := newFixture(t)
	route := "members/" + f.ids["alice"]
	f.status(f.req("alice", route, "PATCH", M{"availability": M{"days": []any{0, 6}, "start": "10:00", "end": "18:00"}}, nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 409)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-26T10:30", "end": "2026-12-26T12:00"}), nil), 200)
	f.status(f.req("alice", route, "PATCH", M{"availability": M{"mode": "dates"}}, nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-27T10:30", "end": "2026-12-27T12:00"}), nil), 409)
}
func TestServerQuotesAndSnapshotPersistence(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "packages", "POST", packageData(nil), nil), 403)
	p := f.req("reception", "packages", "POST", packageData(nil), nil)
	f.status(p, 200)
	pricing := M{"mode": "package", "packageId": p.body["id"], "unitPriceCents": 1, "totalCents": 1, "extraPhotos": 2}
	fields := f.booking("alice", M{"pricing": pricing})
	b := f.req("alice", "bookings", "POST", fields, nil)
	f.status(b, 200)
	bid := s(b.body, "id")
	saved := f.snapshot().Bookings[0]
	eq(t, n(obj(saved["pricing"]), "totalCents"), 75900)
	f.status(f.req("admin", "packages/"+s(p.body, "id"), "PATCH", packageData(M{"priceCents": 99900}), nil), 200)
	f.status(f.req("alice", "bookings/"+bid, "PATCH", merge(fields, M{"pricing": saved["pricing"], "notes": "保留报价"}), nil), 200)
	eq(t, n(obj(f.snapshot().Bookings[0]["pricing"]), "totalCents"), 75900)
	f.status(f.req("alice", "bookings/"+bid, "PATCH", merge(fields, M{"pricing": M{"mode": "package", "packageId": p.body["id"], "extraPhotos": 3}}), nil), 200)
	saved = f.snapshot().Bookings[0]
	eq(t, n(obj(saved["pricing"]), "totalCents"), 78900)
	f.status(f.req("admin", "packages/"+s(p.body, "id"), "DELETE", M{}, nil), 200)
	f.status(f.req("alice", "bookings/"+bid, "PATCH", merge(fields, M{"pricing": saved["pricing"]}), nil), 200)
	f.status(f.req("alice", "bookings/"+bid, "PATCH", merge(fields, M{"pricing": M{"mode": "per_photo", "unitPriceCents": 1999, "quantity": 7}}), nil), 200)
	eq(t, n(obj(f.snapshot().Bookings[0]["pricing"]), "totalCents"), 13993)
	f.status(f.req("admin", "packages", "POST", packageData(M{"priceCents": 19.99}), nil), 400)
}

const tinyPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXioAAAAASUVORK5CYII="

func TestImagesContactsAndCompleteBackup(t *testing.T) {
	f := newFixture(t)
	c := f.req("alice", "customers", "POST", M{"name": "客户", "wechat": "wx_pic", "avatar": tinyPNG, "referenceImages": []any{M{"dataUrl": tinyPNG, "caption": "识别备注"}}}, nil)
	f.status(c, 200)
	record := f.snapshot().Customers[0]
	ref := obj(record["avatar"])
	route := "customer-images/" + s(record, "id") + "/" + s(ref, "id")
	image := f.req("alice", route, "GET", nil, nil)
	f.status(image, 200)
	eq(t, image.headers.Get("Content-Type"), "image/png")
	f.status(f.req("bob", route, "GET", nil, nil), 403)
	f.status(f.req("bob", "customers", "POST", M{"name": "借用", "wechat": "wx", "avatar": ref}, nil), 403)
	f.status(f.req("alice", "customers", "POST", M{"name": "坏图片", "phone": "1", "avatar": "data:image/svg+xml;base64,PHN2Zy8+"}, nil), 400)
	f.status(f.req("alice", "customers", "POST", M{"name": "坏图片", "phone": "1", "referenceImages": []any{nil}}, nil), 400)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	fresh := Images{dir: filepath.Join(t.TempDir(), "images")}
	fresh.restore(validateBackup(backup.body), backup.body["imageFiles"])
	if !bytes.Equal(fresh.read(ref), image.raw) {
		t.Fatal("image changed")
	}
	expectError(t, 400, func() { fresh.restore(validateBackup(backup.body), M{}) })
	f.status(f.req("alice", "customers/"+s(record, "id"), "PATCH", merge(record, M{"avatar": nil, "referenceImages": []any{}}), nil), 200)
	f.status(f.req("alice", route, "GET", nil, nil), 404)
}
func TestPackageExportsRetainPrivateDataAndExternalDocumentLink(t *testing.T) {
	f := newFixture(t)
	p := f.req("admin", "packages", "POST", packageData(M{"cover": tinyPNG, "serviceNotes": "服装提前沟通", "feishuUrl": "https://studio.feishu.cn/docx/test"}), nil)
	f.status(p, 200)
	saved := find(f.snapshot().Packages, s(p.body, "id"))
	eq(t, s(saved, "feishuUrl"), "https://studio.feishu.cn/docx/test")
	f.status(f.req("admin", "packages/"+s(p.body, "id"), "PATCH", packageData(nil), nil), 200)
	eq(t, s(find(f.snapshot().Packages, s(p.body, "id")), "feishuUrl"), "https://studio.feishu.cn/docx/test")
	f.status(f.req("alice", "shares", "POST", M{"title": "旧客户端"}, nil), 410)
	eq(t, len(f.snapshot().Shares), 0)
	for _, bad := range []string{"http://studio.feishu.cn/docx/a", "javascript:alert(1)", "https://feishu.cn.evil.test/docx/a", "https://me:secret@studio.feishu.cn/docx/a", "https://studio.feishu.cn:8080/docx/a", "https://studio.feishu.cn/"} {
		f.status(f.req("admin", "packages", "POST", packageData(M{"feishuUrl": bad}), nil), 400)
	}
	backup := f.req("admin", "backup", "GET", nil, nil).body
	restored := validateBackup(backup)
	eq(t, s(find(restored.Packages, s(p.body, "id")), "feishuUrl"), "https://studio.feishu.cn/docx/test")
	f.status(f.req("admin", "restore", "POST", M{"backup": backup, "confirm": "恢复备份"}, nil), 200)
	eq(t, len(f.snapshot().Packages), 1)
	for _, originals := range []any{-1, 1.5, "30", 100001} {
		f.status(f.req("admin", "packages", "POST", packageData(M{"originalPhotos": originals}), nil), 400)
	}
	f.status(f.req("admin", "packages", "POST", packageData(M{"notices": strings.Repeat("长", 4001)}), nil), 400)
}
func TestPaymentsRevenueScopesAndCancellation(t *testing.T) {
	f := newFixture(t)
	p := f.req("admin", "packages", "POST", packageData(nil), nil)
	pricing := M{"mode": "package", "packageId": p.body["id"]}
	a := f.req("alice", "bookings", "POST", f.booking("alice", M{"pricing": pricing, "status": "completed"}), nil)
	b := f.req("admin", "bookings", "POST", f.booking("bob", M{"pricing": pricing}), nil)
	f.status(a, 200)
	f.status(b, 200)
	aid, bid := s(a.body, "id"), s(b.body, "id")
	pay := func(id, kind, date string, amount int) M {
		return M{"bookingId": id, "type": kind, "date": date, "amountCents": amount}
	}
	for _, v := range []M{pay(aid, "receipt", "2026-12-22", 20000), pay(aid, "receipt", "2026-12-23", 49900), pay(bid, "receipt", "2026-12-23", 10000), pay(aid, "refund", "2026-12-24", 5000)} {
		f.status(f.req("reception", "payments", "POST", v, nil), 200)
	}
	stats := f.req("admin", "revenue?from=2026-12-23&to=2026-12-23", "GET", nil, nil)
	f.status(stats, 200)
	total := obj(stats.body["total"])
	eq(t, n(total, "bookedCents"), 139800)
	eq(t, n(total, "completedCents"), 69900)
	eq(t, n(total, "netCents"), 59900)
	own := f.req("alice", "revenue", "GET", nil, nil)
	eq(t, len(arr(own.body["rows"])), 1)
	eq(t, n(obj(own.body["total"]), "netCents"), 64900)
	eq(t, len(arr(f.req("bob", "state", "GET", nil, nil).body["payments"])), 1)
	f.status(f.req("alice", "payments", "POST", pay(aid, "receipt", "2026-12-23", 1), nil), 403)
	for _, amount := range []any{0, -1, 0.1, 100000001} {
		f.status(f.req("admin", "payments", "POST", merge(pay(aid, "receipt", "2026-12-23", 1), M{"amountCents": amount}), nil), 400)
	}
	f.status(f.req("admin", "payments", "POST", pay(aid, "refund", "2026-12-23", 70000), nil), 400)
	f.status(f.req("admin", "bookings/"+aid, "DELETE", M{}, nil), 409)
	f.status(f.req("admin", "bookings/"+aid, "PATCH", f.booking("bob", M{"pricing": pricing}), nil), 409)
	f.status(f.req("admin", "bookings/"+aid, "PATCH", f.booking("alice", M{"pricing": pricing, "status": "cancelled"}), nil), 200)
	total = obj(f.req("admin", "revenue", "GET", nil, nil).body["total"])
	eq(t, n(total, "netCents"), 74900)
	eq(t, n(total, "bookedCents"), 69900)
	total = obj(f.req("admin", "revenue?from=2026-12-24&to=2026-12-24", "GET", nil, nil).body["total"])
	eq(t, n(total, "netCents"), -5000)
	f.status(f.req("admin", "revenue?from=2026-02-30", "GET", nil, nil), 400)
	f.status(f.req("admin", "revenue?from=2026-12-25&to=2026-12-01", "GET", nil, nil), 400)
}
func TestMakeupAssistantTasksAndConflicts(t *testing.T) {
	f := newFixture(t)
	for _, role := range []string{"makeup", "assistant"} {
		r := f.req("admin", "members", "POST", memberData(role, role), nil)
		f.status(r, 200)
		f.ids[role] = s(r.body, "id")
	}
	c := f.req("admin", "customers", "POST", M{"name": "保密客户", "phone": "13800138000"}, nil)
	fields := M{"makeupArtistId": f.ids["makeup"], "assistantIds": []any{f.ids["assistant"]}, "customerId": c.body["id"], "crewNotes": "提前半小时到场准备"}
	b := f.req("admin", "bookings", "POST", f.booking("alice", fields), nil)
	f.status(b, 200)
	for _, role := range []string{"makeup", "assistant"} {
		state := f.req(role, "state", "GET", nil, nil).body
		eq(t, len(arr(state["customers"])), 0)
		eq(t, len(arr(state["payments"])), 0)
		task := obj(arr(state["bookings"])[0])
		eq(t, task["assigned"], true)
		eq(t, task["editable"], false)
		eq(t, task["notes"], "提前半小时到场准备")
		eq(t, task["location"], "秘密地点")
		if task["pricing"] != nil || task["customerId"] != nil || task["crewNotes"] != nil {
			t.Fatal("private data leaked")
		}
		f.status(f.req(role, "revenue", "GET", nil, nil), 403)
		f.status(f.req(role, "bookings/"+s(b.body, "id"), "DELETE", M{}, nil), 403)
		f.status(f.req(role, "customers", "POST", M{"name": "无权新增", "phone": "1"}, nil), 403)
		f.status(f.req(role, "shares", "POST", M{}, nil), 403)
	}
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"makeupArtistId": f.ids["makeup"]}), nil), 409)
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"assistantIds": []any{f.ids["assistant"]}}), nil), 409)
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"makeupArtistId": f.ids["assistant"]}), nil), 400)
	f.status(f.req("admin", "bookings/"+s(b.body, "id"), "PATCH", f.booking("alice", merge(fields, M{"status": "cancelled"})), nil), 200)
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", fields), nil), 200)
}
func TestBackupRestoreValidationAndTransactionalRollback(t *testing.T) {
	f := newFixture(t)
	b := f.req("alice", "bookings", "POST", f.booking("alice", nil), nil)
	f.status(b, 200)
	backup := f.req("admin", "backup", "GET", nil, nil).body
	f.status(f.req("alice", "customers", "POST", M{"name": "覆盖客户", "wechat": "wx"}, nil), 200)
	rev := f.snapshot().Revision
	f.status(f.req("admin", "restore", "POST", M{"backup": backup, "confirm": "恢复备份"}, nil), 200)
	eq(t, f.snapshot().Revision, rev+1)
	eq(t, len(f.snapshot().Customers), 0)
	broken := clone(backup)
	obj(arr(broken["bookings"])[0])["customerId"] = "missing"
	f.status(f.req("admin", "restore", "POST", M{"backup": broken, "confirm": "恢复备份"}, nil), 400)
	overlap := clone(backup)
	overlap["bookings"] = append(arr(overlap["bookings"]), merge(obj(arr(overlap["bookings"])[0]), M{"id": "overlap"}))
	f.status(f.req("admin", "restore", "POST", M{"backup": overlap, "confirm": "恢复备份"}, nil), 400)
	before := f.snapshot()
	_, e := f.store.change(fmt.Sprint(before.Revision), func(st *State) { st.Bookings[0]["customerId"] = "missing" })
	if e == nil {
		t.Fatal("foreign key accepted")
	}
	eq(t, f.snapshot(), before)
	rawOld := clone(backup)
	rawOld["schema"] = 1
	if catch(func() { validateBackup(rawOld) }) == nil {
		t.Fatal("unsupported backup accepted")
	}

}
func TestRevisionAndConcurrentWriters(t *testing.T) {
	f := newFixture(t)
	rev := f.snapshot().Revision
	headers := map[string]string{"If-Match": fmt.Sprint(rev)}
	f.status(f.req("alice", "customers", "POST", M{"name": "新版本", "phone": "1"}, nil), 200)
	f.status(f.req("alice", "customers", "POST", M{"name": "旧版本", "phone": "1"}, headers), 409)
	second, e := openStore(f.store.dir)
	if e != nil {
		t.Fatal(e)
	}
	defer second.db.Close()
	rev = f.snapshot().Revision
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, store := range []*Store{f.store, second} {
		wg.Add(1)
		go func(store *Store) {
			defer wg.Done()
			_, err := store.change(fmt.Sprint(rev), func(st *State) { st.Settings = M{"publicBaseUrl": "https://example.test"} })
			errs <- err
		}(store)
	}
	wg.Wait()
	close(errs)
	success, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else if a, ok := e.(appError); ok && a.Status == 409 {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	eq(t, success, 1)
	eq(t, conflicts, 1)
	eq(t, f.snapshot().Revision, rev+1)
}
func TestCrewConfirmationWorkflow(t *testing.T) {
	f := newFixture(t)
	m := f.req("admin", "members", "POST", memberData("makeup", "makeup"), nil)
	f.status(m, 200)
	fields := f.booking("alice", M{"makeupArtistId": m.body["id"]})
	created := f.req("reception", "bookings", "POST", fields, nil)
	f.status(created, 200)
	id := s(created.body, "id")
	route := "bookings/" + id
	eq(t, s(find(f.snapshot().Bookings, id), "status"), "pending")
	f.status(f.req("reception", route, "PATCH", M{"action": "confirm"}, nil), 403)
	f.status(f.req("bob", route, "PATCH", M{"action": "confirm"}, nil), 403)
	f.status(f.req("reception", route, "PATCH", merge(fields, M{"status": "confirmed"}), nil), 200)
	eq(t, len(awaiting(find(f.snapshot().Bookings, id))), 2)
	f.status(f.req("alice", route, "PATCH", M{"action": "confirm"}, nil), 200)
	eq(t, s(find(f.snapshot().Bookings, id), "status"), "pending")
	// Makeup may confirm without accessing the customer's contacts or financial fields.
	visible := f.req("makeup", "state", "GET", nil, nil)
	f.status(visible, 200)
	view := obj(arr(visible.body["bookings"])[0])
	eq(t, yes(view, "canConfirm"), true)
	if _, ok := view["pricing"]; ok {
		t.Fatal("makeup received pricing")
	}
	f.status(f.req("makeup", route, "PATCH", M{"action": "confirm"}, nil), 200)
	eq(t, s(find(f.snapshot().Bookings, id), "status"), "confirmed")
	f.status(f.req("makeup", route, "PATCH", M{"action": "confirm"}, nil), 403)
	backup := f.req("admin", "backup", "GET", nil, nil).body
	restored := validateBackup(backup)
	eq(t, confirmationState(find(restored.Bookings, id)), confirmationState(find(f.snapshot().Bookings, id)))
	// Rescheduling by reception resets both confirmations; ordinary notes do not.
	fields = merge(fields, M{"start": "2026-12-23T13:00", "end": "2026-12-23T14:00"})
	f.status(f.req("reception", route, "PATCH", fields, nil), 200)
	eq(t, len(awaiting(find(f.snapshot().Bookings, id))), 2)
	f.status(f.req("alice", route, "PATCH", merge(fields, M{"notes": "核对备注"}), nil), 200)
	eq(t, len(awaiting(find(f.snapshot().Bookings, id))), 2)
	f.status(f.req("reception", route, "PATCH", merge(fields, M{"status": "completed"}), nil), 409)
	// A photographer creating their own appointment confirms only their own participation.
	own := f.req("bob", "bookings", "POST", f.booking("bob", M{"status": "pending"}), nil)
	f.status(own, 200)
	eq(t, s(find(f.snapshot().Bookings, s(own.body, "id")), "status"), "confirmed")
	// Adding a makeup artist subsequently requests their confirmation.
	f.status(f.req("bob", "bookings/"+s(own.body, "id"), "PATCH", f.booking("bob", M{"makeupArtistId": m.body["id"]}), nil), 200)
	eq(t, len(awaiting(find(f.snapshot().Bookings, s(own.body, "id")))), 1)
}

func TestBookingFeeModes(t *testing.T) {
	f := newFixture(t)
	p := f.req("admin", "packages", "POST", packageData(nil), nil)
	f.status(p, 200)
	for _, v := range []struct {
		price M
		total int64
	}{
		{M{"mode": "custom", "unitPriceCents": 12345}, 12345},
		{M{"mode": "mutual"}, 0},
		{M{"mode": "per_photo", "unitPriceCents": 2000, "quantity": 3}, 6000},
		{M{"mode": "package", "packageId": p.body["id"], "extraPhotos": 2, "extraPhotoPriceCents": 4500}, 78900},
	} {
		b := f.req("alice", "bookings", "POST", f.booking("alice", M{"pricing": v.price}), nil)
		f.status(b, 200)
		id := s(b.body, "id")
		saved := find(f.snapshot().Bookings, id)
		eq(t, n(obj(saved["pricing"]), "totalCents"), v.total)
		backup := f.req("admin", "backup", "GET", nil, nil).body
		restored := validateBackup(backup)
		eq(t, n(obj(find(restored.Bookings, id)["pricing"]), "totalCents"), v.total)
		f.status(f.req("alice", "bookings/"+id, "DELETE", M{}, nil), 200)
	}
}
