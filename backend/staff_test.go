package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func staffFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_staff", "appSecret": "staff-private-secret", "tenantKey": "tenant_staff"}}, nil), 200)
	for _, key := range []string{"alice", "bob", "reception"} {
		_, err := f.store.db.Exec("INSERT INTO app_accounts(member_id,username,password_hash) VALUES(?,?,?)", f.ids[key], key, "test-disabled-password-hash")
		if err != nil {
			t.Fatal(err)
		}
	}
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": true}, nil), 200)
	return f
}
func staffBooking(t *testing.T, f *fixture, extra M) M {
	t.Helper()
	r := f.req("reception", "bookings", "POST", f.booking("alice", merge(M{"responsibleId": f.ids["reception"]}, extra)), nil)
	f.status(r, 200)
	return find(f.snapshot().Bookings, s(r.body, "id"))
}
func staffSend(t *testing.T, f *fixture, open, kind, message string, body M) {
	t.Helper()
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	if err := f.app.staffCapture(rev, randomID(16), cfg.TenantKey, open, message, kind, body); err != nil {
		t.Fatal(err)
	}
	f.app.staffProcessInbox()
}
func staffBind(t *testing.T, f *fixture, user, open string) {
	t.Helper()
	res := f.req(user, "staff", "POST", M{"action": "binding-code"}, nil)
	f.status(res, 200)
	code := s(obj(res.body["staff"]), "code")
	if code == "" {
		t.Fatal("missing binding code")
	}
	staffSend(t, f, open, "message", "im_binding", M{"text": "绑定 " + code})
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", f.ids[user]).Scan(&count))
	if count != 1 {
		var err string
		_ = f.store.db.QueryRow("SELECT error FROM app_staff_inbox WHERE status='failed' LIMIT 1").Scan(&err)
		t.Fatalf("binding missing: %s", err)
	}
}
func TestStaffBindingScopeReplayAndUnbind(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	res := f.req("alice", "staff", "GET", nil, nil)
	f.status(res, 200)
	if !yes(res.body, "bound") {
		t.Fatal("self binding state missing")
	}
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	if f.app.staffCapture(rev, "wrong", "other_tenant", "ou_alice", "x", "message", M{"text": "今日安排"}) == nil {
		t.Fatal("wrong tenant accepted")
	}
	if err := f.app.staffCapture(rev, "same_event", cfg.TenantKey, "ou_alice", "x", "message", M{"text": "菜单"}); err != nil {
		t.Fatal(err)
	}
	if err := f.app.staffCapture(rev, "same_event", cfg.TenantKey, "ou_alice", "x", "message", M{"text": "菜单"}); err != nil {
		t.Fatal(err)
	}
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE id='same_event'").Scan(&count))
	if count != 1 {
		t.Fatal("duplicate capture was not deduplicated")
	}
	f.status(f.req("bob", "staff", "POST", M{"action": "unbind", "memberId": f.ids["alice"]}, nil), 403)
	f.status(f.req("alice", "staff", "POST", M{"action": "unbind"}, nil), 200)
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", f.ids["alice"]).Scan(&count))
	if count != 0 {
		t.Fatal("binding remained after unbind")
	}
}

func TestStaffAssistantConfirmationAndStaleVersion(t *testing.T) {
	f := staffFixture(t)
	r := f.req("admin", "members", "POST", memberData("assistant", "assistant"), nil)
	f.status(r, 200)
	id := s(r.body, "id")
	b := staffBooking(t, f, M{"assistantIds": []any{id}})
	if !containsStrings(awaiting(b), id) || s(b, "status") != "pending" {
		t.Fatal("assistant is not required")
	}
	f.status(f.req("bob", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 403)
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	current := find(f.snapshot().Bookings, s(b, "id"))
	if s(current, "status") != "pending" {
		t.Fatal("appointment confirmed before assistant")
	}
	f.status(f.req("alice", "staff", "POST", M{"action": "reject", "reason": "不应执行", "id": b["id"], "version": b["staffVersion"]}, nil), 409)
	f.status(f.req("assistant", "staff", "POST", M{"action": "accept", "id": b["id"], "version": current["staffVersion"]}, nil), 200)
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "confirmed" {
		t.Fatal("all accepted did not confirm")
	}
}

func TestStaffDeclineReassignAndSpecifiedCancellationPreservesMoney(t *testing.T) {
	for _, specified := range []bool{false, true} {
		t.Run(fmt.Sprint(specified), func(t *testing.T) {
			f := staffFixture(t)
			extra := M{}
			if specified {
				extra["specifiedMemberIds"] = []any{f.ids["alice"]}
			}
			b := staffBooking(t, f, extra)
			f.status(f.req("reception", "payments", "POST", M{"bookingId": b["id"], "type": "receipt", "date": "2026-12-23", "amountCents": 10000, "method": "wechat"}, nil), 200)
			f.status(f.req("alice", "staff", "POST", M{"action": "reject", "id": b["id"], "version": b["staffVersion"], "reason": ""}, nil), 400)
			f.status(f.req("alice", "staff", "POST", M{"action": "reject", "id": b["id"], "version": b["staffVersion"], "reason": "当天无法到场"}, nil), 200)
			st := f.snapshot()
			next := find(st.Bookings, s(b, "id"))
			if bookingNet(st, s(b, "id")) != 10000 || len(st.Payments) != 1 {
				t.Fatal("decline changed money")
			}
			if specified {
				if s(next, "status") != "cancelled" || s(next, "photographerId") != f.ids["alice"] {
					t.Fatal("specified decline did not cancel without reassign")
				}
			} else {
				if s(next, "photographerId") != f.ids["bob"] || s(next, "status") != "pending" || s(st.Payments[0], "photographerId") != f.ids["bob"] {
					t.Fatal("ordinary decline did not atomically reassign")
				}
			}
		})
	}
}

func TestStaffNoReplacementAndRepeatDeclineCancels(t *testing.T) {
	f := staffFixture(t)
	b := staffBooking(t, f, nil)
	f.status(f.req("alice", "staff", "POST", M{"action": "reject", "id": b["id"], "version": b["staffVersion"], "reason": "不方便"}, nil), 200)
	b = find(f.snapshot().Bookings, s(b, "id"))
	f.status(f.req("bob", "staff", "POST", M{"action": "reject", "id": b["id"], "version": b["staffVersion"], "reason": "也无法到场"}, nil), 200)
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "cancelled" {
		t.Fatal("declined staff selected again instead of cancel")
	}
}

func TestStaffApprovalSelfReviewAndConcurrentConflict(t *testing.T) {
	f := staffFixture(t)
	drafts := []M{}
	for i := 0; i < 2; i++ {
		r := f.req("reception", "staff", "POST", M{"action": "request-draft", "booking": f.booking("alice", M{"responsibleId": f.ids["reception"]}), "approverId": f.ids["reception"]}, nil)
		f.status(r, 200)
		id := s(obj(r.body["staff"]), "id")
		draft := find(f.snapshot().StaffWorkflows, id)
		if len(f.snapshot().Bookings) != 0 {
			t.Fatal("draft reserved an appointment")
		}
		f.status(f.req("reception", "staff", "POST", M{"action": "request-submit", "id": id, "version": draft["version"]}, nil), 200)
		drafts = append(drafts, find(f.snapshot().StaffWorkflows, id))
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, draft := range drafts {
		wg.Add(1)
		go func(d M) {
			defer wg.Done()
			res := f.req("reception", "staff", "POST", M{"action": "request-approve", "id": d["id"], "version": d["version"]}, nil)
			codes <- res.code
		}(draft)
	}
	wg.Wait()
	close(codes)
	success := 0
	for code := range codes {
		if code == 200 {
			success++
		} else if code != 409 {
			t.Fatalf("unexpected concurrent approval status %d", code)
		}
	}
	if success != 1 || len(f.snapshot().Bookings) != 1 {
		t.Fatal("conflicting approvals double-booked")
	}
	st := f.snapshot()
	approved := 0
	for _, r := range st.StaffWorkflows {
		if s(r, "kind") == "request" && s(r, "status") == "approved" {
			approved++
			if s(r, "processedBy") != f.ids["reception"] {
				t.Fatal("self approval was not recorded")
			}
		}
	}
	if approved != 1 {
		t.Fatal("request states not atomic")
	}
}

func TestStaffRequestWithdrawalRejectionAndPermissions(t *testing.T) {
	f := staffFixture(t)
	res := f.req("alice", "staff", "POST", M{"action": "request-draft", "booking": f.booking("alice", M{"responsibleId": f.ids["reception"]}), "approverId": f.ids["reception"]}, nil)
	f.status(res, 200)
	id := s(obj(res.body["staff"]), "id")
	r := find(f.snapshot().StaffWorkflows, id)
	f.status(f.req("alice", "staff", "POST", M{"action": "request-submit", "id": id, "version": r["version"]}, nil), 200)
	r = find(f.snapshot().StaffWorkflows, id)
	f.status(f.req("alice", "staff", "POST", M{"action": "request-approve", "id": id, "version": r["version"]}, nil), 403)
	f.status(f.req("reception", "staff", "POST", M{"action": "request-deny", "id": id, "version": r["version"], "reason": ""}, nil), 400)
	f.status(f.req("reception", "staff", "POST", M{"action": "request-deny", "id": id, "version": r["version"], "reason": "需要改时间"}, nil), 200)
	r = find(f.snapshot().StaffWorkflows, id)
	f.status(f.req("alice", "staff", "POST", M{"action": "request-resubmit", "id": id, "version": r["version"]}, nil), 200)
	if len(f.snapshot().Bookings) != 0 {
		t.Fatal("rejection created appointment")
	}
}

func TestStaffRescheduleConflictCancelAndQuery(t *testing.T) {
	f := staffFixture(t)
	b := staffBooking(t, f, nil)
	// A second booking consumes the proposed time.
	other := staffBooking(t, f, M{"start": "2026-12-23T14:00", "end": "2026-12-23T15:00"})
	_ = other
	old := jsonText(find(f.snapshot().Bookings, s(b, "id")))
	f.status(f.req("reception", "staff", "POST", M{"action": "reschedule", "id": b["id"], "version": b["updatedAt"], "start": "2026-12-23T14:00", "end": "2026-12-23T15:00", "location": "新地点", "confirm": "确认"}, nil), 409)
	if jsonText(find(f.snapshot().Bookings, s(b, "id"))) != old {
		t.Fatal("failed reschedule changed original")
	}
	f.status(f.req("alice", "staff", "POST", M{"action": "cancel", "id": b["id"], "version": b["updatedAt"], "reason": "越权", "confirm": "确认"}, nil), 403)
	f.status(f.req("reception", "staff", "POST", M{"action": "cancel", "id": b["id"], "version": b["updatedAt"], "reason": "客户改天再约", "confirm": "确认"}, nil), 200)
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "cancelled" {
		t.Fatal("cancel did not release appointment")
	}
	result := f.req("reception", "staff?kind=availability&date=2026-12-23&duration=60&memberId="+f.ids["alice"], "GET", nil, nil)
	f.status(result, 200)
	if len(arr(result.body["rows"])) == 0 {
		t.Fatal("availability returned no free intervals")
	}
	f.status(f.req("alice", "staff?kind=availability&date=2026-12-23&memberId="+f.ids["bob"], "GET", nil, nil), 403)
}

func TestStaffCardsDurableDispatcherAndMessageCorrelation(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, M{"notes": "INTERNAL_PRIVATE", "pricing": M{"mode": "custom", "unitPriceCents": 88888}})
	var id, raw string
	must(f.store.db.QueryRow("SELECT id,body FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE '%booking:%'", f.ids["alice"]).Scan(&id, &raw))
	if strings.Contains(raw, "INTERNAL_PRIVATE") || strings.Contains(raw, "88888") {
		t.Fatal("task card leaked private data")
	}
	// Record simulated successful delivery. Extract the opaque accept token.
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET message_id='om_staff_test',status='sent' WHERE id=?", id)
	must(err)
	var token string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_actions WHERE job_id=? AND json_extract(command,'$.action')='accept'", id).Scan(&token))
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	event := M{"schema": "2.0", "header": M{"event_id": "official_accept", "event_type": "card.action.trigger", "app_id": cfg.AppID, "tenant_key": cfg.TenantKey}, "event": M{"operator": M{"open_id": "ou_alice", "tenant_key": cfg.TenantKey}, "action": M{"tag": "button", "value": M{"staff_action": token}}, "context": M{"open_message_id": "om_staff_test"}}}
	result, err := f.app.staffDispatcher(cfg, rev).Do(context.Background(), []byte(jsonText(event)))
	if err != nil || result == nil {
		t.Fatal("official dispatcher did not accept callback")
	}
	before := s(find(f.snapshot().Bookings, s(b, "id")), "status")
	if before != "pending" {
		t.Fatal("websocket callback executed business synchronously")
	}
	f.app.staffProcessInbox()
	after := find(f.snapshot().Bookings, s(b, "id"))
	if s(after, "status") != "confirmed" {
		var issue string
		_ = f.store.db.QueryRow("SELECT error FROM app_staff_inbox WHERE id='official_accept'").Scan(&issue)
		t.Fatalf("queued callback did not confirm: %s", issue)
	}
	revBefore := f.snapshot().Revision
	_, _ = f.app.staffDispatcher(cfg, rev).Do(context.Background(), []byte(jsonText(event)))
	f.app.staffProcessInbox()
	if f.snapshot().Revision != revBefore {
		t.Fatal("duplicate websocket event repeated business")
	}
	obj(event["header"])["event_id"] = "same_action_new_event"
	_, _ = f.app.staffDispatcher(cfg, rev).Do(context.Background(), []byte(jsonText(event)))
	f.app.staffProcessInbox()
	var replayStatus string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_inbox WHERE id='same_action_new_event'").Scan(&replayStatus))
	if replayStatus != "done" || f.snapshot().Revision != revBefore {
		t.Fatal("repeated click with a new event id was not idempotent")
	}
}

type staffTransport func(*http.Request) (*http.Response, error)

func (f staffTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestStaffDeliveryChecksBusinessCodeAndStoresMessageID(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	_ = staffBooking(t, f, nil)
	calls := 0
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"code":0,"data":{"message_id":"om_delivered"}}`
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			body = `{"code":0,"tenant_access_token":"staff-test-token","expire":7200}`
		} else {
			var payload M
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if r.Method == "POST" && s(payload, "receive_id") != "ou_alice" {
				t.Fatal("wrong recipient")
			}
			if strings.Contains(s(payload, "content"), "_signature") {
				t.Fatal("internal metadata sent to Feishu")
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	f.app.staffDeliver(context.Background(), cfg, rev)
	// A successful create first records the ID; the next delivery reconciles
	// its exact current body in case create UUID deduplication returned old content.
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET status='cancelled' WHERE message_id='' ")
	must(err)
	f.app.staffDeliver(context.Background(), cfg, rev)
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE message_id='om_delivered' AND status='sent'").Scan(&count))
	if count != 1 || calls < 1 {
		t.Fatal("successful delivery not correlated")
	}
}

func TestStaffBackupRoundTripAndRestoreInvalidatesRuntime(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, nil)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	if strings.Contains(string(backup.raw), "staff-private-secret") || strings.Contains(string(backup.raw), "ou_alice") {
		t.Fatal("runtime binding or secret in backup")
	}
	restored := validateBackup(backup.body)
	if !yes(find(restored.Bookings, s(b, "id")), "staffManaged") {
		t.Fatal("task feedback metadata lost on backup validation")
	}
	// Restore endpoint expects its established confirmation field.
	payload := M{"backup": backup.body, "confirm": "恢复备份"}
	response := f.req("admin", "restore", "POST", payload, nil)
	// Existing restore API may wrap backup data, checked below by its contract.
	f.status(response, 200)
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings").Scan(&count))
	if count != 0 || yes(f.snapshot().Settings, "staffCollaborationEnabled") {
		t.Fatal("restore retained live identities or auto-send")
	}
}

func TestStaffBindingCodeExpirationAndWorkerDoesNotWriteOnIdle(t *testing.T) {
	f := staffFixture(t)
	r := f.req("alice", "staff", "POST", M{"action": "binding-code"}, nil)
	f.status(r, 200)
	_, err := f.store.db.Exec("UPDATE app_staff_codes SET expires=?", time.Now().Add(-time.Second).Unix())
	must(err)
	staffSend(t, f, "ou_unknown", "message", "msg", M{"text": "绑定 " + s(obj(r.body["staff"]), "code")})
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings").Scan(&count))
	if count != 0 {
		t.Fatal("expired code bound identity")
	}
	before := f.snapshot().Revision
	f.app.staffProcessInbox()
	if f.snapshot().Revision != before {
		t.Fatal("idle worker advanced global revision")
	}
}

func TestStaffOlderBookingsRequireExplicitActivationAndDraftIdempotency(t *testing.T) {
	f := newFixture(t)
	legacy := staffBooking(t, f, nil)
	if yes(legacy, "staffManaged") {
		t.Fatal("old booking activated without consent")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_staff", "appSecret": "secret", "tenantKey": "tenant_staff"}}, nil), 200)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": true}, nil), 200)
	if yes(find(f.snapshot().Bookings, s(legacy, "id")), "staffManaged") {
		t.Fatal("enabling service migrated old booking silently")
	}
	f.status(f.req("reception", "staff", "POST", M{"action": "activate", "id": legacy["id"], "responsibleId": f.ids["reception"], "version": legacy["updatedAt"]}, nil), 200)
	if !yes(find(f.snapshot().Bookings, s(legacy, "id")), "staffManaged") {
		t.Fatal("explicit activation failed")
	}
	booking := f.booking("alice", M{"start": "2026-12-24T10:00", "end": "2026-12-24T12:00", "responsibleId": f.ids["reception"]})
	payload := M{"action": "request-draft", "booking": booking, "approverId": f.ids["reception"], "requestId": "stable-application-request"}
	first := f.req("reception", "staff", "POST", payload, nil)
	f.status(first, 200)
	second := f.req("reception", "staff", "POST", payload, nil)
	f.status(second, 200)
	if s(obj(first.body["staff"]), "id") != s(obj(second.body["staff"]), "id") {
		t.Fatal("repeated draft submission created duplicate requests")
	}
}

func TestStaffRoundRobinPersistsAndLessBusyCandidateWins(t *testing.T) {
	f := staffFixture(t)
	for _, name := range []string{"carol", "dora"} {
		r := f.req("admin", "members", "POST", memberData(name, "photographer"), nil)
		f.status(r, 200)
		f.ids[name] = s(r.body, "id")
	}
	b := staffBooking(t, f, nil)
	st := f.snapshot()
	chosen := []string{}
	for round := 0; round < 2; round++ {
		_, err := f.store.changeTxMode("", true, func(draft *State, tx *sql.Tx) {
			chosen = append(chosen, staffReplacement(draft, find(draft.Bookings, s(b, "id")), f.ids["alice"], []string{"photographer"}))
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if chosen[0] == "" || chosen[0] == chosen[1] {
		t.Fatal("equal workload did not rotate persistent cursor")
	}
	backup := validateBackup(clone[any](f.snapshot()))
	found := false
	for _, r := range backup.StaffWorkflows {
		if s(r, "kind") == "rotation" && s(r, "lastId") == chosen[1] {
			found = true
		}
	}
	if !found {
		t.Fatal("rotation cursor was not preserved in business data")
	}
	busy := find(st.Members, chosen[0])
	st.Bookings = append(st.Bookings, M{"id": "extra", "kind": "shoot", "status": "confirmed", "photographerId": s(busy, "id"), "start": "2026-12-23T15:00", "end": "2026-12-23T16:00"})
	if selected := staffReplacement(&st, b, f.ids["alice"], []string{"photographer"}); selected == s(busy, "id") {
		t.Fatal("busier candidate selected ahead of free candidates")
	}
}

func TestStaffCallbackWrongMessageAccountDisableAndConfigurationRotation(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, nil)
	var job, token string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs WHERE logical_key LIKE '%booking:%' AND member_id=?", f.ids["alice"]).Scan(&job))
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET message_id='correct-message' WHERE id=?", job)
	must(err)
	must(f.store.db.QueryRow("SELECT id FROM app_staff_actions WHERE job_id=? AND json_extract(command,'$.action')='accept'", job).Scan(&token))
	staffSend(t, f, "ou_alice", "action", "forged-message", M{"token": token})
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "pending" {
		t.Fatal("wrong message confirmed task")
	}
	_, err = f.store.db.Exec("UPDATE app_accounts SET enabled=0 WHERE member_id=?", f.ids["alice"])
	must(err)
	staffSend(t, f, "ou_alice", "action", "correct-message", M{"token": token})
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "pending" {
		t.Fatal("disabled account confirmed task")
	}
	_, oldRevision := readFeishuAppConfigSnapshot(f.store.db)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appSecret": "rotated-secret"}}, nil), 200)
	if f.app.staffCapture(oldRevision, "old-connection", "tenant_staff", "ou_alice", "correct-message", "action", M{"token": token}) == nil {
		t.Fatal("old configuration connection remained valid")
	}
}

func TestStaffDeliveryBusinessFailureIsRetryableNotSuccess(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":99991672,"msg":"private-error-must-not-escape"}`
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			body = `{"code":0,"tenant_access_token":"test-token","expire":7200}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	f.app.staffDeliver(context.Background(), cfg, rev)
	var status, message string
	var attempts int
	must(f.store.db.QueryRow("SELECT status,error,attempts FROM app_staff_jobs ORDER BY updated_at,id LIMIT 1").Scan(&status, &message, &attempts))
	if status == "sent" || attempts != 1 || !strings.Contains(message, "99991672") || strings.Contains(message, "private-error") {
		t.Fatal("HTTP 200 business error marked success or leaked server body")
	}
}

func TestStaffFailedBusinessTransactionRollsBackAuditAndOutbox(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, nil)
	before := f.snapshot()
	_, err := f.store.db.Exec(`CREATE TRIGGER staff_force_failure BEFORE UPDATE ON bookings BEGIN SELECT RAISE(ABORT,'forced test failure'); END`)
	must(err)
	res := f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil)
	if res.code < 400 {
		t.Fatal("injected storage failure reported success")
	}
	after := f.snapshot()
	if jsonText(before.Bookings) != jsonText(after.Bookings) || len(before.StaffWorkflows) != len(after.StaffWorkflows) || before.Revision != after.Revision {
		t.Fatal("failed transaction left business or audit changes")
	}
	_, err = f.store.db.Exec("DROP TRIGGER staff_force_failure")
	must(err)
}

func TestStaffQueriesCoverCrossMidnightAndDoNotTreatUnscheduledAsFree(t *testing.T) {
	f := staffFixture(t)
	st := f.snapshot()
	u := staffMemberUser(st, f.ids["alice"])
	st.Bookings = []M{{"id": "cross_midnight", "kind": "shoot", "status": "confirmed", "title": "跨夜拍摄", "start": "2026-12-30T23:00", "end": "2026-12-31T01:00", "photographerId": f.ids["alice"]}}
	rows := staffQuery(st, u, "today", M{"date": "2026-12-31"})
	if len(rows) != 1 {
		t.Fatal("cross-midnight appointment omitted")
	}
	member := find(st.Members, f.ids["alice"])
	member["availability"] = availability(M{"mode": "dates", "overrides": []any{}})
	rows = staffQuery(st, u, "availability", M{"date": "2026-12-31", "duration": 60})
	if len(rows) != 0 {
		t.Fatal("unscheduled day treated as bookable")
	}
}

func TestStaffCustomerSearchPagesWithoutLeakingOtherOwners(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	staffBind(t, f, "reception", "ou_reception")
	_, err := f.store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
		for i := 0; i < 105; i++ {
			id := fmt.Sprintf("candidate_customer_%03d", i)
			owner := f.ids["reception"]
			if i == 0 {
				owner = f.ids["alice"]
			}
			st.Customers = append(st.Customers, merge(customerInput(M{"name": fmt.Sprintf("分页客户%03d", i), "wechat": fmt.Sprintf("test_%d", i)}), M{"id": id, "ownerId": owner, "createdAt": staffNow(), "updatedAt": staffNow()}))
		}
		cfg, rev := readFeishuAppConfigSnapshot(tx)
		u := staffMemberUser(*st, f.ids["reception"])
		f.app.staffCreateForm(st, tx, cfg, rev, u, "create-large-form", nil)
		form := f.booking("alice", M{"responsibleId": f.ids["reception"], "approverId": f.ids["reception"], "customerIdQuery": "分页客户"})
		f.app.staffResolveDraft(st, tx, cfg, rev, u, form, "customer-search", "stable_customer_application", "")
	})
	if err != nil {
		t.Fatal(err)
	}
	var body, command string
	must(f.store.db.QueryRow("SELECT body FROM app_staff_jobs WHERE logical_key LIKE '%create:create-large-form'").Scan(&body))
	if !strings.Contains(body, "customerIdQuery") {
		t.Fatal("large candidate list did not switch to search")
	}
	must(f.store.db.QueryRow("SELECT command FROM app_staff_actions WHERE json_extract(command,'$.action')='candidate-page' LIMIT 1").Scan(&command))
	cmd := M{}
	must(json.Unmarshal([]byte(command), &cmd))
	_, err = f.store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
		cfg, rev := readFeishuAppConfigSnapshot(tx)
		u := staffMemberUser(*st, f.ids["reception"])
		f.app.staffCommand(st, tx, cfg, rev, u, cmd, M{}, "next-customer-page")
		options := staffOptions(*st, staffMemberUser(*st, f.ids["alice"]), "customers")
		if len(options) != 1 || s(obj(options[0]), "value") != "candidate_customer_000" {
			t.Fatal("customer search exposed other owners")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	must(f.store.db.QueryRow("SELECT body FROM app_staff_jobs WHERE logical_key LIKE '%candidate:next-customer-page'").Scan(&body))
	if !strings.Contains(body, "31—60") {
		t.Fatal("candidate next page did not advance")
	}
}

func TestStaffReadOnlyMessageDeduplicatesByMessageIDWithoutGlobalRevision(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	before := f.snapshot().Revision
	for _, id := range []string{"same_message_event_one", "same_message_event_two"} {
		if err := f.app.staffCapture(rev, id, cfg.TenantKey, "ou_alice", "single_message_id", "message", M{"text": "今日安排"}); err != nil {
			t.Fatal(err)
		}
	}
	f.app.staffProcessInbox()
	if f.snapshot().Revision != before {
		t.Fatal("read-only chat query invalidated open business forms")
	}
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE message_id='single_message_id'").Scan(&count))
	if count != 1 {
		t.Fatal("same message with different event ids processed twice")
	}
}

func TestStaffOfficialMessageEventCompletesBinding(t *testing.T) {
	f := staffFixture(t)
	res := f.req("alice", "staff", "POST", M{"action": "binding-code"}, nil)
	f.status(res, 200)
	code := s(obj(res.body["staff"]), "code")
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	event := M{"schema": "2.0", "header": M{"event_id": "official_binding_message", "event_type": "im.message.receive_v1", "app_id": cfg.AppID, "tenant_key": cfg.TenantKey}, "event": M{"sender": M{"sender_type": "user", "tenant_key": cfg.TenantKey, "sender_id": M{"open_id": "ou_official_bind"}}, "message": M{"message_id": "im_official_binding", "chat_type": "p2p", "message_type": "text", "content": jsonText(M{"text": "绑定 " + code})}}}
	_, err := f.app.staffDispatcher(cfg, rev).Do(context.Background(), []byte(jsonText(event)))
	if err != nil {
		t.Fatal(err)
	}
	f.app.staffProcessInbox()
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=? AND open_id='ou_official_bind'", f.ids["alice"]).Scan(&count))
	if count != 1 {
		t.Fatal("official single-chat event did not bind verified sender")
	}
	var raw string
	must(f.store.db.QueryRow("SELECT body FROM app_staff_inbox WHERE id='official_binding_message'").Scan(&raw))
	if strings.Contains(raw, code) {
		t.Fatal("consumed binding code remained in inbox")
	}
}

func TestStaffBusinessBackupDoesNotContainCardActionCredential(t *testing.T) {
	f := staffFixture(t)
	const credential = "DO_NOT_BACKUP_CARD_ACTION_TOKEN"
	_, err := f.store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
		cfg, rev := readFeishuAppConfigSnapshot(tx)
		f.app.staffCommand(st, tx, cfg, rev, staffMemberUser(*st, f.ids["reception"]), M{"action": "create-draft", "operationId": credential}, f.booking("alice", M{"responsibleId": f.ids["reception"], "approverId": f.ids["reception"]}), "privacy-test")
	})
	if err != nil {
		t.Fatal(err)
	}
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	if strings.Contains(string(backup.raw), credential) {
		t.Fatal("card action credential entered business backup")
	}
}
