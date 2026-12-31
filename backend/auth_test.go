package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"
	"time"
)

type accountFixture struct {
	f      *fixture
	client *http.Client
}

func newAccountFixture(t *testing.T) *accountFixture {
	f := newFixture(t)
	f.app.testIdentity = false
	f.app.DevUser = "admin"
	jar, _ := cookiejar.New(nil)
	return &accountFixture{f: f, client: &http.Client{Jar: jar}}
}
func (f *accountFixture) request(method, route string, b M) response {
	return f.withClient(f.client, method, route, b)
}
func (f *accountFixture) withClient(client *http.Client, method, route string, b M) response {
	var raw io.Reader
	if b != nil {
		raw = strings.NewReader(jsonText(b))
	}
	r, e := http.NewRequest(method, f.f.server.URL+prefix+"/api/"+route, raw)
	if e != nil {
		f.f.t.Fatal(e)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-LumotionFlow-Request", "1")
	r.Header.Set("If-Match", jsonText(f.f.snapshot().Revision))
	res, e := client.Do(r)
	if e != nil {
		f.f.t.Fatal(e)
	}
	defer res.Body.Close()
	data, e := io.ReadAll(res.Body)
	if e != nil {
		f.f.t.Fatal(e)
	}
	out := M{}
	json.Unmarshal(data, &out)
	return response{code: res.StatusCode, body: out, raw: data, headers: res.Header}
}
func (f *accountFixture) setup() {
	f.f.status(f.request("POST", "auth/setup", M{"name": "Studio admin", "username": "owner", "password": "Test-admin-2026!"}), 200)
}
func (f *accountFixture) state() M {
	r := f.request("GET", "state", nil)
	f.f.status(r, 200)
	return r.body
}

func TestIndependentAccountLifecycle(t *testing.T) {
	f := newAccountFixture(t)
	f.f.status(f.request("GET", "state", nil), 401)
	// Both production NAS headers and the dev-user flag must not bypass login.
	f.f.status(f.f.req("admin", "state", "GET", nil, nil), 401)
	eq(t, yes(f.request("GET", "auth/status", nil).body, "setupRequired"), true)
	f.setup()
	st := f.state()
	eq(t, s(obj(st["user"]), "role"), "admin")
	if len(arr(st["members"])) != 4 {
		t.Fatal("setup lost existing personnel")
	}
	eq(t, yes(f.request("GET", "auth/status", nil).body, "setupRequired"), false)
	f.f.status(f.request("POST", "auth/setup", M{"name": "Other", "username": "second", "password": "Test-admin-2026!"}), 409)
	f.f.status(f.request("POST", "members", M{"name": "No login person", "role": "assistant", "active": true, "availability": M{"mode": "dates"}}), 200)
	id := f.f.ids["alice"]
	f.f.status(f.request("POST", "accounts/"+id, M{"username": "alice-login", "password": "Alice-test-2026!", "enabled": true}), 200)
	state := f.state()
	if bytes.Contains([]byte(jsonText(state)), []byte("password_hash")) || bytes.Contains([]byte(jsonText(state)), []byte("Alice-test")) {
		t.Fatal("credential leaked in state")
	}
	backup := f.request("GET", "backup", nil)
	f.f.status(backup, 200)
	if strings.Contains(string(backup.raw), "password_hash") || strings.Contains(string(backup.raw), "Alice-test") || strings.Contains(string(backup.raw), "app_sessions") {
		t.Fatal("credential leaked in backup")
	}
	jar, _ := cookiejar.New(nil)
	alice := &http.Client{Jar: jar}
	f.f.status(f.withClient(alice, "POST", "auth/login", M{"username": "alice-login", "password": "wrong"}), 401)
	f.f.status(f.withClient(alice, "POST", "auth/login", M{"username": "ALICE-LOGIN", "password": "Alice-test-2026!"}), 200)
	u := obj(f.withClient(alice, "GET", "state", nil).body["user"])
	eq(t, s(u, "role"), "photographer")
	eq(t, u["memberId"], id)
	f.f.status(f.withClient(alice, "POST", "accounts/"+f.f.ids["bob"], M{"username": "hijack", "password": "Hijack-test-2026!"}), 403)
	f.f.status(f.withClient(alice, "POST", "accounts/"+id, M{"currentPassword": "wrong", "password": "Changed-test-2026!"}), 403)
	f.f.status(f.withClient(alice, "POST", "accounts/"+id, M{"currentPassword": "Alice-test-2026!", "password": "Changed-test-2026!"}), 200)
	f.f.status(f.withClient(alice, "GET", "state", nil), 401)
	f.f.status(f.withClient(alice, "POST", "auth/login", M{"username": "alice-login", "password": "Alice-test-2026!"}), 401)
	f.f.status(f.withClient(alice, "POST", "auth/login", M{"username": "alice-login", "password": "Changed-test-2026!"}), 200)
	f.f.status(f.request("POST", "accounts/"+id, M{"username": "alice-login", "enabled": false}), 200)
	f.f.status(f.withClient(alice, "GET", "state", nil), 401)
	f.f.status(f.withClient(alice, "POST", "auth/login", M{"username": "alice-login", "password": "Changed-test-2026!"}), 401)
	f.f.status(f.request("POST", "auth/logout", M{}), 200)
	f.f.status(f.request("GET", "state", nil), 401)
}

func TestAccountCookieProtectionAndLastAdmin(t *testing.T) {
	f := newAccountFixture(t)
	f.setup()
	state := f.state()
	id := s(obj(state["user"]), "memberId")
	f.f.status(f.request("POST", "accounts/"+id, M{"currentPassword": "Test-admin-2026!", "enabled": false}), 409)
	m := find(f.f.snapshot().Members, id)
	f.f.status(f.request("PATCH", "members/"+id, merge(m, M{"active": false})), 409)
	f.f.status(f.request("PATCH", "members/"+id, merge(m, M{"role": "photographer"})), 409)
	f.f.status(f.request("POST", "accounts/"+f.f.ids["bob"], M{"username": "owner", "password": "Other-test-2026!"}), 409)
	f.f.status(f.request("POST", "accounts/"+f.f.ids["bob"], M{"username": "bob-account", "password": "Seven7!"}), 400)
	f.f.status(f.request("POST", "accounts/"+f.f.ids["bob"], M{"username": "bob-account", "password": "Eight88!"}), 200)
	req, _ := http.NewRequest("POST", f.f.server.URL+prefix+"/api/auth/login", strings.NewReader(`{"username":"owner","password":"Test-admin-2026!"}`))
	req.Header.Set("X-LumotionFlow-Request", "1")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	eq(t, res.StatusCode, 403)
	req, _ = http.NewRequest("POST", f.f.server.URL+prefix+"/api/auth/login", strings.NewReader(`{"username":"owner","password":"Test-admin-2026!"}`))
	req.Header.Set("X-LumotionFlow-Request", "1")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	res, e = http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if len(res.Cookies()) != 1 {
		t.Fatal("missing session cookie")
	}
	c := res.Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != prefix {
		t.Fatal("unsafe cookie", c)
	}
	// Retired catalog handler cannot log in or bootstrap an account.
	f.f.status(f.f.at(f.f.server.URL+"/not-an-app"+"/api/auth/setup", "admin", "POST", M{}, nil), 404)
}

func TestFirstAccountRaceAndNASBootstrap(t *testing.T) {
	f := newAccountFixture(t)
	f.f.app.DevUser = ""
	f.f.status(f.request("POST", "auth/setup", M{"name": "admin", "username": "owner", "password": "Test-admin-2026!"}), 403)
	f.f.app.DevUser = "admin"
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, name := range []string{"first", "second"} {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			codes <- f.request("POST", "auth/setup", M{"name": name, "username": name, "password": "Race-test-2026!"}).code
		}(name)
	}
	wg.Wait()
	close(codes)
	success := 0
	for code := range codes {
		if code == 200 {
			success++
		} else if code != 409 {
			t.Fatal(code)
		}
	}
	eq(t, success, 1)
	var count int
	must(f.f.store.db.QueryRow("SELECT count(*) FROM app_accounts").Scan(&count))
	eq(t, count, 1)
}

func TestFreshNASBootstrapStillRequiresSystemAdmin(t *testing.T) {
	f := newAccountFixture(t)
	current := f.f.snapshot()
	_, err := f.f.store.change(jsonText(current.Revision), func(st *State) { st.Members = nil })
	must(err)
	f.f.app.DevUser = ""
	f.f.status(f.request("POST", "auth/setup", M{"name": "first", "username": "first", "password": "Valid-test-2026!"}), 403)
	f.f.status(f.f.req("admin", "auth/setup", "POST", M{"name": "owner", "username": "owner", "password": "Valid-test-2026!"}, nil), 200)
}

func TestCrewAvailabilityAndOwnScheduling(t *testing.T) {
	f := newFixture(t)
	for _, role := range []string{"makeup", "assistant"} {
		r := f.req("admin", "members", "POST", memberData(role, role), nil)
		f.status(r, 200)
		id := s(r.body, "id")
		f.status(f.req(role, "members/"+id, "PATCH", M{"availability": M{"mode": "dates", "weekly": M{}, "overrides": []any{M{"date": "2026-12-23", "slots": []any{M{"start": "14:00", "end": "17:00"}}}}}}, nil), 200)
		f.status(f.req("bob", "members/"+id, "PATCH", M{"availability": M{"mode": "dates"}}, nil), 403)
		f.status(f.req("admin", "members/"+id, "PATCH", M{"availability": find(f.snapshot().Members, id)["availability"]}, nil), 200)
		f.status(f.req("reception", "members/"+id, "PATCH", M{"availability": find(f.snapshot().Members, id)["availability"]}, nil), 200)

		extra := M{"makeupArtistId": id}
		if role == "assistant" {
			extra = M{"assistantIds": []any{id}}
		}
		f.status(f.req("admin", "bookings", "POST", f.booking("alice", extra), nil), 409)
	}
}

func TestAccountSessionPersistsAndExpires(t *testing.T) {
	f := newAccountFixture(t)
	f.setup()
	id := s(obj(f.state()["user"]), "memberId")
	var encoded string
	must(f.f.store.db.QueryRow("SELECT password_hash FROM app_accounts WHERE member_id=?", id).Scan(&encoded))
	if strings.Contains(encoded, "Test-admin") || !validPassword("Test-admin-2026!", encoded) {
		t.Fatal("invalid password storage")
	}
	dir := f.f.store.dir
	must(f.f.store.db.Close())
	reopened, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.db.Close()
	f.f.store = reopened
	f.f.app.Store = reopened
	f.f.status(f.request("GET", "state", nil), 200)
	_, e = reopened.db.Exec("UPDATE app_sessions SET expires_at=0")
	must(e)
	f.f.status(f.request("GET", "state", nil), 401)
	f.f.app.Auth.count = 40
	f.f.app.Auth.since = time.Now()
	f.f.status(f.request("POST", "auth/login", M{"username": "owner", "password": "Test-admin-2026!"}), 429)
}
