package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDeadlineRulesAndLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC) // Beijing December 30.
	booking := M{"id": "b", "kind": "shoot", "status": "completed", "deliveryStatus": "ready", "pricing": M{"mode": "custom", "totalCents": int64(10000)}, "deadlines": M{"deliveryDate": "2027-01-02", "paymentDate": "2026-12-30", "advanceDays": "3"}}
	st := State{Bookings: []M{booking}}
	rows := deadlineReminders(st, now)
	eq(t, len(rows), 2)
	eq(t, rows[0].Phase, "upcoming")
	eq(t, rows[1].Phase, "due")
	eq(t, len(deadlineReminders(st, now.AddDate(0, 0, -4))), 0)
	rows = deadlineReminders(st, now.AddDate(0, 0, 4))
	eq(t, rows[0].Phase, "overdue")
	booking["deliveryStatus"] = "delivered"
	st.Payments = []M{{"bookingId": "b", "type": "receipt", "amountCents": int64(10000)}}
	eq(t, len(deadlineReminders(st, now)), 0)
	st.Payments = append(st.Payments, M{"bookingId": "b", "type": "refund", "amountCents": int64(1000)})
	eq(t, len(deadlineReminders(st, now)), 1)
	booking["status"] = "cancelled"
	eq(t, len(deadlineReminders(st, now)), 0)
	booking["status"] = "confirmed"
	obj(booking["deadlines"])["advanceDays"] = "off"
	eq(t, len(deadlineReminders(st, now)), 0)
}

func TestDeadlinePersistenceValidationAndPermissions(t *testing.T) {
	f := newFixture(t)
	d := M{"deliveryDate": "2026-12-30", "paymentDate": "2026-12-29", "advanceDays": "1"}
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"deadlines": d}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	route := "bookings/" + id
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"notes": "changed"}), nil), 200)
	eq(t, obj(find(f.snapshot().Bookings, id)["deadlines"]), d)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, obj(find(restored.Bookings, id)["deadlines"]), d)
	visible := f.req("bob", "state", "GET", nil, nil)
	for _, raw := range arr(visible.body["bookings"]) {
		if obj(raw)["deadlines"] != nil {
			t.Fatal("deadline leaked")
		}
	}
	f.status(f.req("bob", route, "PATCH", f.booking("alice", M{"deadlines": d}), nil), 403)
	for _, bad := range []M{{"deliveryDate": "2026-02-30"}, {"advanceDays": "2"}, {"paymentDate": "bad"}} {
		f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"deadlines": bad}), nil), 400)
	}
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"deadlines": M{"advanceDays": "off"}}), nil), 200)
	eq(t, s(obj(find(f.snapshot().Bookings, id)["deadlines"]), "deliveryDate"), "")
}

func TestDeadlineQueueDeduplicatesAndCancelsStaleWork(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	due := now.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"deadlines": M{"deliveryDate": due, "paymentDate": due, "advanceDays": "3"}, "pricing": M{"mode": "custom", "unitPriceCents": 10000}}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	_, err := f.store.db.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu',?)", `{"webhook":"https://open.feishu.cn/open-apis/bot/v2/hook/test-token","secret":"secret"}`)
	must(err)
	f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true, "notificationProvider": "feishu"}, nil), 200)
	must(f.app.enqueueDeadlines(context.Background(), now))
	must(f.app.enqueueDeadlines(context.Background(), now))
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_deadline_reminders").Scan(&count))
	eq(t, count, 2)
	// Cleanup of sent jobs cannot erase the permanent deduplication markers.
	_, err = f.store.db.Exec("DELETE FROM app_notification_jobs WHERE id LIKE 'deadline-%'")
	must(err)
	must(f.app.enqueueDeadlines(context.Background(), now))
	must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE id LIKE 'deadline-%'").Scan(&count))
	eq(t, count, 0)
	_, err = f.store.db.Exec("DELETE FROM app_deadline_reminders")
	must(err)
	must(f.app.enqueueDeadlines(context.Background(), now))
	b := find(f.snapshot().Bookings, id)
	f.status(f.req("alice", "bookings/"+id, "PATCH", merge(b, M{"deliveryStatus": "delivered"}), nil), 200)
	f.status(f.req("admin", "payments", "POST", M{"bookingId": id, "type": "receipt", "amountCents": 10000, "date": due}, nil), 200)
	transport := &notificationRoundTripper{}
	f.app.NotifyHTTP = &http.Client{Transport: transport}
	for i := 0; i < 10; i++ {
		f.app.NotifyLimits.next = time.Time{} // Simulate eligibility between deliveries.
		worked, err := f.app.processNotification(context.Background())
		must(err)
		if !worked {
			break
		}
	}
	must(f.store.db.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE id LIKE 'deadline-%' AND status='cancelled'").Scan(&count))
	eq(t, count, 2)
	if strings.Contains(string(transport.body), "截止日期") {
		t.Fatal("obsolete reminder sent")
	}
}

func TestDeadlineProjectionMatchesFullState(t *testing.T) {
	f := newFixture(t)
	due := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"deadlines": M{"deliveryDate": due, "paymentDate": due, "advanceDays": "1"}, "pricing": M{"mode": "custom", "unitPriceCents": 10000}}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	f.status(f.req("admin", "payments", "POST", M{"bookingId": id, "type": "receipt", "date": due, "amountCents": 5000}, nil), 200)
	f.status(f.req("admin", "payments", "POST", M{"bookingId": id, "type": "refund", "date": due, "amountCents": 1000}, nil), 200)
	tx, err := f.store.db.Begin()
	must(err)
	defer tx.Rollback()
	full, err := readState(tx)
	must(err)
	projected, err := readDeadlineState(tx, id)
	must(err)
	now := time.Now()
	eq(t, deadlineReminders(projected, now), deadlineReminders(full, now))
	eq(t, len(projected.Bookings), 1)
	eq(t, len(projected.Payments), 1)
	eq(t, len(projected.Customers), 0)
	eq(t, len(projected.Media), 0)
}
