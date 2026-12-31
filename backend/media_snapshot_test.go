package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the real HTTP adapter without the fixture helper's full-state read.
func mediaRequest(a *App, method, route, user string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, prefix+"/api/"+route, nil)
	if user != "" {
		r.Header.Set("X-Trim-Userid", "1000")
		r.Header.Set("X-Trim-Username", user)
		if user == "admin" {
			r.Header.Set("X-Trim-Isadmin", "true")
		}
	}
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	a.private().ServeHTTP(w, r)
	return w
}

func TestMediaHTTPDoesNotReadUnrelatedCollections(t *testing.T) {
	f := newFixture(t)
	f.app.DevUser = "admin"
	root := t.TempDir()
	content := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	must(os.WriteFile(filepath.Join(root, "a.png"), content, 0600))
	ref := f.app.Images.put("data:image/png;base64," + base64.StdEncoding.EncodeToString(content))
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		st.Settings["galleryRoot"] = root
		st.Customers = []M{{"id": "client", "ownerId": f.ids["bob"], "avatar": ref}}
		st.Bookings = []M{merge(f.booking("alice", nil), M{"id": "shoot", "customerId": "client", "preparation": M{"referenceImages": []any{ref}}})}
		st.Media = []M{{"id": "album", "bookingId": "shoot", "kind": "folder", "path": root}}
		st.Packages = []M{{"id": "offer", "published": true, "cover": ref}}
	})
	must(err)
	for _, table := range []string{"staffWorkflows", "dailyIncome", "payments", "contracts", "contractTemplates", "contractExports"} {
		_, err = f.store.db.Exec("DROP TABLE " + table)
		must(err)
	}
	for _, tc := range []struct {
		route, user string
		want        int
	}{
		{"gallery?media=album&file=a.png", "alice", 200},
		{"gallery?media=album&file=a.png", "bob", 403},
		{"gallery?media=album&summary=1", "alice", 200},
		{"gallery", "admin", 200},
		{"gallery-albums", "admin", 200},
		{"booking-images/shoot/" + s(ref, "id"), "alice", 200},
		{"booking-images/shoot/" + s(ref, "id"), "bob", 403},
		{"customer-images/client/" + s(ref, "id"), "alice", 200},
		{"package-images/offer", "bob", 200},
		{"package-images/offer", "", 401},
		{"booking-images/missing/" + s(ref, "id"), "alice", 404},
	} {
		t.Run(tc.route+"/"+tc.user, func(t *testing.T) {
			w := mediaRequest(f.app, "GET", tc.route, tc.user, nil)
			if w.Code != tc.want {
				t.Fatalf("HTTP %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
			if tc.want == 200 && (strings.Contains(tc.route, "-images/") || strings.Contains(tc.route, "file=")) {
				eq(t, w.Body.Bytes(), content)
				eq(t, w.Header().Get("Content-Type"), "image/png")
			}
		})
	}
}

func TestGalleryRootHTTPNeedsOnlyIdentityAndSettings(t *testing.T) {
	f := newFixture(t)
	f.app.DevUser = "admin"
	root := t.TempDir()
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) { st.Settings["galleryRoot"] = root })
	must(err)
	for _, table := range []string{"payments", "booking_staff", "bookings", "media", "customers", "packages", "staffWorkflows", "dailyIncome", "contracts", "contractTemplates", "contractExports"} {
		_, err = f.store.db.Exec("DROP TABLE " + table)
		must(err)
	}
	w := mediaRequest(f.app, "GET", "gallery", "admin", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	eq(t, mediaRequest(f.app, "GET", "gallery", "alice", nil).Code, 403)
	eq(t, mediaRequest(f.app, "GET", "gallery", "", nil).Code, 401)
}

func TestMediaCachedHTTPRechecksIdentityBusinessAndNASPermissions(t *testing.T) {
	f := newFixture(t)
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	root := t.TempDir()
	content := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	full := filepath.Join(root, "a.png")
	must(os.WriteFile(full, content, 0600))
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		st.Settings["galleryRoot"] = root
		st.Bookings = []M{merge(f.booking("alice", nil), M{"id": "shoot"})}
		st.Media = []M{{"id": "album", "bookingId": "shoot", "kind": "folder", "path": root, "files": []any{"a.png"}}}
	})
	must(err)
	info, err := os.Stat(full)
	must(err)
	cache := filepath.Join(f.store.dir, "gallery-cache")
	must(os.MkdirAll(cache, 0700))
	must(os.WriteFile(filepath.Join(cache, mediaCacheKey(full, info, content)+"-thumb.jpg"), []byte("warm-preview"), 0600))
	granted, readable := true, true
	aclCalls := 0
	f.app.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			paths := []any{}
			if granted {
				paths = append(paths, root)
			}
			return M{"paths": paths}
		}
		eq(t, method, "trim.file.checkUserACL")
		eq(t, n(data, "uid"), int64(1000))
		aclCalls++
		rows := []any{}
		for _, path := range arr(data["path"]) {
			rows = append(rows, M{"path": path, "readable": path != full || readable})
		}
		return rows
	}
	route := "gallery?media=album&file=a.png&view=thumb"
	w := mediaRequest(f.app, "GET", route, "alice", nil)
	eq(t, w.Code, 200)
	eq(t, w.Body.String(), "warm-preview")
	headers := map[string]string{"If-None-Match": w.Header().Get("ETag")}
	before := aclCalls
	w = mediaRequest(f.app, "HEAD", route, "alice", nil)
	eq(t, w.Code, 200)
	eq(t, w.Body.Len(), 0)
	eq(t, mediaRequest(f.app, "GET", route, "alice", headers).Code, 304)
	if aclCalls <= before {
		t.Fatal("warm HEAD/conditional reads skipped current NAS ACL")
	}
	readable = false
	eq(t, mediaRequest(f.app, "HEAD", route, "alice", headers).Code, 403)
	eq(t, mediaRequest(f.app, "GET", route, "alice", headers).Code, 403)
	readable, granted = true, false
	eq(t, mediaRequest(f.app, "GET", route, "alice", headers).Code, 403)
	granted = true
	_, err = f.store.db.Exec(`UPDATE media SET payload=json_set(payload,'$.files',json('[]')) WHERE id='album'`)
	must(err)
	eq(t, mediaRequest(f.app, "GET", route, "alice", headers).Code, 403)
	_, err = f.store.db.Exec(`UPDATE media SET payload=json_remove(payload,'$.files') WHERE id='album'`)
	must(err)
	_, err = f.store.db.Exec(`UPDATE bookings SET payload=json_set(payload,'$.photographerId',?) WHERE id='shoot'`, f.ids["bob"])
	must(err)
	eq(t, mediaRequest(f.app, "GET", route, "alice", headers).Code, 403)
	eq(t, mediaRequest(f.app, "GET", route, "bob", headers).Code, 304)
	_, err = f.store.db.Exec(`UPDATE members SET payload=json_set(payload,'$.active',json('false')) WHERE id=?`, f.ids["bob"])
	must(err)
	eq(t, mediaRequest(f.app, "HEAD", route, "bob", headers).Code, 403)
}

func TestMediaSnapshotLoadsOnlyTargetAndRequiredRelationships(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		st.Customers = []M{{"id": "client"}, {"id": "unrelated"}}
		st.Bookings = []M{
			merge(f.booking("alice", nil), M{"id": "linked", "customerId": "client"}),
			merge(f.booking("alice", nil), M{"id": "same-person", "customerId": "client"}),
			merge(f.booking("bob", nil), M{"id": "unrelated", "customerId": "unrelated"}),
		}
		st.Media = []M{{"id": "target", "bookingId": "linked"}, {"id": "unrelated", "bookingId": "unrelated"}}
		st.Packages = []M{{"id": "target"}, {"id": "unrelated"}}
	})
	must(err)
	st, err := f.store.mediaSnapshot(mediaRead{kind: "gallery", id: "target"})
	must(err)
	eq(t, len(st.Media), 1)
	eq(t, s(st.Media[0], "id"), "target")
	eq(t, len(st.Bookings), 1)
	eq(t, s(st.Bookings[0], "id"), "linked")
	eq(t, len(st.Customers)+len(st.Payments)+len(st.Contracts)+len(st.StaffWorkflows), 0)
	st, err = f.store.mediaSnapshot(mediaRead{kind: "customer-images", id: "client"})
	must(err)
	eq(t, len(st.Customers), 1)
	eq(t, st.Bookings, []M{{"photographerId": f.ids["alice"], "customerId": "client"}})
	if !customerAccess(st, User{Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: f.ids["alice"]}, st.Customers[0]) || customerAccess(st, User{Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: f.ids["bob"]}, st.Customers[0]) {
		t.Fatal("targeted customer relationships changed business access")
	}
	st, err = f.store.mediaSnapshot(mediaRead{kind: "package-images", id: "target"})
	must(err)
	eq(t, len(st.Packages), 1)
	eq(t, s(st.Packages[0], "id"), "target")
}

func TestMediaHTTPRevalidatesRealAccountSession(t *testing.T) {
	af := newAccountFixture(t)
	af.setup()
	f := af.f
	content := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	ref := f.app.Images.put("data:image/png;base64," + base64.StdEncoding.EncodeToString(content))
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		st.Packages = []M{{"id": "offer", "published": false, "cover": ref}}
	})
	must(err)
	request := func() int {
		t.Helper()
		r, err := http.NewRequest("GET", f.server.URL+prefix+"/api/package-images/offer", nil)
		must(err)
		res, err := af.client.Do(r)
		must(err)
		defer res.Body.Close()
		return res.StatusCode
	}
	eq(t, request(), 200)
	// A gateway admin header alone still cannot bypass the real session path.
	eq(t, mediaRequest(f.app, "GET", "package-images/offer", "admin", nil).Code, 401)
	_, err = f.store.db.Exec("UPDATE app_accounts SET enabled=0 WHERE username='owner'")
	must(err)
	eq(t, request(), 401)
	_, err = f.store.db.Exec("UPDATE app_accounts SET enabled=1 WHERE username='owner'")
	must(err)
	_, err = f.store.db.Exec(`UPDATE members SET payload=json_set(payload,'$.role','photographer') WHERE id=(SELECT member_id FROM app_accounts WHERE username='owner')`)
	must(err)
	eq(t, request(), 404)
	_, err = f.store.db.Exec("DELETE FROM app_sessions")
	must(err)
	eq(t, request(), 401)
}
