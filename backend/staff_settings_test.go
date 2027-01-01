package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStaffFeatureTogglePreservesOtherSettingsAndRemoteRows(t *testing.T) {
	f := staffFixture(t)
	externalSettings(t, f, M{"tasks": true, "calendar": true, "bitable": true})
	before := readStaffExternalConfig(f.store.db)
	// No worker runs in this fixture. This row represents an existing remote Base mapping.
	externalBooking(t, f)
	var rowsBefore int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_external WHERE kind='bitable'").Scan(&rowsBefore))
	f.status(f.req("alice", "staff", "POST", M{"action": "sync-toggle", "feature": "bitable", "enabled": false}, nil), 403)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "bitable", "enabled": false, "expectedEnabled": true}, nil), 200)
	after := readStaffExternalConfig(f.store.db)
	eq(t, after.Tasks, true)
	eq(t, after.Calendar, true)
	eq(t, after.Bitable, false)
	eq(t, after.BaseToken, before.BaseToken)
	eq(t, after.TableID, before.TableID)
	eq(t, after.MonthlyBudget, before.MonthlyBudget)
	var rowsAfter int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_external WHERE kind='bitable'").Scan(&rowsAfter))
	eq(t, rowsAfter, rowsBefore)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "bitable", "enabled": true}, nil), 400)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "bitable", "enabled": true, "confirm": "确认", "expectedEnabled": true}, nil), 409)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "bitable", "enabled": true, "confirm": "确认", "expectedEnabled": false}, nil), 200)
	eq(t, readStaffExternalConfig(f.store.db), before)
	for _, feature := range []string{"tasks", "calendar"} {
		f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": feature, "enabled": false, "expectedEnabled": true}, nil), 200)
		disabled := readStaffExternalConfig(f.store.db)
		if feature == "tasks" {
			eq(t, disabled.Tasks, false)
			eq(t, disabled.Calendar, true)
		} else {
			eq(t, disabled.Calendar, false)
			eq(t, disabled.Tasks, true)
		}
		eq(t, disabled.Bitable, true)
		f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": feature, "enabled": true, "expectedEnabled": false, "confirm": "确认"}, nil), 200)
		eq(t, readStaffExternalConfig(f.store.db), before)
	}

	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "unknown", "enabled": false}, nil), 400)
}

func TestStaffFeatureToggleCannotEnableWithoutResourcesOrBudget(t *testing.T) {
	f := staffFixture(t)
	externalSettings(t, f, M{"monthlyBudget": 0})
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "tasks", "enabled": true, "confirm": "确认"}, nil), 400)
	eq(t, readStaffExternalConfig(f.store.db).Tasks, false)
	externalSettings(t, f, M{"monthlyBudget": 1000, "calendarId": "", "baseToken": "", "tableId": ""})
	for _, feature := range []string{"calendar", "bitable"} {
		f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": feature, "enabled": true, "confirm": "确认"}, nil), 400)
	}
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-toggle", "feature": "tasks", "enabled": "true", "confirm": "确认"}, nil), 400)
}

func TestStaffSettingsReadIsAdminOnlyAndDoesNotReadBusinessCollections(t *testing.T) {
	f := staffFixture(t)
	_, err := f.store.db.Exec("DROP TABLE booking_staff")
	must(err)
	_, err = f.store.db.Exec("DROP TABLE bookings")
	must(err)
	request := func(user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", prefix+"/api/staff?kind=settings", nil)
		if user != "" {
			r.Header.Set("X-Trim-Userid", user)
			r.Header.Set("X-Trim-Username", user)
			if user == "admin" {
				r.Header.Set("X-Trim-Isadmin", "true")
			}
		}
		w := httptest.NewRecorder()
		f.app.private().ServeHTTP(w, r)
		return w
	}
	eq(t, request("").Code, 401)
	eq(t, request("alice").Code, 403)
	result := request("admin")
	eq(t, result.Code, 200)
	if strings.Contains(result.Body.String(), "staff-private-secret") || strings.Contains(result.Body.String(), "appSecret") || strings.Contains(result.Body.String(), "bookings") {
		t.Fatal("settings leaked unrelated data")
	}
}

func TestStaffMasterCanBeStoppedAfterCredentialsAreCleared(t *testing.T) {
	f := staffFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"clear": true}}, nil), 200)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": false}, nil), 200)
	eq(t, yes(f.snapshot().Settings, "staffCollaborationEnabled"), false)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": true}, nil), 400)
}
