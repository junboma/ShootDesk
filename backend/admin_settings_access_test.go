package main

import "testing"

func TestSettingsRemainReadOnlyForNonAdministrators(t *testing.T) {
	f := staffFixture(t)
	before := f.snapshot()
	for _, actor := range []string{"alice", "reception"} {
		f.status(f.req(actor, "settings", "PATCH", M{"amapCity": "must not save"}, map[string]string{"If-Match": "0"}), 403)
		for _, command := range []M{
			{"action": "enable-service", "enabled": false},
			{"action": "sync-config", "confirm": "确认", "config": M{}},
			{"action": "sync-toggle", "feature": "tasks", "enabled": false},
		} {
			f.status(f.req(actor, "staff", "POST", command, map[string]string{"If-Match": "0"}), 403)
		}
	}
	after := f.snapshot()
	eq(t, after.Settings, before.Settings)
	eq(t, after.Revision, before.Revision)
}

func TestAdministratorSettingsSaveDirectlyAgainstLatestTransaction(t *testing.T) {
	f := staffFixture(t)
	before := f.snapshot()
	stale := map[string]string{"If-Match": "0"}
	f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "first", "staffCollaborationEnabled": false}, stale), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "second"}, stale), 200)
	after := f.snapshot()
	eq(t, s(after.Settings, "amapCity"), "second")
	eq(t, yes(after.Settings, "staffCollaborationEnabled"), false)
	eq(t, after.Bookings, before.Bookings)
	eq(t, after.Revision, before.Revision+2)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-config", "confirm": "确认", "config": M{"tasks": false, "calendar": false, "bitable": false, "monthlyBudget": 800000, "pollMinutes": 120}}, stale), 200)
	eq(t, readStaffExternalConfig(f.store.db).MonthlyBudget, 800000)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": false}, stale), 200)
	eq(t, yes(f.snapshot().Settings, "staffCollaborationEnabled"), false)
	// These saves do not make stale business writes or runtime recovery unconditional.
	f.status(f.req("admin", "customers", "POST", M{"name": "must not create"}, stale), 409)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-retry", "id": "missing"}, stale), 409)
	// A secret-only save must still advance the global revision for other viewers.
	oldRevision := f.snapshot().Revision
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appSecret": "replacement-private"}}, stale), 200)
	eq(t, f.snapshot().Revision, oldRevision+1)
	eq(t, readFeishuAppConfig(f.store.db).AppSecret, "replacement-private")
}
