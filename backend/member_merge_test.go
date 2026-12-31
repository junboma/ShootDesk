package main

import (
	"encoding/json"
	"testing"
)

func TestMergeMembersTransfersReferencesAndKeepsHistory(t *testing.T) {
	f := newFixture(t)
	// Make them a legacy duplicate with compatible empty schedules.
	for _, id := range []string{f.ids["alice"], f.ids["bob"]} {
		var raw string
		if err := f.store.db.QueryRow("SELECT payload FROM members WHERE id=?", id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		row := M{}
		if err := json.Unmarshal([]byte(raw), &row); err != nil {
			t.Fatal(err)
		}
		row["name"] = "M君"
		if _, err := f.store.db.Exec("UPDATE members SET payload=? WHERE id=?", jsonText(row), id); err != nil {
			t.Fatal(err)
		}
	}
	booking := f.booking("bob", M{"title": "合并前预约"})
	created := f.req("bob", "bookings", "POST", booking, nil)
	f.status(created, 200)
	f.status(f.req("admin", "members/merge", "POST", M{"action": "merge", "sourceId": f.ids["bob"], "targetId": f.ids["alice"]}, nil), 200)
	st := f.snapshot()
	merged := find(st.Members, f.ids["alice"])
	history := find(st.Members, f.ids["bob"])
	if yes(history, "active") || s(history, "mergedInto") != f.ids["alice"] || merged == nil {
		t.Fatalf("merge history missing: %#v", history)
	}
	if s(st.Bookings[0], "photographerId") != f.ids["alice"] {
		t.Fatal("booking reference was not retained on target")
	}
	if s(confirmationState(st.Bookings[0]), f.ids["alice"]) == "" {
		t.Fatal("source confirmation was not transferred")
	}
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	restored := validateBackup(backup.body)
	eq(t, s(find(restored.Members, f.ids["bob"]), "mergedInto"), f.ids["alice"])
	f.status(f.req("admin", "restore", "POST", M{"backup": backup.body, "confirm": "恢复备份"}, nil), 200)
	eq(t, s(find(f.snapshot().Members, f.ids["bob"]), "mergedInto"), f.ids["alice"])
	f.status(f.req("admin", "members/merge", "POST", M{"action": "merge", "sourceId": f.ids["bob"], "targetId": f.ids["alice"]}, nil), 409)
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", M{"active": true}, nil), 409)
	f.status(f.req("admin", "accounts/"+f.ids["bob"], "POST", M{"username": "retired", "password": "New-password-2026!"}, nil), 409)
	// A retained archive must not prevent renaming the surviving profile.
	f.status(f.req("admin", "members/"+f.ids["alice"], "PATCH", M{"name": "M 君"}, nil), 200)
}

func TestMergeHistoryBackupRejectsInvalidLinks(t *testing.T) {
	f := newFixture(t)
	for _, kind := range []string{"missing", "self", "cycle", "active"} {
		t.Run(kind, func(t *testing.T) {
			st := clone(f.snapshot())
			a, b := st.Members[0], st.Members[1]
			a["active"] = false
			a["mergedInto"] = b["id"]
			switch kind {
			case "missing":
				a["mergedInto"] = "nonexistent"
			case "self":
				a["mergedInto"] = a["id"]
			case "cycle":
				b["mergedInto"] = a["id"]
				b["active"] = false
			case "active":
				a["active"] = true
			}
			expectError(t, 400, func() { validateBackup(clone[any](st)) })
		})
	}
}

func TestMergeDifferentSchedulesRejectsWithoutPartialChanges(t *testing.T) {
	f := newFixture(t)
	for _, id := range []string{f.ids["alice"], f.ids["bob"]} {
		var raw string
		must(f.store.db.QueryRow("SELECT payload FROM members WHERE id=?", id).Scan(&raw))
		row := M{}
		must(json.Unmarshal([]byte(raw), &row))
		row["name"] = "同一人员"
		if id == f.ids["bob"] {
			row["availability"] = availability(M{"mode": "dates", "weekly": M{}, "overrides": []any{M{"date": "2026-12-31", "slots": []any{M{"start": "10:00", "end": "12:00"}}}}})
		}
		_, err := f.store.db.Exec("UPDATE members SET payload=? WHERE id=?", jsonText(row), id)
		must(err)
	}
	before := f.snapshot()
	r := f.req("admin", "members/merge", "POST", M{"action": "merge", "sourceId": f.ids["bob"], "targetId": f.ids["alice"]}, nil)
	f.status(r, 409)
	eq(t, f.snapshot(), before)
	if s(r.body, "error") != "两位人员的排班不同，请先统一排班后再合并" {
		t.Fatal("no actionable conflict message")
	}
}
