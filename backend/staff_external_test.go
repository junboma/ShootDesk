package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func externalSettings(t *testing.T, f *fixture, extra M) {
	t.Helper()
	cfg := merge(M{"tasks": false, "calendar": false, "bitable": false, "calendarId": "calendar_local", "baseToken": "base_local", "tableId": "tbl_local", "monthlyBudget": 1000, "pollMinutes": 60}, extra)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-config", "confirm": "确认", "config": cfg}, nil), 200)
}
func externalBooking(t *testing.T, f *fixture) M {
	t.Helper()
	date := time.Now().Add(48 * time.Hour).In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01-02")
	b := staffBooking(t, f, M{"start": date + "T10:00", "end": date + "T11:00"})
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	return find(f.snapshot().Bookings, s(b, "id"))
}
func externalTransport(f *fixture, call func(*http.Request, M) (int, M, error)) {
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(req *http.Request) (*http.Response, error) {
		var body M
		if req.Body != nil {
			data, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			if len(data) > 0 {
				if err = json.Unmarshal(data, &body); err != nil {
					return nil, err
				}
			}
		}
		status, payload, err := 200, M{"code": 0, "tenant_access_token": "local-external-test-token", "expire": 7200}, error(nil)
		if !strings.Contains(req.URL.Path, "tenant_access_token") {
			status, payload, err = call(req, body)
		}
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(jsonText(payload))), Request: req}, nil
	})}
}
func externalSteps(f *fixture, n int) {
	for i := 0; i < n; i++ {
		f.app.staffExternalStep(context.Background())
	}
}

func TestStaffExternalInviteRequiresAdminApprovalWithoutLoginAccount(t *testing.T) {
	f := staffFixture(t)
	r := f.req("admin", "members", "POST", memberData("freelance_makeup", "makeup"), nil)
	f.status(r, 200)
	id := s(r.body, "id")
	f.status(f.req("alice", "staff", "POST", M{"action": "invite-code", "memberId": id}, nil), 403)
	r = f.req("admin", "staff", "POST", M{"action": "invite-code", "memberId": id}, nil)
	f.status(r, 200)
	code := s(obj(r.body["staff"]), "code")
	staffSend(t, f, "ou_no_login", "message", "im_invite", M{"text": "绑定 " + code})
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", id).Scan(&count))
	eq(t, count, 0)
	view := f.req("admin", "staff", "GET", nil, nil)
	f.status(view, 200)
	requests := arr(view.body["bindingRequests"])
	eq(t, len(requests), 1)
	requestID := s(obj(requests[0]), "id")
	f.status(f.req("admin", "staff", "POST", M{"action": "approve-binding", "id": requestID, "confirm": "确认"}, nil), 200)
	must(f.store.db.QueryRow("SELECT count(*) FROM app_accounts WHERE member_id=?", id).Scan(&count))
	eq(t, count, 0)
	staffSend(t, f, "ou_no_login", "message", "im_today", M{"text": "今日安排"})
	var failures int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE status='failed'").Scan(&failures))
	eq(t, failures, 0)
	f.status(f.req("reception", "staff", "POST", M{"action": "invite-code", "memberId": id}, nil), 403)
}

func TestStaffExternalDefaultsNeverSendAndRequiresBudget(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalBooking(t, f)
	calls := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) { calls++; return 200, M{"code": 0}, nil })
	externalSteps(f, 3)
	eq(t, calls, 0)
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-config", "confirm": "确认", "config": M{"tasks": true, "calendar": false, "bitable": false, "monthlyBudget": 0}}, nil), 400)
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_external").Scan(&count))
	eq(t, count, 0)
}

func TestStaffExternalTaskUsesStableMappingAcrossRescheduleAndCancel(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	b := externalBooking(t, f)
	creates, patches, deletes := 0, 0, 0
	taskDescription := ""
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		switch r.Method {
		case "POST":
			creates++
			taskDescription = s(body, "description") + "\n现场个人备注保留"
			eq(t, r.URL.Query().Get("user_id_type"), "open_id")
			members := arr(body["members"])
			eq(t, len(members), 1)
			eq(t, s(obj(members[0]), "id"), "ou_alice")
			if !match(`^[a-f0-9-]{36}$`, s(body, "client_token")) {
				t.Fatal("missing persisted client token")
			}
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_local"}}}, nil
		case "PATCH":
			patches++
			description := s(obj(body["task"]), "description")
			if !strings.Contains(description, "新地点") || !strings.Contains(description, "现场个人备注保留") {
				t.Fatal("new arrangement or personal native notes lost")
			}
			taskDescription = description
			return 200, M{"code": 0}, nil
		case "GET":
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_local", "description": taskDescription, "members": []any{M{"id": "ou_alice", "type": "user", "role": "assignee"}}}}}, nil
		case "DELETE":
			deletes++
			return 200, M{"code": 0}, nil
		}
		t.Fatalf("unexpected request %s", r.URL.Path)
		return 0, nil, nil
	})
	externalSteps(f, 3)
	eq(t, creates, 1)
	f.status(f.req("reception", "staff", "POST", M{"action": "reschedule", "id": b["id"], "version": b["updatedAt"], "start": s(b, "start")[:10] + "T12:00", "end": s(b, "end")[:10] + "T13:00", "location": "新地点", "confirm": "确认"}, nil), 200)
	externalSteps(f, 3)
	eq(t, creates, 1)
	eq(t, patches, 1)
	b = find(f.snapshot().Bookings, s(b, "id"))
	f.status(f.req("reception", "staff", "POST", M{"action": "cancel", "id": b["id"], "version": b["updatedAt"], "reason": "测试取消", "confirm": "确认"}, nil), 200)
	externalSteps(f, 3)
	eq(t, deletes, 1)
	eq(t, creates, 1)
}

func TestStaffExternalCalendarPersistsBeforeInviteAndUpdatesOriginal(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"calendar": true})
	b := externalBooking(t, f)
	creates, invites, patches := 0, 0, 0
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if strings.HasSuffix(r.URL.Path, "/attendees") {
			if r.Method == "GET" {
				return 200, M{"code": 0, "data": M{"items": []any{}, "has_more": false}}, nil
			}
			invites++
			eq(t, s(obj(arr(body["attendees"])[0]), "user_id"), "ou_alice")
			var remote string
			must(f.store.db.QueryRow("SELECT remote_id FROM app_staff_external WHERE kind='calendar'").Scan(&remote))
			eq(t, remote, "event_local")
			return 200, M{"code": 0, "data": M{"attendees": []any{M{"type": "user", "user_id": "ou_other", "attendee_id": "wrong"}, M{"type": "user", "user_id": "ou_alice", "attendee_id": "att_local"}}}}, nil
		}
		if r.Method == "POST" {
			creates++
			if r.URL.Query().Get("idempotency_key") == "" {
				t.Fatal("no calendar idempotency query")
			}
			eq(t, s(obj(body["vchat"]), "vc_type"), "no_meeting")
			if body["reminders"] != nil {
				t.Fatal("must not promise employee reminders")
			}
			return 200, M{"code": 0, "data": M{"event": M{"event_id": "event_local"}}}, nil
		}
		if r.Method == "PATCH" {
			patches++
			return 200, M{"code": 0}, nil
		}
		return 200, M{"code": 0}, nil
	})
	externalSteps(f, 5)
	eq(t, creates, 1)
	eq(t, invites, 1)
	eq(t, patches, 0)
	f.status(f.req("reception", "staff", "POST", M{"action": "reschedule", "id": b["id"], "version": b["updatedAt"], "start": s(b, "start")[:10] + "T12:00", "end": s(b, "end")[:10] + "T13:00", "location": "改期地点", "confirm": "确认"}, nil), 200)
	externalSteps(f, 3)
	eq(t, creates, 1)
	eq(t, invites, 1)
	eq(t, patches, 1)
}

func TestStaffExternalAmbiguousCreateNeverBlindlyDuplicates(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	externalBooking(t, f)
	calls := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		calls++
		return 0, nil, errors.New("simulated response lost after remote acceptance")
	})
	externalSteps(f, 4)
	eq(t, calls, 1)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_external").Scan(&status))
	eq(t, status, "uncertain")
}

func TestStaffExternalQuotaErrorPausesWithoutBurningAttempts(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	externalBooking(t, f)
	calls := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		calls++
		return 429, M{"code": 99991403, "msg": "This month's API call quota has been exceeded"}, nil
	})
	externalSteps(f, 5)
	eq(t, calls, 1)
	var attempts int
	must(f.store.db.QueryRow("SELECT attempts FROM app_staff_external").Scan(&attempts))
	eq(t, attempts, 1)
	cfg, _ := readFeishuAppConfigSnapshot(f.store.db)
	if staffBudgetAvailable(f.store.db, cfg) {
		t.Fatal("remote quota pause not persisted")
	}
}

func TestStaffExternalLocalBudgetStopsRequestsAndRetainsPendingWork(t *testing.T) {
	f := staffFixture(t)
	cfg, _ := readFeishuAppConfigSnapshot(f.store.db)
	externalSettings(t, f, M{"tasks": true, "monthlyBudget": 2})
	staffBind(t, f, "alice", "ou_alice")
	externalBooking(t, f)
	_, err := f.store.db.Exec("INSERT INTO app_staff_usage(month,app_id,tenant,used) VALUES(?,?,?,2) ON CONFLICT(month,app_id,tenant) DO UPDATE SET used=2", staffMonth(), cfg.AppID, cfg.TenantKey)
	must(err)
	calls := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) { calls++; return 200, M{"code": 0}, nil })
	externalSteps(f, 3)
	f.app.staffDeliver(context.Background(), cfg, func() string { _, r := readFeishuAppConfigSnapshot(f.store.db); return r }())
	eq(t, calls, 0)
	var attempts int
	must(f.store.db.QueryRow("SELECT attempts FROM app_staff_external").Scan(&attempts))
	eq(t, attempts, 0)
}

func TestStaffExternalSupersededCreateReusesLearnedTaskID(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	b := externalBooking(t, f)
	creates, patches := 0, 0
	taskDescription := ""
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if r.Method == "POST" {
			creates++
			taskDescription = s(body, "description")
			f.status(f.req("reception", "staff", "POST", M{"action": "reschedule", "id": b["id"], "version": b["updatedAt"], "start": s(b, "start")[:10] + "T12:00", "end": s(b, "end")[:10] + "T13:00", "location": "在途改期", "confirm": "确认"}, nil), 200)
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_inflight"}}}, nil
		}
		if r.Method == "GET" {
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_inflight", "description": taskDescription, "members": []any{M{"id": "ou_alice", "type": "user", "role": "assignee"}}}}}, nil
		}
		patches++
		if !strings.Contains(s(obj(body["task"]), "summary"), "待重新确认") {
			t.Fatal("old response suppressed newer arrangement")
		}
		return 200, M{"code": 0}, nil
	})
	externalSteps(f, 4)
	eq(t, creates, 1)
	eq(t, patches, 1)
}

func TestStaffExternalBitableIsTextOnlyAndUsesOriginalRecord(t *testing.T) {
	f := staffFixture(t)
	externalSettings(t, f, M{"bitable": true})
	b := externalBooking(t, f)
	creates, updates := 0, 0
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		fields := obj(body["fields"])
		if len(fields) != 8 {
			t.Fatal("unexpected fields exported")
		}
		for _, v := range fields {
			if _, ok := v.(string); !ok {
				t.Fatal("manager table must use documented text columns")
			}
		}
		if r.Method == "POST" {
			creates++
			if !match(`^[a-f0-9-]{36}$`, r.URL.Query().Get("client_token")) {
				t.Fatal("missing UUIDv4 query token")
			}
			return 200, M{"code": 0, "data": M{"record": M{"record_id": "rec_local"}}}, nil
		}
		updates++
		if r.Method != "PUT" || !strings.HasSuffix(r.URL.Path, "/rec_local") {
			t.Fatal("record recreated instead of updated")
		}
		return 200, M{"code": 0}, nil
	})
	externalSteps(f, 2)
	b = find(f.snapshot().Bookings, s(b, "id"))
	f.status(f.req("reception", "staff", "POST", M{"action": "cancel", "id": b["id"], "version": b["updatedAt"], "reason": "取消测试", "confirm": "确认"}, nil), 200)
	externalSteps(f, 2)
	eq(t, creates, 1)
	eq(t, updates, 1)
}

func externalLiveBooking(t *testing.T, f *fixture) M {
	t.Helper()
	day := staffToday()
	f.status(f.req("alice", "members/"+f.ids["alice"], "PATCH", M{"availability": M{"mode": "dates", "overrides": []any{M{"date": day, "slots": []any{M{"start": "00:00", "end": "24:00"}}}}}}, nil), 200)
	b := staffBooking(t, f, M{"start": day + "T00:00", "end": day + "T23:59"})
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	return find(f.snapshot().Bookings, s(b, "id"))
}

func TestStaffExternalTaskCompletionAndReopenRoundTrip(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	b := externalLiveBooking(t, f)
	done := "0"
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if r.Method == "POST" {
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_roundtrip"}}}, nil
		}
		if r.Method == "GET" {
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_roundtrip", "completed_at": done, "members": []any{M{"id": "ou_alice", "type": "user", "role": "assignee"}}}}}, nil
		}
		t.Fatal("unnecessary echo write after remote completion")
		return 0, nil, nil
	})
	externalSteps(f, 1)
	done = "1800000000000"
	externalSteps(f, 1)
	state := f.snapshot()
	current := find(state.Bookings, s(b, "id"))
	eq(t, s(current, "status"), "confirmed")
	if !yes(staffExecution(state, current, f.ids["alice"]), "done") {
		t.Fatal("remote completion did not return")
	}
	_, err := f.store.db.Exec("UPDATE app_staff_external SET polled_at=0")
	must(err)
	done = "0"
	externalSteps(f, 1)
	state = f.snapshot()
	current = find(state.Bookings, s(b, "id"))
	if yes(staffExecution(state, current, f.ids["alice"]), "done") {
		t.Fatal("remote reopen did not return")
	}
	eq(t, s(current, "status"), "confirmed")
}

func TestStaffExternalLateCompletionCannotAffectNewRound(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	b := externalLiveBooking(t, f)
	changed := false
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if r.Method == "POST" {
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_stale"}}}, nil
		}
		if r.Method == "GET" {
			if !changed {
				changed = true
				f.status(f.req("reception", "staff", "POST", M{"action": "restart-confirmation", "id": b["id"], "version": b["updatedAt"], "confirm": "确认"}, nil), 200)
			}
			return 200, M{"code": 0, "data": M{"task": M{"guid": "task_stale", "completed_at": "1800000000000", "members": []any{M{"id": "ou_alice", "type": "user", "role": "assignee"}}}}}, nil
		}
		return 200, M{"code": 0}, nil
	})
	externalSteps(f, 2)
	state := f.snapshot()
	current := find(state.Bookings, s(b, "id"))
	eq(t, s(current, "status"), "pending")
	if yes(staffExecution(state, current, f.ids["alice"]), "done") {
		t.Fatal("stale remote completion affected new round")
	}
}

func TestStaffExternalRetiredUncertainResourceMustVerifyBeforeDelete(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	b := externalBooking(t, f)
	externalTransport(f, func(*http.Request, M) (int, M, error) { return 0, nil, errors.New("lost response") })
	externalSteps(f, 1)
	f.status(f.req("reception", "staff", "POST", M{"action": "cancel", "id": b["id"], "version": b["updatedAt"], "reason": "测试", "confirm": "确认"}, nil), 200)
	var id string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_external").Scan(&id))
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-retry", "id": id, "remoteId": "task_unrelated"}, nil), 200)
	deletes := 0
	externalTransport(f, func(r *http.Request, _ M) (int, M, error) {
		if r.Method == "DELETE" {
			deletes++
		}
		return 200, M{"code": 0, "data": M{"task": M{"guid": "task_unrelated", "description": "different booking", "members": []any{M{"id": "ou_alice", "type": "user", "role": "assignee"}}}}}, nil
	})
	externalSteps(f, 1)
	eq(t, deletes, 0)
}

func TestStaffExternalRestoreStopsSynchronizationAndExcludesRuntime(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true, "bitable": true})
	b := externalBooking(t, f)
	f.status(f.req("alice", "staff", "POST", M{"action": "work-complete", "id": b["id"], "round": b["staffRound"], "notes": "执行完成"}, nil), 200)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	for _, text := range []string{"base_local", "ou_alice", "app_staff_external", "monthlyBudget"} {
		if strings.Contains(string(backup.raw), text) {
			t.Fatal("runtime data leaked to backup")
		}
	}
	f.status(f.req("admin", "restore", "POST", M{"backup": backup.body, "confirm": "恢复备份"}, nil), 200)
	cfg := readStaffExternalConfig(f.store.db)
	if cfg.Tasks || cfg.Calendar || cfg.Bitable {
		t.Fatal("restore kept automatic external sends enabled")
	}
	state := f.snapshot()
	current := find(state.Bookings, s(b, "id"))
	if !yes(staffExecution(state, current, f.ids["alice"]), "done") {
		t.Fatal("execution audit lost through backup")
	}
}

func TestStaffExternalUnbindImmediatelyRetiresSyncedCalendar(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"calendar": true})
	externalBooking(t, f)
	deleted := 0
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if r.Method == "DELETE" {
			deleted++
			return 200, M{"code": 0}, nil
		}
		if strings.HasSuffix(r.URL.Path, "/attendees") {
			if r.Method == "GET" {
				return 200, M{"code": 0, "data": M{"items": []any{M{"type": "user", "user_id": "ou_alice", "attendee_id": "att_existing", "rsvp_status": "needs_action"}}, "has_more": false}}, nil
			}
			t.Fatal("existing invite must not be sent twice")
		}
		return 200, M{"code": 0, "data": M{"event": M{"event_id": "event_unbind"}}}, nil
	})
	externalSteps(f, 3)
	f.status(f.req("alice", "staff", "POST", M{"action": "unbind"}, nil), 200)
	externalSteps(f, 2)
	eq(t, deleted, 1)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_external").Scan(&status))
	eq(t, status, "cancelled")
}

func TestStaffExternalInvitationTimeoutRechecksExistingAttendee(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"calendar": true})
	externalBooking(t, f)
	added := false
	posts := 0
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if strings.HasSuffix(r.URL.Path, "/attendees") {
			if r.Method == "GET" {
				items := []any{}
				if added {
					items = append(items, M{"type": "user", "user_id": "ou_alice", "attendee_id": "att_timeout", "rsvp_status": "needs_action"})
				}
				return 200, M{"code": 0, "data": M{"items": items, "has_more": false}}, nil
			}
			posts++
			added = true
			return 0, nil, errors.New("invitation accepted but response lost")
		}
		return 200, M{"code": 0, "data": M{"event": M{"event_id": "event_timeout"}}}, nil
	})
	externalSteps(f, 2)
	_, err := f.store.db.Exec("UPDATE app_staff_external SET next_at=0")
	must(err)
	externalSteps(f, 2)
	eq(t, posts, 1)
	var status, attendee string
	must(f.store.db.QueryRow("SELECT status,attendee_id FROM app_staff_external").Scan(&status, &attendee))
	eq(t, status, "synced")
	eq(t, attendee, "att_timeout")
}

func TestStaffExternalExecutionIsPerPersonAndRejectsOtherRounds(t *testing.T) {
	f := staffFixture(t)
	f.status(f.req("admin", "members/"+f.ids["bob"], "PATCH", M{"workRoles": []any{"photographer", "assistant"}}, nil), 200)
	staffBind(t, f, "alice", "ou_alice")
	staffBind(t, f, "bob", "ou_bob")
	externalSettings(t, f, M{"tasks": true})
	day := time.Now().Add(48 * time.Hour).In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01-02")
	b := staffBooking(t, f, M{"assistantIds": []any{f.ids["bob"]}, "start": day + "T10:00", "end": day + "T11:00"})
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	f.status(f.req("alice", "staff", "POST", M{"action": "work-complete", "id": b["id"], "round": b["staffRound"]}, nil), 409)
	f.status(f.req("bob", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	f.status(f.req("bob", "staff", "POST", M{"action": "work-complete", "id": b["id"], "round": b["staffRound"], "notes": "助理准备完成"}, nil), 200)
	state := f.snapshot()
	current := find(state.Bookings, s(b, "id"))
	eq(t, s(current, "status"), "confirmed")
	if !yes(staffExecution(state, current, f.ids["bob"]), "done") || yes(staffExecution(state, current, f.ids["alice"]), "done") {
		t.Fatal("one worker completed someone else's job")
	}
	var rows int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_external WHERE kind='task'").Scan(&rows))
	eq(t, rows, 2)
	f.status(f.req("reception", "staff", "POST", M{"action": "restart-confirmation", "id": b["id"], "version": current["updatedAt"], "confirm": "确认"}, nil), 200)
	f.status(f.req("bob", "staff", "POST", M{"action": "work-complete", "id": b["id"], "round": b["staffRound"]}, nil), 409)
}

func TestStaffExternalMemberBindingSurvivesLoginAccountDisable(t *testing.T) {
	f := staffFixture(t)
	id := f.ids["alice"]
	r := f.req("admin", "staff", "POST", M{"action": "invite-code", "memberId": id}, nil)
	f.status(r, 200)
	staffSend(t, f, "ou_independent", "message", "im_claim_independent", M{"text": "绑定 " + s(obj(r.body["staff"]), "code")})
	var invite string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_invites WHERE member_id=?", id).Scan(&invite))
	f.status(f.req("admin", "staff", "POST", M{"action": "approve-binding", "id": invite, "confirm": "确认"}, nil), 200)
	_, err := f.store.db.Exec("UPDATE app_accounts SET enabled=0 WHERE member_id=?", id)
	must(err)
	staffSend(t, f, "ou_independent", "message", "im_without_login", M{"text": "今日安排"})
	var failures int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE status='failed'").Scan(&failures))
	eq(t, failures, 0)
}

func TestStaffExternalWrongManualResourceCanBeCorrected(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	externalBooking(t, f)
	externalTransport(f, func(*http.Request, M) (int, M, error) { return 0, nil, errors.New("unknown creation") })
	externalSteps(f, 1)
	var id, raw string
	must(f.store.db.QueryRow("SELECT id,body FROM app_staff_external").Scan(&id, &raw))
	body := M{}
	must(json.Unmarshal([]byte(raw), &body))
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-retry", "id": id, "remoteId": "wrong_id"}, nil), 200)
	patched := ""
	externalTransport(f, func(r *http.Request, payload M) (int, M, error) {
		if r.Method == "GET" {
			guid := "wrong_id"
			desc := "other booking"
			if strings.HasSuffix(r.URL.Path, "/correct_id") {
				guid = "correct_id"
				desc = staffTaskDescription(s(body, "description"))
			}
			return 200, M{"code": 0, "data": M{"task": M{"guid": guid, "description": desc, "members": []any{M{"id": "ou_alice", "role": "assignee", "type": "user"}}}}}, nil
		}
		patched = r.URL.Path
		return 200, M{"code": 0}, nil
	})
	externalSteps(f, 1)
	eq(t, patched, "")
	f.status(f.req("admin", "staff", "POST", M{"action": "sync-retry", "id": id, "remoteId": "correct_id"}, nil), 200)
	externalSteps(f, 1)
	if !strings.HasSuffix(patched, "/correct_id") {
		t.Fatal("corrected resource ID was ignored")
	}
}

func TestStaffExternalUncreatedTaskWaitsForNewConfirmation(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	b := externalBooking(t, f)
	f.status(f.req("reception", "staff", "POST", M{"action": "restart-confirmation", "id": b["id"], "version": b["updatedAt"], "confirm": "确认"}, nil), 200)
	creates := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		creates++
		return 200, M{"code": 0, "data": M{"task": M{"guid": "task_after_reconfirm"}}}, nil
	})
	externalSteps(f, 2)
	eq(t, creates, 0)
	b = find(f.snapshot().Bookings, s(b, "id"))
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	externalSteps(f, 2)
	eq(t, creates, 1)
}

func TestStaffExternalTaskDescriptionStopsIfSystemMarkersMissing(t *testing.T) {
	merged, ok := staffMergeTaskDescription(staffTaskDescription("旧地点")+"\n现场备注", "新地点")
	if !ok || !strings.Contains(merged, "新地点") || !strings.Contains(merged, "现场备注") || strings.Contains(merged, "旧地点") {
		t.Fatal("system/user partition merge incorrect")
	}
	if _, ok = staffMergeTaskDescription("只保留了用户备注", "新的系统信息"); ok {
		t.Fatal("would overwrite notes after losing delimiters")
	}
}

func TestStaffExternalEmployeeCompletesEntireCardFlowWithoutSystemAccount(t *testing.T) {
	f := staffFixture(t)
	r := f.req("admin", "members", "POST", memberData("card_only_assistant", "assistant"), nil)
	f.status(r, 200)
	member := s(r.body, "id")
	r = f.req("admin", "staff", "POST", M{"action": "invite-code", "memberId": member}, nil)
	f.status(r, 200)
	staffSend(t, f, "ou_card_only", "message", "im_invitation_only", M{"text": "绑定 " + s(obj(r.body["staff"]), "code")})
	var invite string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_invites WHERE member_id=?", member).Scan(&invite))
	f.status(f.req("admin", "staff", "POST", M{"action": "approve-binding", "id": invite, "confirm": "确认"}, nil), 200)
	day := time.Now().Add(48 * time.Hour).In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01-02")
	b := staffBooking(t, f, M{"assistantIds": []any{member}, "start": day + "T10:00", "end": day + "T11:00"})
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	click := func(action string, form M) {
		var token, job string
		must(f.store.db.QueryRow("SELECT id,job_id FROM app_staff_actions WHERE member_id=? AND json_extract(command,'$.action')=? ORDER BY rowid DESC LIMIT 1", member, action).Scan(&token, &job))
		message := "om_" + token
		_, err := f.store.db.Exec("UPDATE app_staff_jobs SET message_id=? WHERE id=?", message, job)
		must(err)
		staffSend(t, f, "ou_card_only", "action", message, M{"token": token, "form": form})
	}
	click("accept", M{})
	click("work-complete-form", M{})
	click("work-complete", M{"notes": "只在飞书完成助理任务"})
	state := f.snapshot()
	current := find(state.Bookings, s(b, "id"))
	eq(t, s(current, "status"), "confirmed")
	work := staffExecution(state, current, member)
	eq(t, yes(work, "done"), true)
	eq(t, s(work, "notes"), "只在飞书完成助理任务")
	var accounts, failures int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_accounts WHERE member_id=?", member).Scan(&accounts))
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE status='failed'").Scan(&failures))
	eq(t, accounts, 0)
	eq(t, failures, 0)
}

func TestStaffExternalDisabledAndIdleWorkerDoesNotWrite(t *testing.T) {
	f := staffFixture(t)
	changes := func() int { var n int; must(f.store.db.QueryRow("SELECT total_changes()").Scan(&n)); return n }
	before := changes()
	externalSteps(f, 3)
	eq(t, changes(), before)
	externalSettings(t, f, M{"tasks": true})
	before = changes()
	externalSteps(f, 3)
	eq(t, changes(), before)
}
