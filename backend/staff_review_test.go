package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStaffReviewReenableRestoresCurrentUnsentCard(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, nil)
	var id string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE ?", f.ids["alice"], "%booking:"+s(b, "id")).Scan(&id))
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": false}, nil), 200)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": true}, nil), 200)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_jobs WHERE id=?", id).Scan(&status))
	if status != "pending" {
		t.Fatalf("effective unsent task must recover on reenable, got %s", status)
	}
}

func TestStaffReviewAmbiguousCreateCannotLeaveNewBodyUnpatched(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	var job string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs LIMIT 1").Scan(&job))
	posts := 0
	patched := ""
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{"message_id":"om_deduplicated_old_body"}}`
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			body = `{"code":0,"tenant_access_token":"review-ambiguous-token","expire":7200}`
		} else if r.Method == "POST" {
			posts++
			if posts == 1 {
				return nil, errors.New("simulated response loss after remote acceptance")
			}
		} else if r.Method == "PATCH" {
			var payload M
			must(json.NewDecoder(r.Body).Decode(&payload))
			patched = s(payload, "content")
			body = `{"code":0}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	f.app.staffDeliver(context.Background(), cfg, rev)
	newer := staffCard("新安排", "新时间已经保存")
	newer["_signature"] = "new-body"
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET body=?,status='pending',attempts=0,next_at=0 WHERE id=?", jsonText(newer), job)
	must(err)
	f.app.staffDeliver(context.Background(), cfg, rev)
	f.app.staffDeliver(context.Background(), cfg, rev)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_jobs WHERE id=?", job).Scan(&status))
	if posts != 2 || !strings.Contains(patched, "新时间已经保存") || status != "sent" {
		t.Fatal("deduplicated create left old message content treated as current")
	}
}

func TestStaffReviewOtherPersonsCardTokenRemainsUsable(t *testing.T) {
	f := staffFixture(t)
	r := f.req("admin", "members", "POST", memberData("review_assistant", "assistant"), nil)
	f.status(r, 200)
	id := s(r.body, "id")
	f.ids["review_assistant"] = id
	_, err := f.store.db.Exec("INSERT INTO app_accounts(member_id,username,password_hash) VALUES(?,?,?)", id, "review_assistant", "local-test-password")
	must(err)
	staffBind(t, f, "alice", "ou_alice")
	staffBind(t, f, "review_assistant", "ou_assistant")
	b := staffBooking(t, f, M{"assistantIds": []any{id}})
	tokens := map[string]string{}
	for _, person := range []string{"alice", "review_assistant"} {
		var job string
		must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE ?", f.ids[person], "%booking:"+s(b, "id")).Scan(&job))
		_, err = f.store.db.Exec("UPDATE app_staff_jobs SET message_id=? WHERE id=?", "message_"+person, job)
		must(err)
		var token string
		must(f.store.db.QueryRow("SELECT id FROM app_staff_actions WHERE job_id=? AND json_extract(command,'$.action')='accept'", job).Scan(&token))
		tokens[person] = token
	}
	staffSend(t, f, "ou_alice", "action", "message_alice", M{"token": tokens["alice"]})
	staffSend(t, f, "ou_assistant", "action", "message_review_assistant", M{"token": tokens["review_assistant"]})
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "confirmed" {
		t.Fatal("another person's response invalidated an unchanged card action")
	}
}

func TestStaffReviewDeliveryLeaseAndExpiredClaimRecovery(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	_, rev := readFeishuAppConfigSnapshot(f.store.db)
	first, err := f.app.staffClaimDelivery(rev)
	if err != nil || first == nil {
		t.Fatalf("claim: %v", err)
	}
	second, err := f.app.staffClaimDelivery(rev)
	if err != nil || second != nil {
		t.Fatal("active lease was claimed twice")
	}
	_, err = f.store.db.Exec("UPDATE app_staff_jobs SET delivery_until=? WHERE id=?", time.Now().Add(-time.Second).Unix(), first.id)
	must(err)
	recovered, err := f.app.staffClaimDelivery(rev)
	if err != nil || recovered == nil || recovered.id != first.id || recovered.token == first.token {
		t.Fatal("expired claim did not recover safely")
	}
	f.app.staffFinishDelivery(first, "old_lease_message", nil)
	var token, message string
	must(f.store.db.QueryRow("SELECT delivery_token,message_id FROM app_staff_jobs WHERE id=?", first.id).Scan(&token, &message))
	if token != recovered.token || message != "" {
		t.Fatal("old lease overwrote the new delivery")
	}
}

func TestStaffReviewCreateDeduplicationAlwaysReconcilesLatestBody(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	creates, patches := 0, 0
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{"message_id":"om_earlier_create"}}`
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			body = `{"code":0,"tenant_access_token":"local-review-token","expire":7200}`
		} else if r.Method == "POST" {
			creates++
		} else if r.Method == "PATCH" {
			patches++
			body = `{"code":0}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	f.app.staffDeliver(context.Background(), cfg, rev)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_jobs WHERE message_id='om_earlier_create'").Scan(&status))
	if status != "pending" {
		t.Fatal("create was treated as proof of current content")
	}
	f.app.staffDeliver(context.Background(), cfg, rev)
	must(f.store.db.QueryRow("SELECT status FROM app_staff_jobs WHERE message_id='om_earlier_create'").Scan(&status))
	if status != "sent" || creates != 1 || patches != 1 {
		t.Fatal("known message was not reconciled with PATCH")
	}
}

func TestStaffReviewLeaseSchemaMigrationPreservesExistingJobs(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	var id string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs LIMIT 1").Scan(&id))
	for _, column := range []string{"delivery_token", "delivery_until"} {
		_, err := f.store.db.Exec("ALTER TABLE app_staff_jobs DROP COLUMN " + column)
		must(err)
	}
	tx, err := f.store.db.Begin()
	must(err)
	defer tx.Rollback()
	must(migrateStaffDelivery(tx))
	must(migrateStaffDelivery(tx))
	must(tx.Commit())
	var token string
	var until int64
	must(f.store.db.QueryRow("SELECT delivery_token,delivery_until FROM app_staff_jobs WHERE id=?", id).Scan(&token, &until))
	if token != "" || until != 0 {
		t.Fatal("migration lost an existing job")
	}
}

func TestStaffReviewRestartIsExplicitAndResendDoesNotResetAcceptedTasks(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, nil)
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	b = find(f.snapshot().Bookings, s(b, "id"))
	at := s(confirmationState(b), f.ids["alice"])
	round := s(b, "staffRound")
	f.status(f.req("reception", "staff", "POST", M{"action": "resend", "id": b["id"]}, nil), 200)
	current := find(f.snapshot().Bookings, s(b, "id"))
	if s(confirmationState(current), f.ids["alice"]) != at || s(current, "staffRound") != round {
		t.Fatal("resend reopened accepted task")
	}
	f.status(f.req("alice", "staff", "POST", M{"action": "restart-confirmation", "id": b["id"], "version": current["updatedAt"], "confirm": "确认"}, nil), 403)
	f.status(f.req("reception", "staff", "POST", M{"action": "restart-confirmation", "id": b["id"], "version": current["updatedAt"], "confirm": "确认"}, nil), 200)
	current = find(f.snapshot().Bookings, s(b, "id"))
	if s(current, "staffRound") == round || s(current, "status") != "pending" || s(confirmationState(current), f.ids["alice"]) != "" {
		t.Fatal("restart did not create an explicit fresh round")
	}
}

func TestStaffReviewApprovalResultIncludesActorTimeAndBookingLink(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "reception", "ou_reception")
	_, err := f.store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
		cfg, rev := readFeishuAppConfigSnapshot(tx)
		cfg.DetailBaseURL = "https://nas.example.test"
		u := staffMemberUser(*st, f.ids["reception"])
		r := M{"id": "review_request", "version": "review_version", "kind": "request", "ownerId": memberID(u), "approverId": memberID(u), "status": "approved", "booking": f.booking("alice", nil), "bookingId": "formal_booking", "processedBy": memberID(u), "processedAt": "2026-12-30T12:00:00Z"}
		f.app.staffRequestCard(st, tx, cfg, rev, r, memberID(u))
	})
	must(err)
	var raw string
	must(f.store.db.QueryRow("SELECT body FROM app_staff_jobs WHERE logical_key LIKE '%request:review_request'").Scan(&raw))
	for _, part := range []string{"处理人", "2026-12-30 20:00:00", "https://nas.example.test/app/lumotionflow/#booking=formal_booking"} {
		if !strings.Contains(raw, part) {
			t.Fatalf("missing approval result field %s", part)
		}
	}
	var card M
	must(json.Unmarshal([]byte(raw), &card))
}

func TestStaffReviewInFlightSuccessCannotReviveUnboundJob(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	b := staffBooking(t, f, nil)
	var id string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE ?", f.ids["alice"], "%booking:"+s(b, "id")).Scan(&id))
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET status='cancelled' WHERE id<>?", id)
	must(err)
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{"message_id":"om_after_revoke"}}`
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			body = `{"code":0,"tenant_access_token":"review-local-token","expire":7200}`
		} else {
			f.status(f.req("alice", "staff", "POST", M{"action": "unbind"}, nil), 200)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	f.app.staffDeliver(context.Background(), cfg, rev)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_jobs WHERE id=?", id).Scan(&status))
	if status != "cancelled" {
		t.Fatalf("revoked job was revived by an in-flight response: %s", status)
	}
}

func TestStaffReviewOneAcceptanceDoesNotExpireAnotherPersonsTask(t *testing.T) {
	f := staffFixture(t)
	r := f.req("admin", "members", "POST", memberData("review_assistant", "assistant"), nil)
	f.status(r, 200)
	b := staffBooking(t, f, M{"assistantIds": []any{s(r.body, "id")}})
	version := b["staffVersion"]
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": version}, nil), 200)
	f.status(f.req("review_assistant", "staff", "POST", M{"action": "accept", "id": b["id"], "version": version}, nil), 200)
	if s(find(f.snapshot().Bookings, s(b, "id")), "status") != "confirmed" {
		t.Fatal("both valid personnel did not confirm")
	}
}

func TestStaffReviewManagementFormLoadsLatestBeforeVersionedPreview(t *testing.T) {
	for _, action := range []string{"reschedule-form", "cancel-form"} {
		t.Run(action, func(t *testing.T) {
			f := staffFixture(t)
			staffBind(t, f, "reception", "ou_reception")
			b := staffBooking(t, f, nil)
			oldVersion := b["updatedAt"]
			f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
			current := find(f.snapshot().Bookings, s(b, "id"))
			_, err := f.store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
				cfg, rev := readFeishuAppConfigSnapshot(tx)
				f.app.staffCommand(st, tx, cfg, rev, staffMemberUser(*st, f.ids["reception"]), M{"action": action, "id": b["id"], "version": oldVersion}, M{}, "review-latest-form")
			})
			must(err)
			var raw string
			must(f.store.db.QueryRow("SELECT command FROM app_staff_actions WHERE json_extract(command,'$.action')=?", strings.TrimSuffix(action, "-form")+"-preview").Scan(&raw))
			var cmd M
			must(json.Unmarshal([]byte(raw), &cmd))
			if s(cmd, "version") != s(current, "updatedAt") {
				t.Fatal("form did not capture the freshly displayed booking version")
			}
			if s(find(f.snapshot().Bookings, s(b, "id")), "status") != s(current, "status") {
				t.Fatal("opening management form mutated booking")
			}
		})
	}
}
