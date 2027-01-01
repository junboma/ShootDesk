package main

import (
	"net/http"
	"net/http/cookiejar"
	"testing"
)

func TestAnyWorkIdentityCanRunAuthorizedOwnBusiness(t *testing.T) {
	for _, role := range []string{"makeup", "assistant"} {
		t.Run(role, func(t *testing.T) {
			f := newFixture(t)
			r := f.req("admin", "members", "POST", merge(memberData("independent", role), M{"businessAccess": true}), nil)
			f.status(r, 200)
			f.ids["independent"] = s(r.body, "id")
			r = f.req("independent", "customers", "POST", M{"name": "本人客户", "phone": "13800000000"}, nil)
			f.status(r, 200)
			customer := s(r.body, "id")
			r = f.req("independent", "bookings", "POST", f.booking("independent", M{"customerId": customer, "pricing": M{"mode": "custom", "unitPriceCents": 30000}}), nil)
			f.status(r, 200)
			booking := s(r.body, "id")
			f.status(f.req("independent", "payments", "POST", M{"bookingId": booking, "type": "receipt", "amountCents": 10000, "date": "2026-12-23", "method": "wechat"}, nil), 200)
			f.status(f.req("independent", "daily-income", "POST", M{"date": "2026-12-23", "location": "外接", "ownerId": f.ids["independent"], "action": "entry", "wechatCents": 5000, "alipayCents": 0, "requestId": "independent-income"}, nil), 200)
			r = f.req("independent", "revenue", "GET", nil, nil)
			f.status(r, 200)
			eq(t, n(obj(r.body["total"]), "dailyCents"), int64(5000))
			eq(t, n(obj(r.body["total"]), "netCents"), int64(15000))
			eq(t, len(arr(r.body["rows"])), 1)
			f.status(f.req("independent", "settings", "PATCH", M{"amapCity": "must not save"}, nil), 403)
			other := f.req("alice", "bookings", "POST", f.booking("alice", M{"start": "2026-12-24T10:00", "end": "2026-12-24T11:00"}), nil)
			f.status(other, 200)
			f.status(f.req("independent", "payments", "POST", M{"bookingId": s(other.body, "id"), "type": "receipt", "amountCents": 1, "date": "2026-12-24"}, nil), 403)
			backup := f.req("admin", "backup", "GET", nil, nil)
			f.status(backup, 200)
			validateBackup(clone[any](f.snapshot()))
		})
	}
}

func TestIndependentBusinessPermissionRevokesExistingSession(t *testing.T) {
	f := newAccountFixture(t)
	f.setup()
	created := f.request("POST", "members", merge(memberData("mua", "makeup"), M{"role": "member", "businessAccess": true}))
	f.f.status(created, 200)
	id := s(created.body, "id")
	f.f.status(f.request("POST", "accounts/"+id, M{"username": "mua-login", "password": "Valid-test-2027!"}), 200)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	login := func() {
		f.f.status(f.withClient(client, "POST", "auth/login", M{"username": "mua-login", "password": "Valid-test-2027!"}), 200)
	}
	login()
	f.f.status(f.withClient(client, "GET", "revenue", nil), 200)
	member := find(f.f.snapshot().Members, id)
	f.f.status(f.request("PATCH", "members/"+id, merge(member, M{"businessAccess": false})), 200)
	f.f.status(f.withClient(client, "GET", "state", nil), 401)
	login()
	f.f.status(f.withClient(client, "GET", "revenue", nil), 403)
}

func TestSetupAdministratorChoosesWorkIdentityWithoutChangingAuthority(t *testing.T) {
	f := newAccountFixture(t)
	f.f.status(f.request("POST", "auth/setup", M{"name": "化妆工作室", "username": "owner", "password": "Test-admin-2027!", "workRoles": []any{"makeup", "other"}}), 200)
	user := obj(f.state()["user"])
	eq(t, s(user, "role"), "admin")
	eq(t, yes(user, "businessAccess"), true)
	if !contains(user["workRoles"], "makeup") || contains(user["workRoles"], "photographer") {
		t.Fatal("setup forced a photography identity")
	}
}

func TestIndependentMakeupBusinessUsesFormalCollaborationAndOwnManagement(t *testing.T) {
	f := staffFixture(t)
	result := f.req("admin", "members", "POST", merge(memberData("mua", "makeup"), M{"businessAccess": true}), nil)
	f.status(result, 200)
	f.ids["mua"] = s(result.body, "id")
	_, err := f.store.db.Exec("INSERT INTO app_accounts(member_id,username,password_hash) VALUES(?,?,?)", f.ids["mua"], "mua", "not-used-in-test")
	must(err)
	staffBind(t, f, "mua", "ou_mua")
	result = f.req("mua", "bookings", "POST", f.booking("mua", nil), nil)
	f.status(result, 200)
	id := s(result.body, "id")
	booking := find(f.snapshot().Bookings, id)
	eq(t, s(booking, "responsibleId"), f.ids["mua"])
	eq(t, s(booking, "status"), "confirmed")
	staffSend(t, f, "ou_mua", "message", "menu-mua", M{"text": "管理预约"})
	f.status(f.req("mua", "staff", "POST", M{"action": "reschedule", "id": id, "version": booking["updatedAt"], "start": "2026-12-24T10:00", "end": "2026-12-24T11:00", "location": "客户家", "confirm": "确认"}, nil), 200)
	booking = find(f.snapshot().Bookings, id)
	f.status(f.req("bob", "staff", "POST", M{"action": "cancel", "id": id, "version": booking["updatedAt"], "reason": "not mine", "confirm": "确认"}, nil), 403)
	f.status(f.req("mua", "staff", "POST", M{"action": "cancel", "id": id, "version": booking["updatedAt"], "reason": "客户取消", "confirm": "确认"}, nil), 200)
	result = f.req("mua", "staff", "POST", M{"action": "request-draft", "requestId": "own-request", "booking": f.booking("mua", M{"start": "2026-12-25T10:00", "end": "2026-12-25T11:00"})}, nil)
	f.status(result, 200)
	requestID := s(obj(result.body["staff"]), "id")
	request := find(f.snapshot().StaffWorkflows, requestID)
	f.status(f.req("mua", "staff", "POST", M{"action": "request-submit", "id": requestID, "version": request["version"]}, nil), 200)
	request = find(f.snapshot().StaffWorkflows, requestID)
	f.status(f.req("mua", "staff", "POST", M{"action": "request-approve", "id": requestID, "version": request["version"]}, nil), 200)
	eq(t, s(find(f.snapshot().StaffWorkflows, requestID), "status"), "approved")
}

func TestOtherWorkIdentityCanManageOwnAvailabilityWithoutBusinessPrivilege(t *testing.T) {
	f := newFixture(t)
	result := f.req("admin", "members", "POST", merge(memberData("other-worker", "member"), M{"workRoles": []any{"other"}, "businessAccess": false}), nil)
	f.status(result, 200)
	id := s(result.body, "id")
	f.status(f.req("other-worker", "members/"+id, "PATCH", M{"availability": M{"mode": "dates", "weekly": M{}, "overrides": []any{}}}, nil), 200)
	f.status(f.req("other-worker", "members/"+id, "PATCH", M{"availability": M{"mode": "dates"}, "businessAccess": true}, nil), 403)
	f.status(f.req("other-worker", "members/"+f.ids["alice"], "PATCH", M{"availability": M{"mode": "dates"}}, nil), 403)
}

func TestWorkIdentityAloneDoesNotGrantBusinessAccess(t *testing.T) {
	f := newFixture(t)
	r := f.req("admin", "members", "POST", merge(memberData("participant", "makeup"), M{"businessAccess": false}), nil)
	f.status(r, 200)
	f.ids["participant"] = s(r.body, "id")
	f.status(f.req("participant", "bookings", "POST", f.booking("participant", nil), nil), 403)
	f.status(f.req("participant", "revenue", "GET", nil, nil), 403)
	f.status(f.req("participant", "members/"+f.ids["participant"], "PATCH", M{"businessAccess": true}, nil), 403)
}

func TestIndependentLeadReplacementKeepsResponsibleOwnerValid(t *testing.T) {
	f := staffFixture(t)
	for _, name := range []string{"mua1", "mua2"} {
		result := f.req("admin", "members", "POST", merge(memberData(name, "makeup"), M{"businessAccess": true}), nil)
		f.status(result, 200)
		f.ids[name] = s(result.body, "id")
	}
	result := f.req("reception", "bookings", "POST", f.booking("mua1", M{"responsibleId": f.ids["mua1"]}), nil)
	f.status(result, 200)
	id := s(result.body, "id")
	booking := find(f.snapshot().Bookings, id)
	f.status(f.req("mua1", "staff", "POST", M{"action": "reject", "id": id, "version": booking["staffVersion"], "reason": "无法到场"}, nil), 200)
	booking = find(f.snapshot().Bookings, id)
	eq(t, s(booking, "photographerId"), f.ids["mua2"])
	eq(t, s(booking, "responsibleId"), f.ids["mua2"])
	f.status(f.req("mua2", "staff", "POST", M{"action": "reschedule", "id": id, "version": booking["updatedAt"], "start": "2026-12-24T10:00", "end": "2026-12-24T11:00", "location": "新地点", "confirm": "确认"}, nil), 200)
}

func TestRevokedLeadRetainsParticipationWithoutPrivateBusinessFields(t *testing.T) {
	f := newFixture(t)
	result := f.req("admin", "members", "POST", merge(memberData("mua", "makeup"), M{"businessAccess": true}), nil)
	f.status(result, 200)
	id := s(result.body, "id")
	f.ids["mua"] = id
	result = f.req("reception", "bookings", "POST", f.booking("mua", M{"title": "本人协作任务", "crewNotes": "工作要求", "pricing": M{"mode": "custom", "unitPriceCents": 10000}}), nil)
	f.status(result, 200)
	bookingID := s(result.body, "id")
	member := find(f.snapshot().Members, id)
	f.status(f.req("admin", "members/"+id, "PATCH", merge(member, M{"businessAccess": false}), nil), 200)
	result = f.req("mua", "state", "GET", nil, nil)
	f.status(result, 200)
	booking := obj(arr(result.body["bookings"])[0])
	eq(t, s(booking, "title"), "本人协作任务")
	eq(t, yes(booking, "assigned"), true)
	eq(t, yes(booking, "editable"), false)
	if booking["pricing"] != nil || booking["customerId"] != nil || booking["costs"] != nil || len(arr(result.body["payments"])) != 0 {
		t.Fatal("revoked lead received private business data")
	}
	f.status(f.req("mua", "bookings/"+bookingID, "PATCH", M{"action": "confirm"}, nil), 200)
	f.status(f.req("mua", "revenue", "GET", nil, nil), 403)
}
