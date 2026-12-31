package main

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestNotificationIdlePreflightIsReadOnly(t *testing.T) {
	for _, status := range []string{"empty", "pending-future", "sending-active", "sent", "failed", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			f := newFixture(t)
			if status != "empty" {
				state, next := status, int64(0)
				if status == "pending-future" {
					state, next = "pending", time.Now().Add(time.Hour).Unix()
				}
				if status == "sending-active" {
					state, next = "sending", time.Now().Add(time.Hour).Unix()
				}
				_, err := f.store.db.Exec("INSERT INTO app_notification_jobs(id,provider,body,config_hash,status,attempts,next_at,created_at) VALUES('idle','feishu','payload','fingerprint',?,2,?,0)", state, next)
				must(err)
			}
			// A single pooled connection makes this an assertion about actual SQL
			// writes, rather than worker timing or a mocked transaction interface.
			_, err := f.store.db.Exec("PRAGMA query_only=ON")
			must(err)
			defer f.store.db.Exec("PRAGMA query_only=OFF")
			worked, err := f.app.processNotification(context.Background())
			if worked || err != nil {
				t.Fatalf("idle path attempted a write: worked=%v err=%v", worked, err)
			}
		})
	}
}

func TestNotificationPreflightRechecksEachCallAndRecoversTerminalLease(t *testing.T) {
	f := queuedFixture(t)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	_, err := f.store.db.Exec("UPDATE app_notification_jobs SET next_at=?", time.Now().Add(time.Hour).Unix())
	must(err)
	worked, err := f.app.processNotification(context.Background())
	if worked || err != nil {
		t.Fatalf("future job = %v %v", worked, err)
	}
	// The read hint must not be cached across ticks.
	_, err = f.store.db.Exec("UPDATE app_notification_jobs SET status='sending',attempts=5,next_at=0")
	must(err)
	worked, err = f.app.processNotification(context.Background())
	if worked || err != nil {
		t.Fatalf("terminal lease recovery = %v %v", worked, err)
	}
	var status string
	var attempts int
	must(f.store.db.QueryRow("SELECT status,attempts FROM app_notification_jobs").Scan(&status, &attempts))
	eq(t, status, "failed")
	eq(t, attempts, 5)
	_, err = f.store.db.Exec("PRAGMA query_only=ON")
	must(err)
	defer f.store.db.Exec("PRAGMA query_only=OFF")
	worked, err = f.app.processNotification(context.Background())
	if worked || err != nil {
		t.Fatalf("settled terminal lease = %v %v", worked, err)
	}
}

func TestNotificationPreflightPreservesExistingPendingAttemptSemantics(t *testing.T) {
	f := queuedFixture(t)
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	_, err := f.store.db.Exec("UPDATE app_notification_jobs SET attempts=5,next_at=0")
	must(err)
	// Existing pending rows are selected by status/date, not by attempt count.
	// This optimization must not quietly turn them into stranded jobs.
	transport := &notificationRoundTripper{}
	f.app.NotifyHTTP = &http.Client{Transport: transport}
	worked, err := f.app.processNotification(context.Background())
	if !worked || err != nil {
		t.Fatalf("existing pending job = %v %v", worked, err)
	}
	var status string
	var attempts int
	must(f.store.db.QueryRow("SELECT status,attempts FROM app_notification_jobs").Scan(&status, &attempts))
	eq(t, status, "sent")
	eq(t, attempts, 6)
}
