package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestNotificationSettingsCancelImmediatelyAndDoNotRevive(t *testing.T) {
	for _, change := range []M{
		{"notificationEnabled": false},
		{"notificationWebhook": "https://open.feishu.cn/open-apis/bot/v2/hook/replacement"},
		{"notificationSecret": "replacement-secret"},
		{"notificationProvider": "wecom", "notificationWebhook": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=test"},
	} {
		t.Run(fmt.Sprint(change), func(t *testing.T) {
			f := queuedFixture(t)
			for i, status := range []string{"pending", "failed", "sending", "sent"} {
				f.status(f.req("alice", "bookings", "POST", f.booking("alice", M{"start": fmt.Sprintf("2027-01-%02dT10:00", i+1), "end": fmt.Sprintf("2027-01-%02dT12:00", i+1)}), nil), 200)
				_, err := f.store.db.Exec("UPDATE app_notification_jobs SET status=?,next_at=9999999999 WHERE status='pending' AND next_at<>9999999999", status)
				must(err)
			}
			// An unchanged configuration must preserve the queue.
			f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true}, nil), 200)
			var count int
			must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status='cancelled'").Scan(&count))
			eq(t, count, 0)
			f.status(f.req("admin", "settings", "PATCH", change, nil), 200)
			must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status='cancelled'").Scan(&count))
			eq(t, count, 3)
			must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status='sent'").Scan(&count))
			eq(t, count, 1)
			f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true}, nil), 200)
			_, err := f.store.db.Exec("UPDATE app_notification_jobs SET next_at=0")
			must(err)
			worked, err := f.app.processNotification(context.Background())
			if err != nil || worked {
				t.Fatalf("old tasks revived: %v %v", worked, err)
			}
		})
	}
}

func TestNotificationInFlightFailureCannotUndoSettingsCancellation(t *testing.T) {
	f := queuedFixture(t)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	f.app.NotifyHTTP = &http.Client{Transport: mapTransport(func(*http.Request) (*http.Response, error) {
		f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": false}, nil), 200)
		f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true}, nil), 200)
		return nil, errors.New("simulated timeout")
	})}
	worked, err := f.app.processNotification(context.Background())
	if err != nil || !worked {
		t.Fatalf("worker: %v %v", worked, err)
	}
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_notification_jobs").Scan(&status))
	eq(t, status, "cancelled")
}

func TestInvalidNotificationSettingsPreserveQueuedTasks(t *testing.T) {
	f := queuedFixture(t)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"clearNotification": true}, nil), 400)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_notification_jobs").Scan(&status))
	eq(t, status, "pending")
	if !validWebhook(f.app.webhookConfig("feishu").Webhook, "feishu") {
		t.Fatal("secret change escaped rollback")
	}
}

func TestFullNotificationQueueKeepsBusinessAndReportsSkipped(t *testing.T) {
	f := queuedFixture(t)
	_, err := f.store.db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<5000)
	 INSERT INTO app_notification_jobs(id,provider,body,config_hash,status,next_at,created_at)
	 SELECT printf('%032x',x),'feishu','existing payload','old-config','pending',9999999999,x FROM n`)
	must(err)
	r := f.req("alice", "bookings", "POST", f.booking("alice", nil), nil)
	f.status(r, 200)
	if s(r.body, "warning") == "" || find(f.snapshot().Bookings, s(r.body, "id")) == nil {
		t.Fatal("business not saved or overflow hidden")
	}
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs").Scan(&count))
	eq(t, count, 5000)
	listed := f.req("admin", "notifications/jobs", "GET", nil, nil)
	f.status(listed, 200)
	eq(t, n(listed.body, "skipped"), int64(1))
	eq(t, n(listed.body, "queued"), int64(5000))
	state := f.req("admin", "state", "GET", nil, nil)
	f.status(state, 200)
	eq(t, n(obj(state.body["notification"]), "skipped"), int64(1))
	_, err = f.store.db.Exec("INSERT INTO app_notification_jobs(id,provider,body,config_hash,status,next_at,created_at) VALUES('manual-failed','feishu','body','old','failed',0,0)")
	must(err)
	f.status(f.req("admin", "notifications/retry", "POST", M{"id": "manual-failed"}, nil), 409)
	f.status(f.req("admin", "notifications/cancel", "POST", M{"ids": []any{fmt.Sprintf("%032x", 1)}, "confirm": "取消所选通知"}, nil), 200)
	f.status(f.req("admin", "notifications/retry", "POST", M{"id": "manual-failed"}, nil), 200)
	// A later business rollback must not create an inaccurate skipped count.
	_, err = f.store.changeTx(fmt.Sprint(f.snapshot().Revision), func(st *State, tx *sql.Tx) {
		enqueueNotification(tx, *st, "bookings", "PATCH", s(r.body, "id"))
		_, e := tx.Exec("INSERT INTO booking_staff VALUES('missing','missing')")
		must(e)
	})
	if err == nil {
		t.Fatal("expected commit failure")
	}
	must(f.store.db.QueryRow("SELECT skipped FROM app_notification_overflow WHERE id=1").Scan(&count))
	eq(t, count, 1)
}

func TestNotificationPaginationCancellationAndStaleSelection(t *testing.T) {
	f := queuedFixture(t)
	_, err := f.store.db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<121)
	 INSERT INTO app_notification_jobs(id,provider,body,config_hash,status,next_at,created_at)
	 SELECT printf('%032x',x),'feishu','private message','old-config','pending',9999999999,x FROM n`)
	must(err)
	first := f.req("admin", "notifications/jobs?status=pending", "GET", nil, nil)
	f.status(first, 200)
	eq(t, len(arr(first.body["jobs"])), 50)
	eq(t, n(first.body, "nextOffset"), int64(50))
	eq(t, n(first.body, "total"), int64(121))
	last := f.req("admin", "notifications/jobs?status=pending&offset=100", "GET", nil, nil)
	f.status(last, 200)
	eq(t, len(arr(last.body["jobs"])), 21)
	eq(t, n(last.body, "nextOffset"), int64(-1))
	outside := f.req("admin", "notifications/jobs?status=pending&offset=150", "GET", nil, nil)
	f.status(outside, 200)
	eq(t, n(outside.body, "offset"), int64(100))
	eq(t, len(arr(outside.body["jobs"])), 21)
	empty := f.req("admin", "notifications/jobs?status=failed&offset=150", "GET", nil, nil)
	f.status(empty, 200)
	eq(t, n(empty.body, "offset"), int64(0))
	f.status(f.req("admin", "notifications/jobs?offset=-1", "GET", nil, nil), 400)
	f.status(f.req("admin", "notifications/jobs?status=invalid", "GET", nil, nil), 400)
	id := s(obj(arr(first.body["jobs"])[0]), "id")
	other := s(obj(arr(first.body["jobs"])[1]), "id")
	body := M{"ids": []any{id, other}, "confirm": "取消所选通知"}
	f.status(f.req("alice", "notifications/cancel", "POST", body, nil), 403)
	f.status(f.req("admin", "notifications/cancel", "POST", merge(body, M{"confirm": "wrong"}), nil), 400)
	_, err = f.store.db.Exec("UPDATE app_notification_jobs SET status='sending' WHERE id=?", other)
	must(err)
	f.status(f.req("admin", "notifications/cancel", "POST", body, nil), 409)
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_notification_jobs WHERE id=?", id).Scan(&status))
	eq(t, status, "pending")
	_, err = f.store.db.Exec("UPDATE app_notification_jobs SET status='failed' WHERE id=?", other)
	must(err)
	f.status(f.req("admin", "notifications/cancel", "POST", body, nil), 200)
	must(f.store.db.QueryRow("SELECT status FROM app_notification_jobs WHERE id=?", id).Scan(&status))
	eq(t, status, "cancelled")
	f.status(f.req("admin", "notifications/retry", "POST", M{"id": id}, nil), 409)
	// Cancelled tasks are never picked by the worker, even when due.
	_, err = f.store.db.Exec("UPDATE app_notification_jobs SET next_at=0 WHERE status='cancelled'")
	must(err)
	worked, err := f.app.processNotification(context.Background())
	if err != nil || worked {
		t.Fatalf("cancelled job was processed: %v %v", worked, err)
	}
}
