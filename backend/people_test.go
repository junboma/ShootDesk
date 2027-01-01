package main

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"sync"
	"testing"
)

func TestUniquePersonNameCreateRenameAndRace(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"alice", " ALICE ", "a l i c e"} {
		f.status(f.req("admin", "members", "POST", merge(memberData("new-name-id", "makeup"), M{"name": name}), nil), 409)
	}
	bob := find(f.snapshot().Members, f.ids["bob"])
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", merge(bob, M{"name": "Alice"}), nil), 409)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, username := range []string{"new-one", "new-two"} {
		wg.Add(1)
		go func(username string) {
			defer wg.Done()
			codes <- f.req("admin", "members", "POST", merge(memberData(username, "assistant"), M{"name": "新人员"}), nil).code
		}(username)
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
}

func TestLegacyDuplicatePeopleSurviveStartupAndCanBeResolved(t *testing.T) {
	f := newFixture(t)
	// Simulate an existing database predating unique display names.
	m := find(f.snapshot().Members, f.ids["bob"])
	m["name"] = "alice"
	_, err := f.store.db.Exec("UPDATE members SET payload=? WHERE id=?", jsonText(m), f.ids["bob"])
	must(err)
	dir := f.store.dir
	must(f.store.db.Close())
	store, err := openStore(dir)
	must(err)
	defer store.db.Close()
	f.store = store
	f.app.Store = store
	f.status(f.req("admin", "state", "GET", nil, nil), 200)
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", merge(m, M{"color": "#abcdef"}), nil), 200)
	f.status(f.req("admin", "members", "POST", merge(memberData("third", "assistant"), M{"name": "alice"}), nil), 409)
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", merge(m, M{"name": "Bob唯一姓名"}), nil), 200)
	eq(t, len(f.snapshot().Members), 3)
}

func TestWorkIdentitiesSchedulingAndNoManagementEscalation(t *testing.T) {
	f := newFixture(t)
	alice := find(f.snapshot().Members, f.ids["alice"])
	f.status(f.req("admin", "members/"+f.ids["alice"], "PATCH", merge(alice, M{"role": "member", "workRoles": []any{"photographer", "makeup", "assistant"}}), nil), 200)
	u := identity(f.snapshot(), "1001", "alice", false)
	if manages(u) || !userWorks(u, "photographer") || !userWorks(u, "makeup") || !userWorks(u, "assistant") {
		t.Fatal("work identities changed management privileges", u)
	}
	f.status(f.req("alice", "members", "POST", memberData("evil", "admin"), nil), 403)
	f.status(f.req("alice", "settings", "PATCH", M{"amapCity": "上海"}, nil), 403)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	// Same person cannot work on a second concurrent shoot under another identity.
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"makeupArtistId": f.ids["alice"]}), nil), 409)
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"assistantIds": []any{f.ids["alice"]}}), nil), 409)
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"start": "2026-12-23T14:00", "end": "2026-12-23T16:00", "makeupArtistId": f.ids["alice"]}), nil), 200)
	visible := f.req("alice", "state", "GET", nil, nil)
	f.status(visible, 200)
	for _, raw := range arr(visible.body["bookings"]) {
		b := obj(raw)
		if s(b, "photographerId") == f.ids["bob"] && (b["pricing"] != nil || b["customerId"] != nil || b["crewNotes"] != nil) {
			t.Fatal("multiple identities exposed another photographer's private booking", b)
		}
	}
	f.status(f.req("alice", "revenue?from=2026-12-01&to=2026-12-31", "GET", nil, nil), 200)
	saved := find(f.snapshot().Members, f.ids["alice"])
	f.status(f.req("admin", "members/"+f.ids["alice"], "PATCH", merge(saved, M{"workRoles": []any{"photographer", "assistant"}}), nil), 200)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	if !memberWorks(find(restored.Members, f.ids["alice"]), "assistant") {
		t.Fatal("backup lost work identity")
	}
}

func TestAdministratorCanHaveWorkIdentitiesOnSinglePerson(t *testing.T) {
	f := newFixture(t)
	m := find(f.snapshot().Members, f.ids["alice"])
	f.status(f.req("admin", "members/"+f.ids["alice"], "PATCH", merge(m, M{"role": "admin", "workRoles": []any{"photographer", "makeup"}}), nil), 200)
	f.status(f.req("admin", "bookings", "POST", f.booking("alice", nil), nil), 200)
	f.status(f.req("admin", "bookings", "POST", f.booking("bob", M{"start": "2026-12-23T14:00", "end": "2026-12-23T16:00", "makeupArtistId": f.ids["alice"]}), nil), 200)
	eq(t, len(f.snapshot().Members), 3)
}

func TestWorkIdentityUpdatesInvalidateLoginWithoutCreatingAccounts(t *testing.T) {
	f := newAccountFixture(t)
	f.setup()
	id := f.f.ids["alice"]
	f.f.status(f.request("POST", "accounts/"+id, M{"username": "alice-login", "password": "Valid-test-2026!"}), 200)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	f.f.status(f.withClient(client, "POST", "auth/login", M{"username": "alice-login", "password": "Valid-test-2026!"}), 200)
	m := find(f.f.snapshot().Members, id)
	f.f.status(f.request("PATCH", "members/"+id, merge(m, M{"role": "member", "workRoles": []any{"photographer", "makeup"}})), 200)
	f.f.status(f.withClient(client, "GET", "state", nil), 401)
	f.f.status(f.withClient(client, "POST", "auth/login", M{"username": "alice-login", "password": "Valid-test-2026!"}), 200)
	u := obj(f.withClient(client, "GET", "state", nil).body["user"])
	eq(t, s(u, "role"), "member")
	if !contains(u["workRoles"], "makeup") {
		t.Fatal(u)
	}
	st := f.f.snapshot()
	_, err := f.f.store.change(fmt.Sprint(st.Revision), func(st *State) {
		st.Members = append(st.Members, merge(memberInput(memberData("no-account", "assistant")), M{"id": "no-account"}))
	})
	must(err)
	var count int
	must(f.f.store.db.QueryRow("SELECT count(*) FROM app_accounts WHERE member_id='no-account'").Scan(&count))
	eq(t, count, 0)
}

func TestWorkRolesRejectPrivilegeAndInvalidValues(t *testing.T) {
	f := newFixture(t)
	for _, roles := range []any{[]any{"admin"}, []any{"coordinator"}, []any{"unknown"}, "photographer"} {
		f.status(f.req("admin", "members", "POST", merge(memberData("new-person", "member"), M{"workRoles": roles}), nil), 400)
	}
}

func TestOnePersonMultipleSlotsWithinSameBookingRemainOneIdentity(t *testing.T) {
	f := newFixture(t)
	alice := find(f.snapshot().Members, f.ids["alice"])
	f.status(f.req("admin", "members/"+f.ids["alice"], "PATCH", merge(alice, M{"role": "member", "workRoles": []any{"photographer", "makeup", "assistant"}}), nil), 200)
	r := f.req("alice", "bookings", "POST", f.booking("alice", M{"makeupArtistId": f.ids["alice"], "assistantIds": []any{f.ids["alice"]}}), nil)
	f.status(r, 200)
	b := find(f.snapshot().Bookings, s(r.body, "id"))
	eq(t, len(staffIDs(b)), 1)
	eq(t, len(bookingParticipants(b)), 1)
	validateBackup(obj(clone[any](f.snapshot())))
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM booking_staff WHERE booking_id=?", s(r.body, "id")).Scan(&count))
	eq(t, count, 1)
}

func TestWorkIdentityChangesPreserveExplicitBusinessPermission(t *testing.T) {
	f := newFixture(t)
	alice := find(f.snapshot().Members, f.ids["alice"])
	f.status(f.req("admin", "members/"+f.ids["alice"], "PATCH", merge(alice, M{"workRoles": []any{}}), nil), 200)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	f.status(f.req("alice", "revenue", "GET", nil, nil), 200)
}

func TestRestoreCannotIntroduceNewDuplicateDisplayNames(t *testing.T) {
	f := newFixture(t)
	before := f.snapshot()
	backup := f.req("admin", "backup", "GET", nil, nil).body
	members := arr(backup["members"])
	obj(members[1])["name"] = obj(members[0])["name"]
	f.status(f.req("admin", "restore", "POST", M{"confirm": "恢复备份", "backup": backup}, nil), 409)
	eq(t, f.snapshot().Revision, before.Revision)
	eq(t, f.snapshot().Members, before.Members)
}
