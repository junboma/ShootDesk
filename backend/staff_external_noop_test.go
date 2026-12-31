package main

import "testing"

func TestIdenticalStaffExternalSaveDoesNotRewriteConfigPlanOrAudit(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	booking := externalBooking(t, f)
	// Explicit settings save must not recreate a missing runtime mapping. That
	// would turn opening and saving this form into an implicit resync command.
	_, err := f.store.db.Exec("DELETE FROM app_staff_external WHERE booking_id=?", booking["id"])
	must(err)
	_, err = f.store.db.Exec(`CREATE TRIGGER reject_unchanged_config_write BEFORE UPDATE ON app_integration_secrets WHEN old.name='staff_external' BEGIN SELECT RAISE(ABORT,'unexpected unchanged config write'); END`)
	must(err)
	before := f.snapshot()
	var configBefore string
	must(f.store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='staff_external'").Scan(&configBefore))
	externalSettings(t, f, M{"tasks": true})
	after := f.snapshot()
	eq(t, after.StaffWorkflows, before.StaffWorkflows)
	// Ordinary web writes retain Store's existing optimistic-revision policy.
	eq(t, after.Revision, before.Revision+1)
	var configAfter string
	must(f.store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='staff_external'").Scan(&configAfter))
	eq(t, configAfter, configBefore)
	var mappings int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_external WHERE booking_id=?", booking["id"]).Scan(&mappings))
	eq(t, mappings, 0)

	_, err = f.store.db.Exec("DROP TRIGGER reject_unchanged_config_write")
	must(err)
	externalSettings(t, f, M{"tasks": true, "pollMinutes": 120})
	eq(t, readStaffExternalConfig(f.store.db).PollMinutes, 120)
	changed := f.snapshot()
	eq(t, len(changed.StaffWorkflows), len(after.StaffWorkflows)+1)
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_external WHERE booking_id=?", booking["id"]).Scan(&mappings))
	if mappings == 0 {
		t.Fatal("an actual settings change did not reconcile enabled projections")
	}
}

func TestIdenticalStaffExternalInputStillRequiresPermissionAndValidation(t *testing.T) {
	f := staffFixture(t)
	externalSettings(t, f, M{})
	cfg := M{"tasks": false, "calendar": false, "bitable": false, "calendarId": "calendar_local", "baseToken": "base_local", "tableId": "tbl_local", "monthlyBudget": 1000, "pollMinutes": 60}
	before := f.snapshot()
	f.status(f.req("alice", "staff", "POST", M{"action": "sync-config", "confirm": "确认", "config": cfg}, nil), 403)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-config", "confirm": "", "config": cfg}, nil), 400)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-config", "confirm": "确认", "config": merge(cfg, M{"pollMinutes": 0})}, nil), 400)
	eq(t, f.snapshot(), before)
}
