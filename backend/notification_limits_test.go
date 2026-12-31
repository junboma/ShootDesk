package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFeishuAdmissionRollingWindowsAndConcurrency(t *testing.T) {
	var limits notificationLimits
	start := time.Unix(1700000000, 0)
	for i := 0; i <= 100; i++ {
		now := start.Add(time.Duration(i) * 610 * time.Millisecond)
		if err := limits.admit(now); err != nil {
			t.Fatal(err)
		}
		if limits.admit(now.Add(609*time.Millisecond)) == nil {
			t.Fatal("early send admitted")
		}
	}
	if span := limits.next.Sub(start); span < time.Minute {
		t.Fatal(span)
	}
	limits = notificationLimits{}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if limits.admit(start) == nil {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal(accepted.Load())
	}
}

func TestFeishuQueueAndTestMessageShareLimit(t *testing.T) {
	f := queuedFixture(t)
	calls := 0
	f.app.NotifyHTTP = &http.Client{Transport: mapTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0}`)), Header: make(http.Header)}, nil
	})}
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	f.status(f.req("admin", "notifications/test", "POST", M{}, nil), 200)
	// Hold the admission gate beyond this test's run time without sleeping.
	f.app.NotifyLimits.next = time.Now().Add(time.Minute)
	worked, err := f.app.processNotification(context.Background())
	must(err)
	if worked {
		t.Fatal("deferred job reported as sent")
	}
	var status string
	var attempts int
	must(f.store.db.QueryRow("SELECT status,attempts FROM app_notification_jobs").Scan(&status, &attempts))
	eq(t, status, "pending")
	eq(t, attempts, 0)
	eq(t, calls, 1)
	f.status(f.req("admin", "notifications/test", "POST", M{}, nil), 429)
	eq(t, calls, 1)
}

func TestFeishuSerializedPayloadSizeCheckedBeforeNetwork(t *testing.T) {
	f := queuedFixture(t)
	calls := 0
	f.app.NotifyHTTP = &http.Client{Transport: mapTransport(func(*http.Request) (*http.Response, error) {
		calls++
		t.Fatal("oversized payload sent")
		return nil, nil
	})}
	if err := f.app.sendFeishu(strings.Repeat("照", 7000)); err == nil {
		t.Fatal("oversized UTF-8 payload accepted")
	}
	eq(t, calls, 0)
	if !f.app.NotifyLimits.next.IsZero() {
		t.Fatal("invalid payload consumed admission")
	}
}
