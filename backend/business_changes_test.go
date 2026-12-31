package main

import (
	"fmt"
	"strings"
	"testing"
)

// Exercise both real adapters, rather than mocking reconciliation callbacks.
func TestBusinessChangesWebAndCardAcceptanceKeepSameBusinessEffects(t *testing.T) {
	for _, adapter := range []string{"web", "card"} {
		t.Run(adapter, func(t *testing.T) {
			f := staffFixture(t)
			staffBind(t, f, "alice", "ou_alice")
			staffBind(t, f, "reception", "ou_reception")
			booking := staffBooking(t, f, nil)
			id := s(booking, "id")
			before := f.snapshot()
			if adapter == "web" {
				f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": id, "version": booking["staffVersion"]}, nil), 200)
			} else {
				var job, token string
				must(f.store.db.QueryRow("SELECT id FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE ?", f.ids["alice"], "%booking:"+id).Scan(&job))
				_, err := f.store.db.Exec("UPDATE app_staff_jobs SET message_id='om_architecture' WHERE id=?", job)
				must(err)
				must(f.store.db.QueryRow("SELECT id FROM app_staff_actions WHERE job_id=? AND json_extract(command,'$.action')='accept'", job).Scan(&token))
				staffSend(t, f, "ou_alice", "action", "om_architecture", M{"token": token})
			}
			after := f.snapshot()
			current := find(after.Bookings, id)
			eq(t, s(current, "status"), "confirmed")
			eq(t, current["staffRound"], booking["staffRound"])
			eq(t, after.Revision, before.Revision+1)
			if s(confirmationState(current), f.ids["alice"]) == "" {
				t.Fatal("confirmed booking lost its personal confirmation")
			}
			var body string
			must(f.store.db.QueryRow("SELECT body FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE ?", f.ids["reception"], "%summary:"+id).Scan(&body))
			if !strings.Contains(body, "已接单") {
				t.Fatal("business change committed without reconciling coordinator progress")
			}
			audits := 0
			for _, row := range after.StaffWorkflows {
				if s(row, "recordId") == id && s(row, "action") == "确认接单" {
					audits++
				}
			}
			eq(t, audits, 1)
		})
	}
}

func TestBusinessChangesIsolatedOldStateRescheduleAndQueueRollback(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	staffBind(t, f, "reception", "ou_reception")
	b := staffBooking(t, f, nil)
	f.status(f.req("alice", "staff", "POST", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, nil), 200)
	b = find(f.snapshot().Bookings, s(b, "id"))
	firstRound := s(b, "staffRound")
	// The web adapter mutates the existing booking row. Its old-state view must
	// remain isolated so reconciliation sees the change and resets acceptance.
	f.status(f.req("reception", "bookings/"+s(b, "id"), "PATCH", merge(b, M{"location": "新的摄影棚"}), nil), 200)
	b = find(f.snapshot().Bookings, s(b, "id"))
	if s(b, "staffRound") == firstRound || s(b, "status") != "pending" || s(confirmationState(b), f.ids["alice"]) != "" {
		t.Fatal("reschedule did not compare against an isolated previous booking")
	}
	queueState := func() string {
		rows, err := f.store.db.Query("SELECT id,body,status FROM app_staff_jobs ORDER BY id")
		must(err)
		defer rows.Close()
		out := []any{}
		for rows.Next() {
			var id, body, status string
			must(rows.Scan(&id, &body, &status))
			out = append(out, []any{id, body, status})
		}
		must(rows.Err())
		return jsonText(out)
	}
	before, queueBefore := f.snapshot(), queueState()
	_, err := f.store.db.Exec(`CREATE TRIGGER business_change_failure BEFORE UPDATE ON bookings BEGIN SELECT RAISE(ABORT,'forced test failure'); END`)
	must(err)
	res := f.req("reception", "bookings/"+s(b, "id"), "PATCH", merge(b, M{"location": "不能提交的地点"}), nil)
	if res.code < 400 {
		t.Fatal("failed persistence reported success")
	}
	eq(t, f.snapshot(), before)
	eq(t, queueState(), queueBefore)
	_, err = f.store.db.Exec("DROP TRIGGER business_change_failure")
	must(err)
	// A fresh attempt succeeds; a failed draft did not mutate the baseline.
	f.status(f.req("reception", "bookings/"+s(b, "id"), "PATCH", merge(b, M{"location": "重试后的摄影棚"}), map[string]string{"If-Match": fmt.Sprint(before.Revision)}), 200)
	eq(t, s(find(f.snapshot().Bookings, s(b, "id")), "location"), "重试后的摄影棚")
}
