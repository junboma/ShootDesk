package main

import (
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Avoid fixture.req's own full-state read so this exercises the HTTP adapter's
// preflight purpose, not test preparation.
func preflightWrite(a *App, method, route, user string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, prefix+"/api/"+route, body)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-LumotionFlow-Request", "1")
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
	w := httptest.NewRecorder()
	a.private().ServeHTTP(w, r)
	return w
}

func TestWritePreflightDoesNotDecodeUnrelatedBusinessCollections(t *testing.T) {
	f := newFixture(t)
	revision := fmt.Sprint(f.snapshot().Revision)
	_, err := f.store.db.Exec("DROP TABLE staffWorkflows")
	must(err)
	for _, method := range []string{"POST", "PATCH", "DELETE"} {
		eq(t, preflightWrite(f.app, method, "customers", "", strings.NewReader(`{}`), nil).Code, 401)
		eq(t, preflightWrite(f.app, method, "customers", "admin", strings.NewReader(`{}`), map[string]string{"Sec-Fetch-Site": "cross-site"}).Code, 403)
		eq(t, preflightWrite(f.app, method, "customers", "admin", strings.NewReader(`broken-json`), nil).Code, 400)
	}
	// The complete business state is still required inside the write transaction.
	// A broken collection must never be replaced with an empty partial snapshot.
	w := preflightWrite(f.app, "PATCH", "settings", "admin", strings.NewReader(`{"amapCity":"must not commit"}`), map[string]string{"If-Match": revision})
	eq(t, w.Code, 500)
	st, err := f.store.configuredToolSnapshot()
	must(err)
	eq(t, fmt.Sprint(st.Revision), revision)
	if s(st.Settings, "amapCity") == "must not commit" {
		t.Fatal("partial preflight state overwrote business data")
	}
	// Upload preflight retains its original complete relationship snapshot.
	eq(t, preflightWrite(f.app, "POST", "gallery-files", "admin", strings.NewReader(`{}`), nil).Code, 500)
}

type preflightTransitionReader struct {
	read   io.Reader
	before func()
}

func (r *preflightTransitionReader) Read(p []byte) (int, error) {
	if r.before != nil {
		fn := r.before
		r.before = nil
		fn()
	}
	return r.read.Read(p)
}

func TestWritePreflightDoesNotReplaceTransactionIdentityOrRevisionCheck(t *testing.T) {
	for _, transition := range []string{"disable", "version", "delete-session", "role", "revision"} {
		t.Run(transition, func(t *testing.T) {
			f := newAccountFixture(t)
			f.setup()
			before := f.f.snapshot()
			address, err := url.Parse(f.f.server.URL + prefix + "/")
			must(err)
			cookies := f.client.Jar.Cookies(address)
			if len(cookies) != 1 {
				t.Fatal("expected a business session")
			}
			var member string
			must(f.f.store.db.QueryRow("SELECT member_id FROM app_accounts WHERE username='owner'").Scan(&member))
			reader := &preflightTransitionReader{read: strings.NewReader(`{"amapCity":"must not commit"}`), before: func() {
				var query string
				switch transition {
				case "disable":
					query = "UPDATE app_accounts SET enabled=0 WHERE username='owner'"
				case "version":
					query = "UPDATE app_accounts SET version=version+1 WHERE username='owner'"
				case "delete-session":
					query = "DELETE FROM app_sessions"
				case "role":
					query = "UPDATE members SET payload=json_set(payload,'$.role','photographer') WHERE id='" + member + "'"
				case "revision":
					query = "UPDATE studio_meta SET revision=revision+1 WHERE id=1"
				}
				_, err := f.f.store.db.Exec(query)
				must(err)
			}}
			w := preflightWrite(f.f.app, "PATCH", "settings", "", reader, map[string]string{"Cookie": cookies[0].String(), "If-Match": fmt.Sprint(before.Revision)})
			want := 401
			if transition == "role" {
				want = 403
			}
			if transition == "revision" {
				want = 200
			}
			if w.Code != want {
				t.Fatalf("HTTP %d want %d: %s", w.Code, want, w.Body.String())
			}
			after := f.f.snapshot()
			if transition == "revision" {
				eq(t, s(after.Settings, "amapCity"), "must not commit")
			} else {
				eq(t, after.Settings, before.Settings)
			}
			eq(t, after.Customers, before.Customers)
		})
	}
}
