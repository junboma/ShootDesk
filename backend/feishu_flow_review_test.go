package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFeishuUnchangedConfigKeepsConnectionAndQueuedCards(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	before, revision := readFeishuAppConfigSnapshot(f.store.db)
	var id, status string
	must(f.store.db.QueryRow("SELECT id,status FROM app_staff_jobs LIMIT 1").Scan(&id, &status))
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": before.AppID, "tenantKey": before.TenantKey, "appSecret": "", "detailBaseUrl": before.DetailBaseURL}}, nil), 200)
	after, current := readFeishuAppConfigSnapshot(f.store.db)
	if before != after || revision != current {
		t.Fatal("unchanged configuration invalidated the live connection")
	}
	var saved string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_jobs WHERE id=?", id).Scan(&saved))
	eq(t, saved, status)
}

func TestFeishuAppSwitchKeepsExplicitSameEnterpriseButRevokesAppBindings(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	cfg := readFeishuAppConfig(f.store.db)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_same_enterprise_new_app", "appSecret": "new-app-secret", "tenantKey": cfg.TenantKey}}, nil), 200)
	eq(t, readFeishuAppConfig(f.store.db).TenantKey, cfg.TenantKey)
	var bindings int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings").Scan(&bindings))
	eq(t, bindings, 0)
}

func TestFeishuExpiredCardBecomesNewMessageWithFreshDeliveryIdentity(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	_, revision := readFeishuAppConfigSnapshot(f.store.db)
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET message_id='om_expired'")
	must(err)
	delivery, err := f.app.staffClaimDelivery(revision)
	must(err)
	if delivery == nil {
		t.Fatal("fixture has no card")
	}
	f.app.staffFinishDelivery(delivery, delivery.messageID, staffOutboundError{status: 400, code: 230031})
	var id, message, status, token string
	must(f.store.db.QueryRow("SELECT id,message_id,status,delivery_token FROM app_staff_jobs").Scan(&id, &message, &status, &token))
	if id == delivery.id || message != "" || status != "pending" || token != "" {
		t.Fatal("expired message was retried instead of issuing a new business card")
	}
	var actions int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_actions WHERE job_id=?", id).Scan(&actions))
	if actions == 0 {
		t.Fatal("new card lost its validated action associations")
	}
	creates, patches := 0, 0
	externalTransport(f, func(r *http.Request, body M) (int, M, error) {
		if r.Method == "POST" {
			creates++
			eq(t, s(body, "uuid"), id)
			return 200, M{"code": 0, "data": M{"message_id": "om_replacement"}}, nil
		}
		patches++
		return 200, M{"code": 0}, nil
	})
	cfg := readFeishuAppConfig(f.store.db)
	f.app.staffDeliver(t.Context(), cfg, revision)
	f.app.staffDeliver(t.Context(), cfg, revision)
	eq(t, creates, 1)
	eq(t, patches, 1)
	// Old context must not be able to consume an action now associated with a new card.
	var action string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_actions WHERE job_id=? LIMIT 1", id).Scan(&action))
	staffSend(t, f, "ou_alice", "action", "om_expired", M{"token": action})
	var consumed int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_action_receipts WHERE id=?", action).Scan(&consumed))
	eq(t, consumed, 0)
}

func TestFeishuDetailAddressAcceptsApplicationEntryWithoutDuplicatePrefix(t *testing.T) {
	f := staffFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"detailBaseUrl": "https://nas.example.com/app/lumotionflow/"}}, nil), 200)
	eq(t, readFeishuAppConfig(f.store.db).DetailBaseURL, "https://nas.example.com")
	for _, value := range []string{"https://nas.example.com/other", "https://nas.example.com/?session=private", "https://nas.example.com/#booking=b", "https://nas.example.com#/app/lumotionflow"} {
		f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"detailBaseUrl": value}}, nil), 400)
		eq(t, readFeishuAppConfig(f.store.db).DetailBaseURL, "https://nas.example.com")
	}
}

func TestFeishuCaptureDatabasePoolWaitIsAlsoBounded(t *testing.T) {
	f := staffFixture(t)
	cfg, revision := readFeishuAppConfigSnapshot(f.store.db)
	tx, err := f.store.db.Begin()
	must(err)
	done := make(chan error, 1)
	go func() {
		done <- f.app.staffCapture(revision, "pool-busy", cfg.TenantKey, "ou_alice", "om_busy", "action", M{})
	}()
	select {
	case err := <-done:
		tx.Rollback()
		if err == nil {
			t.Fatal("pool-blocked callback was falsely acknowledged")
		}
	case <-time.After(2500 * time.Millisecond):
		tx.Rollback()
		<-done
		t.Fatal("pool wait exceeded the callback budget")
	}
}

func TestFeishuExpiredResponseCannotReviveChangedOrCancelledCards(t *testing.T) {
	for _, scenario := range []string{"body-changed", "cancelled", "new-lease"} {
		t.Run(scenario, func(t *testing.T) {
			f := staffFixture(t)
			staffBind(t, f, "alice", "ou_alice")
			_, revision := readFeishuAppConfigSnapshot(f.store.db)
			_, err := f.store.db.Exec("UPDATE app_staff_jobs SET message_id='om_old'")
			must(err)
			delivery, err := f.app.staffClaimDelivery(revision)
			must(err)
			switch scenario {
			case "body-changed":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET body=?,status='pending' WHERE id=?", jsonText(staffCard("新安排", "以此为准")), delivery.id)
			case "cancelled":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET status='cancelled' WHERE id=?", delivery.id)
			case "new-lease":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET delivery_token='new-lease' WHERE id=?", delivery.id)
			}
			must(err)
			f.app.staffFinishDelivery(delivery, delivery.messageID, staffOutboundError{status: 400, code: 230031})
			var count int
			must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE id=?", delivery.id).Scan(&count))
			eq(t, count, 1)
		})
	}
}

func TestFeishuUnboundEmployeeGetsInvitationPathWithoutSystemAccount(t *testing.T) {
	f := staffFixture(t)
	staffSend(t, f, "ou_unbound", "message", "im_help", M{"text": "今日安排"})
	var body string
	must(f.store.db.QueryRow("SELECT body FROM app_staff_jobs WHERE member_id='guest:ou_unbound'").Scan(&body))
	if !strings.Contains(body, "无需系统账号") || !strings.Contains(body, "人员绑定与邀请") {
		t.Fatal("unbound Feishu-only employee was told to log in instead of being invited")
	}
	if strings.Contains(body, "cli_staff") || strings.Contains(body, "staff-private-secret") {
		t.Fatal("unbound help included private application configuration")
	}
}

func TestFeishuCalendarManualAssociationChecksOrganizerCalendar(t *testing.T) {
	for _, organizer := range []string{"calendar_current", "calendar_other", ""} {
		t.Run(organizer, func(t *testing.T) {
			f := staffFixture(t)
			cfg := readFeishuAppConfig(f.store.db)
			externalTransport(f, func(r *http.Request, body M) (int, M, error) {
				eq(t, r.Method, "GET")
				return 200, M{"code": 0, "data": M{"event": M{"event_id": "event_current", "organizer_calendar_id": organizer, "description": "\n系统预约编号：booking\n\n系统人员编号：member\n"}}}, nil
			})
			job := &staffExternalJob{cfg: cfg, kind: "calendar", remote: "event_current", booking: "booking", member: "member", body: M{"calendarId": "calendar_current"}}
			err := f.app.staffExternalVerify(t.Context(), job)
			if (err == nil) != (organizer == "calendar_current") {
				t.Fatalf("wrong organizer validation result: %v", err)
			}
		})
	}
}

func TestFeishuCaptureDoesNotWaitPastCallbackDeadline(t *testing.T) {
	f := staffFixture(t)
	cfg, revision := readFeishuAppConfigSnapshot(f.store.db)
	f.store.writes.Lock()
	done := make(chan error, 1)
	go func() {
		done <- f.app.staffCapture(revision, "callback-busy", cfg.TenantKey, "ou_alice", "om_busy", "action", M{})
	}()
	select {
	case err := <-done:
		f.store.writes.Unlock()
		if err == nil {
			t.Fatal("busy callback was falsely acknowledged as saved")
		}
	case <-time.After(2500 * time.Millisecond):
		f.store.writes.Unlock()
		<-done
		t.Fatal("callback waited beyond its response budget")
	}
	var stored int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE id='callback-busy'").Scan(&stored))
	eq(t, stored, 0)
}
