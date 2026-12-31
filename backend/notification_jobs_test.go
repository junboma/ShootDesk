package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func queuedFixture(t *testing.T) *fixture {
	f := newFixture(t)
	_, err := f.store.db.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu',?)", `{"webhook":"https://open.feishu.cn/open-apis/bot/v2/hook/test-token","secret":"private-secret"}`)
	must(err)
	f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true, "notificationProvider": "feishu"}, nil), 200)
	return f
}
func TestNotificationOutboxDoesNotSendDuringSave(t *testing.T) {
	f := queuedFixture(t)
	calls := 0
	f.app.NotifyHTTP = &http.Client{Transport: mapTransport(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("network unavailable") })}
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	eq(t, calls, 0)
	for attempt := 1; attempt <= 5; attempt++ {
		_, err := f.store.db.Exec("UPDATE app_notification_jobs SET next_at=0")
		must(err)
		f.app.NotifyLimits.next = time.Time{} // This test advances retry eligibility, not the rate-limit clock.
		worked, err := f.app.processNotification(context.Background())
		if err != nil || !worked {
			t.Fatalf("worker: %v %v", worked, err)
		}
		var status string
		var attempts int
		must(f.store.db.QueryRow("SELECT status,attempts FROM app_notification_jobs").Scan(&status, &attempts))
		eq(t, attempts, attempt)
		want := "pending"
		if attempt == 5 {
			want = "failed"
		}
		eq(t, status, want)
	}
	eq(t, calls, 5)
	f.status(f.req("alice", "notifications/jobs", "GET", nil, nil), 403)
	listed := f.req("admin", "notifications/jobs", "GET", nil, nil)
	f.status(listed, 200)
	if strings.Contains(string(listed.raw), "test-token") || strings.Contains(string(listed.raw), "private-secret") || strings.Contains(string(listed.raw), "鏂板缓棰勭害") {
		t.Fatal("job list leaked secret or payload")
	}
	jobs := arr(listed.body["jobs"])
	id := s(obj(jobs[0]), "id")
	f.status(f.req("alice", "notifications/retry", "POST", M{"id": id}, nil), 403)
	f.status(f.req("admin", "notifications/retry", "POST", M{"id": id}, nil), 200)
	f.status(f.req("admin", "notifications/retry", "POST", M{"id": id}, nil), 409)
	transport := &notificationRoundTripper{}
	f.app.NotifyHTTP = &http.Client{Transport: transport}
	f.app.NotifyLimits.next = time.Time{}
	worked, err := f.app.processNotification(context.Background())
	if err != nil || !worked {
		t.Fatal(err)
	}
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_notification_jobs").Scan(&status))
	eq(t, status, "sent")
	if len(transport.body) == 0 {
		t.Fatal("retry did not send")
	}
}
func TestNotificationOutboxRollsBackWithBusiness(t *testing.T) {
	f := queuedFixture(t)
	before := f.snapshot()
	_, err := f.store.changeTx(fmt.Sprint(before.Revision), func(st *State, tx *sql.Tx) {
		st.Bookings = append(st.Bookings, M{"id": "example", "title": "test"})
		enqueueNotification(tx, *st, "bookings", "POST", "example")
		_, e := tx.Exec("INSERT INTO booking_staff VALUES('missing','missing')")
		must(e)
	})
	if err == nil {
		t.Fatal("expected rollback")
	}
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs").Scan(&count))
	eq(t, count, 0)
}
func TestNotificationExpiredLeaseAndConfigCancellation(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint(changed), func(t *testing.T) {
			f := queuedFixture(t)
			f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
			_, err := f.store.db.Exec("UPDATE app_notification_jobs SET status='sending',next_at=0,attempts=1")
			must(err)
			if changed {
				_, err = f.store.db.Exec("UPDATE app_integration_secrets SET value=? WHERE name='feishu'", `{"webhook":"https://open.feishu.cn/open-apis/bot/v2/hook/new-recipient"}`)
				must(err)
			}
			transport := &notificationRoundTripper{}
			f.app.NotifyHTTP = &http.Client{Transport: transport}
			worked, err := f.app.processNotification(context.Background())
			if err != nil || !worked {
				t.Fatal(err)
			}
			var status string
			must(f.store.db.QueryRow("SELECT status FROM app_notification_jobs").Scan(&status))
			if changed {
				eq(t, status, "cancelled")
				if len(transport.body) > 0 {
					t.Fatal("historical payload sent to new recipient")
				}
			} else {
				eq(t, status, "sent")
			}
		})
	}
}
