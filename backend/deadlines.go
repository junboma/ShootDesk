package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

func deadlinesInput(raw any) M {
	v := obj(raw)
	out := M{"advanceDays": one(def(v, "advanceDays", "3"), "off", "1", "3", "7")}
	for _, key := range []string{"deliveryDate", "paymentDate"} {
		out[key] = ""
		if s(v, key) != "" {
			out[key] = dateInput(v[key])
		}
	}
	return out
}

type deadlineReminder struct{ ID, BookingID, Kind, Due, Advance, Phase, Body string }

// Read only notification data, without loading customers, media, image metadata,
// contracts, or individual payment histories on every periodic scan/retry.
func readDeadlineState(tx *sql.Tx, bookingID string) (State, error) {
	st := emptyState()
	where := `json_extract(b.payload,'$.kind')='shoot' AND json_extract(b.payload,'$.status')<>'cancelled' AND json_extract(b.payload,'$.deadlines.advanceDays') IN ('1','3','7') AND (coalesce(json_extract(b.payload,'$.deadlines.deliveryDate'),'')<>'' OR coalesce(json_extract(b.payload,'$.deadlines.paymentDate'),'')<>'')`
	args := []any{}
	if bookingID != "" {
		where += " AND b.id=?"
		args = append(args, bookingID)
	}
	rows, err := tx.Query(`SELECT json_object('id',b.id,'title',json_extract(b.payload,'$.title'),'photographerId',b.photographer_id,'kind',json_extract(b.payload,'$.kind'),'status',b.status,'deliveryStatus',json_extract(b.payload,'$.deliveryStatus'),'pricing',json_extract(b.payload,'$.pricing'),'deadlines',json_extract(b.payload,'$.deadlines')) FROM bookings b WHERE `+where, args...)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return st, err
		}
		var b M
		if err = json.Unmarshal([]byte(raw), &b); err != nil {
			rows.Close()
			return st, err
		}
		st.Bookings = append(st.Bookings, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(st.Bookings) == 0 {
		return st, err
	}
	rows, err = tx.Query(`SELECT p.booking_id,sum(CASE WHEN json_extract(p.payload,'$.type')='refund' THEN -p.amount_cents ELSE p.amount_cents END) FROM payments p JOIN bookings b ON b.id=p.booking_id WHERE `+where+` GROUP BY p.booking_id`, args...)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var id string
		var net int64
		if err = rows.Scan(&id, &net); err != nil {
			rows.Close()
			return st, err
		}
		st.Payments = append(st.Payments, M{"bookingId": id, "type": "receipt", "amountCents": net})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return st, err
	}
	rows, err = tx.Query(`SELECT id,json_extract(payload,'$.name') FROM members`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var id, name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return st, err
		}
		st.Members = append(st.Members, M{"id": id, "name": name})
	}
	err = rows.Err()
	rows.Close()
	return st, err
}

// Use the same Beijing date and net-payment definition as the workspace.
func deadlineReminders(st State, now time.Time) []deadlineReminder {
	today := now.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	net := map[string]int64{}
	for _, p := range st.Payments {
		amount := n(p, "amountCents")
		if s(p, "type") == "refund" {
			amount = -amount
		}
		net[s(p, "bookingId")] += amount
	}
	out := []deadlineReminder{}
	for _, b := range st.Bookings {
		if s(b, "kind") != "shoot" || s(b, "status") == "cancelled" {
			continue
		}
		d := obj(b["deadlines"])
		advance := s(d, "advanceDays")
		days := map[string]int{"1": 1, "3": 3, "7": 7}[advance]
		if days == 0 {
			continue
		}
		for _, kind := range []string{"delivery", "payment"} {
			due := s(d, kind+"Date")
			if due == "" {
				continue
			}
			if kind == "delivery" && s(b, "deliveryStatus") == "delivered" {
				continue
			}
			price := obj(b["pricing"])
			if kind == "payment" && (s(price, "mode") == "" || s(price, "mode") == "none" || s(price, "mode") == "mutual" || n(price, "totalCents") <= net[s(b, "id")]) {
				continue
			}
			date, err := time.Parse("2006-01-02", due)
			if err != nil {
				continue
			}
			if today < date.AddDate(0, 0, -days).Format("2006-01-02") {
				continue
			}
			phase, label := "upcoming", "即将到期"
			if today == due {
				phase, label = "due", "今天到期"
			}
			if today > due {
				phase, label = "overdue", "已逾期"
			}
			id := fmt.Sprintf("deadline-%x", sha256.Sum256([]byte(s(b, "id")+"|"+kind+"|"+due+"|"+advance+"|"+phase)))
			title := "作品交付"
			if kind == "payment" {
				title = "客户收款"
			}
			body := fmt.Sprintf("【拍摄档期】%s · %s\n预约：%s\n截止日期：%s\n摄影师：%s", title, label, s(b, "title"), due, memberName(st, s(b, "photographerId")))
			if kind == "payment" {
				body += fmt.Sprintf("\n剩余未收：¥%.2f", float64(n(price, "totalCents")-net[s(b, "id")])/100)
			}
			out = append(out, deadlineReminder{id, s(b, "id"), kind, due, advance, phase, body})
		}
	}
	return out
}

func (a *App) enqueueDeadlines(ctx context.Context, now time.Time) error {
	a.Store.writes.Lock()
	defer a.Store.writes.Unlock()
	tx, err := a.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var rawSettings string
	if err = tx.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&rawSettings); err != nil {
		return err
	}
	settings := M{}
	if err = json.Unmarshal([]byte(rawSettings), &settings); err != nil {
		return err
	}
	if !yes(settings, "notificationEnabled") {
		return nil
	}
	provider := s(settings, "notificationProvider")
	if provider == "" {
		provider = "feishu"
	}
	cfg := webhookConfigTx(tx, provider)
	if !validWebhook(cfg.Webhook, provider) {
		return nil
	}
	if _, err = tx.Exec("UPDATE studio_meta SET revision=revision WHERE id=1"); err != nil {
		return err
	}
	st, err := readDeadlineState(tx, "")
	if err != nil {
		return err
	}
	var count int
	if err = tx.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status IN ('pending','sending')").Scan(&count); err != nil {
		return err
	}
	for _, r := range deadlineReminders(st, now) {
		if count >= 5000 {
			break
		}
		result, e := tx.Exec("INSERT OR IGNORE INTO app_deadline_reminders(id,booking_id) VALUES(?,?)", r.ID, r.BookingID)
		if e != nil {
			return e
		}
		added, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if added == 0 {
			continue
		}
		_, err = tx.Exec("INSERT INTO app_notification_jobs(id,provider,body,config_hash,status,next_at,created_at) VALUES(?,?,?,?,'pending',?,?)", r.ID, provider, r.Body, notificationFingerprint(cfg), now.Unix(), now.Unix())
		if err != nil {
			return err
		}
		count++
	}
	return tx.Commit()
}

// Recheck immediately before delivery: settled, delivered, cancelled, or changed
// deadlines must not send an obsolete queued reminder (including retries).
func activeDeadline(tx *sql.Tx, id string, now time.Time) (bool, string, error) {
	var bookingID string
	err := tx.QueryRow("SELECT booking_id FROM app_deadline_reminders WHERE id=?", id).Scan(&bookingID)
	if err == sql.ErrNoRows {
		return true, "", nil
	}
	if err != nil {
		return false, "", err
	}
	st, err := readDeadlineState(tx, bookingID)
	if err != nil {
		return false, "", err
	}
	for _, r := range deadlineReminders(st, now) {
		if r.ID == id {
			return true, r.Body, nil
		}
	}
	return false, "", nil
}
