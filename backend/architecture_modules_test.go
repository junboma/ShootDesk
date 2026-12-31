package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBusinessAccessBatchDirectAndCrewProjectionAgree(t *testing.T) {
	st := emptyState()
	st.Customers = []M{{"id": "own", "ownerId": "p"}, {"id": "related", "ownerId": "other"}, {"id": "hidden", "ownerId": "other"}}
	st.Bookings = []M{{"id": "mine", "photographerId": "p", "customerId": "related", "assistantIds": []any{}}, {"id": "other", "photographerId": "other", "customerId": "hidden", "assistantIds": []any{"p"}}}
	st.Media = []M{{"id": "sample", "purpose": "sample", "ownerId": "other"}, {"id": "own", "ownerId": "p"}, {"id": "related", "bookingId": "mine"}, {"id": "foreign", "bookingId": "other", "ownerId": "p"}, {"id": "missing", "bookingId": "missing", "ownerId": "p"}}
	for _, u := range []User{{Role: "admin", MemberID: "p"}, {Role: "coordinator", MemberID: "p"}, {Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: "p"}, {Role: "assistant", WorkRoles: []string{"assistant"}, MemberID: "p"}, {Role: "member", MemberID: "p", WorkRoles: []string{}}, {Role: "member", MemberID: "p", WorkRoles: []string{"photographer", "assistant"}}} {
		t.Run(u.Role+fmt.Sprint(u.WorkRoles), func(t *testing.T) {
			access := newBusinessAccess(st, u)
			view := visibleState(st, u)
			for _, c := range st.Customers {
				eq(t, access.customer(c), customerAccess(st, u, c))
				eq(t, access.customer(c), find(view["customers"].([]M), s(c, "id")) != nil)
			}
			for _, m := range st.Media {
				eq(t, access.editMedia(m), mediaAccess(st, u, m))
				eq(t, access.readMedia(m), find(view["media"].([]M), s(m, "id")) != nil)
			}
			eq(t, len(staffOptions(st, u, "customers")), len(view["customers"].([]M)))
			if !manages(u) {
				eq(t, access.editMedia(st.Media[0]), false)
			}
		})
	}
	old := newBusinessAccess(st, User{Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: "p"})
	eq(t, old.customer(st.Customers[1]), true)
	next := clone(st)
	next.Bookings[0]["photographerId"] = "other"
	eq(t, newBusinessAccess(next, User{Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: "p"}).customer(next.Customers[1]), false)
}

func TestIndependentReadPurposesDoNotDecodeUnrelatedCollections(t *testing.T) {
	f := newFixture(t)
	f.app.DevUser = "admin"
	_, err := f.store.db.Exec("DROP TABLE booking_staff")
	must(err)
	_, err = f.store.db.Exec("DROP TABLE bookings")
	must(err)
	_, err = f.store.db.Exec("UPDATE studio_meta SET settings=json_set(settings,'$.amapCity','厦门') WHERE id=1")
	must(err)
	request := func(route, user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", prefix+"/api/"+route, nil)
		if user != "" {
			req.Header.Set("X-Trim-Userid", user)
			req.Header.Set("X-Trim-Username", user)
			if user == "admin" {
				req.Header.Set("X-Trim-Isadmin", "true")
			}
		}
		w := httptest.NewRecorder()
		f.app.private().ServeHTTP(w, req)
		return w
	}
	for _, route := range []string{"maps/config", "maps/picker", "gallery-roots"} {
		eq(t, request(route, "admin").Code, 200)
		eq(t, request(route, "").Code, 401)
	}
	eq(t, request("gallery-roots", "alice").Code, 403)
	var config M
	must(json.Unmarshal(request("maps/config", "alice").Body.Bytes(), &config))
	eq(t, s(config, "city"), "厦门")
	eq(t, request("auth/status", "").Code, 200)
	_, err = f.store.db.Exec(`UPDATE members SET payload=json_set(payload,'$.active',json('false')) WHERE id=?`, f.ids["alice"])
	must(err)
	eq(t, request("maps/config", "alice").Code, 403)
}

func BenchmarkBusinessAccessCustomerOptions(b *testing.B) {
	st := emptyState()
	u := User{Role: "photographer", WorkRoles: []string{"photographer"}, MemberID: "p"}
	for i := 0; i < 10000; i++ {
		st.Bookings = append(st.Bookings, M{"id": fmt.Sprint(i), "photographerId": "p", "customerId": fmt.Sprint(i % 1000)})
	}
	for i := 0; i < 1000; i++ {
		st.Customers = append(st.Customers, M{"id": fmt.Sprint(i), "ownerId": "other", "name": "customer"})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		staffOptions(st, u, "customers")
	}
}

func BenchmarkIndependentToolRead(b *testing.B) {
	store, err := openStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.db.Close()
	tx, err := store.db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < 20; i++ {
		_, err = tx.Exec("INSERT INTO members(id,position,payload) VALUES(?,?,?)", fmt.Sprint(i), i, jsonText(M{"id": fmt.Sprint(i), "name": "摄影师", "username": "bench-person-" + fmt.Sprint(i), "active": true, "role": "photographer"}))
		if err != nil {
			b.Fatal(err)
		}
	}
	for i := 0; i < 1000; i++ {
		_, err = tx.Exec("INSERT INTO media(id,position,payload) VALUES(?,?,?)", fmt.Sprint(i), i, jsonText(M{"id": fmt.Sprint(i), "notes": strings.Repeat("x", 1024)}))
		if err != nil {
			b.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	for _, purpose := range []string{"full-state", "configured-tool"} {
		b.Run(purpose, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if purpose == "full-state" {
					_, err = store.snapshot()
				} else {
					_, err = store.configuredToolSnapshot()
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
