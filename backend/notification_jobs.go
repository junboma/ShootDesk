package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"time"
)

func notificationFingerprint(cfg webhookConfig) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(jsonText(cfg))))
}

// Run in the same transaction as settings and secrets. A quick disable/enable
// must not revive old jobs, including a failed attempt that was in flight.
func cancelObsoleteNotifications(tx *sql.Tx, settings M) {
	provider := s(settings, "notificationProvider")
	if provider == "" {
		provider = "feishu"
	}
	cfg := webhookConfigTx(tx, provider)
	_, err := tx.Exec(`UPDATE app_notification_jobs SET status='cancelled',next_at=0,
	 last_error='通知配置已变更，后续投递已取消；已开始的请求可能已送达'
	 WHERE status IN ('pending','sending','failed') AND (? OR provider<>? OR config_hash<>?)`,
		!yes(settings, "notificationEnabled") || !validWebhook(cfg.Webhook, provider), provider, notificationFingerprint(cfg))
	must(err)
}

func enqueueNotification(tx *sql.Tx, after State, route, method, resultID string) bool {
	if !yes(after.Settings, "notificationEnabled") {
		return false
	}
	body := notificationMessage(after, route, method, resultID)
	if body == "" {
		return false
	}
	provider := s(after.Settings, "notificationProvider")
	if provider == "" {
		provider = "feishu"
	}
	cfg := webhookConfigTx(tx, provider)
	if !validWebhook(cfg.Webhook, provider) {
		return false
	}
	now := time.Now().Unix()
	// Existing pending tasks remain intact. Count overflow without storing
	// another payload or rolling back the business transaction.
	_, err := tx.Exec("DELETE FROM app_notification_jobs WHERE status IN ('sent','cancelled') AND created_at<?", now-30*86400)
	must(err)
	var count int
	must(tx.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status IN ('pending','sending')").Scan(&count))
	if count >= 5000 {
		_, err = tx.Exec("INSERT INTO app_notification_overflow(id,skipped,last_at) VALUES(1,1,?) ON CONFLICT(id) DO UPDATE SET skipped=skipped+1,last_at=excluded.last_at", now)
		must(err)
		return true
	}
	_, err = tx.Exec("INSERT INTO app_notification_jobs(id,provider,body,config_hash,status,next_at,created_at) VALUES(?,?,?,?,'pending',?,?)", randomID(16), provider, body, notificationFingerprint(cfg), now, now)
	must(err)
	return false
}

// Called by a single background loop. The lease also permits recovery after a
// process exits while sending. A provider may accept a message before a timeout,
// so retries are at-least-once and can occasionally duplicate a notification.
func (a *App) processNotification(ctx context.Context) (bool, error) {
	if !a.Notifications.TryLock() {
		return false, nil
	}
	defer a.Notifications.Unlock()
	now := time.Now().Unix()
	// This read is only a per-call hint. Idle, future or leased jobs need no
	// SQLite write reservation; due work still repeats recovery and selection
	// in the original transaction, including terminal interrupted attempts.
	var due bool
	if err := a.Store.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM app_notification_jobs WHERE status IN ('pending','sending') AND next_at<=?)", now).Scan(&due); err != nil || !due {
		return false, err
	}
	tx, err := a.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE app_notification_jobs SET status=CASE WHEN attempts>=5 THEN 'failed' ELSE 'pending' END,last_error='上一次发送未完成，可能已送达' WHERE status='sending' AND next_at<=?", now); err != nil {
		return false, err
	}
	var id, provider, body, fingerprint string
	var attempts int
	err = tx.QueryRow("SELECT id,provider,body,config_hash,attempts FROM app_notification_jobs WHERE status='pending' AND next_at<=? ORDER BY created_at,id LIMIT 1", now).Scan(&id, &provider, &body, &fingerprint, &attempts)
	if err == sql.ErrNoRows {
		return false, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	var raw string
	if err = tx.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&raw); err != nil {
		return false, err
	}
	settings := M{}
	if err = json.Unmarshal([]byte(raw), &settings); err != nil {
		return false, err
	}
	active := s(settings, "notificationProvider")
	if active == "" {
		active = "feishu"
	}
	cfg := webhookConfigTx(tx, provider)
	validDeadline, currentBody, deadlineErr := activeDeadline(tx, id, time.Now())
	if deadlineErr != nil {
		return false, deadlineErr
	}
	if currentBody != "" {
		body = currentBody
	}
	if !validDeadline || !yes(settings, "notificationEnabled") || active != provider || notificationFingerprint(cfg) != fingerprint {
		reason := "通知配置已变更，任务已取消"
		if !validDeadline {
			reason = "截止日期或业务状态已变化，到期提醒已取消"
		}
		_, err = tx.Exec("UPDATE app_notification_jobs SET status='cancelled',last_error=? WHERE id=?", reason, id)
		if err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	_, err = tx.Exec("UPDATE app_notification_jobs SET status='sending',attempts=attempts+1,next_at=?,body=? WHERE id=?", now+30, body, id)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	sendErr := a.sendNotificationConfig(ctx, body, provider, cfg)
	if delay, ok := sendErr.(notificationDeferred); ok {
		// Admission did not send a request and must not consume a retry attempt.
		_, err = a.Store.db.Exec("UPDATE app_notification_jobs SET status='pending',attempts=attempts-1,next_at=? WHERE id=? AND status='sending'", time.Now().Unix()+delay.seconds(), id)
		return false, err
	}
	status, message, next := "sent", "", int64(0)
	if sendErr != nil {
		status = "pending"
		message = sendErr.Error()
		if attempts+1 >= 5 {
			status = "failed"
		}
		delays := []int64{30, 120, 600, 1800, 3600}
		next = time.Now().Unix() + delays[min(attempts, 4)]
	}
	_, err = a.Store.db.Exec("UPDATE app_notification_jobs SET status=?,last_error=?,next_at=? WHERE id=? AND status='sending'", status, message, next, id)
	return true, err
}

func (a *App) runNotifications(ctx context.Context) {
	var checked time.Time
	timer := time.NewTicker(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if time.Since(checked) >= time.Minute {
				if err := a.enqueueDeadlines(ctx, time.Now()); err != nil {
					log.Printf("deadline worker: %v", err)
				}
				checked = time.Now()
			}
			for i := 0; i < 20; i++ {
				worked, err := a.processNotification(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("notification worker: %v", err)
					}
					break
				}
				if !worked {
					break
				}
				if ctx.Err() != nil {
					return
				}
			}
		}
	}
}

func (a *App) notificationJobs(u User, query url.Values) M {
	requireAdmin(u)
	offset := 0
	if raw := query.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 1_000_000 {
			fail(400, "通知页码无效")
		}
		offset = parsed
	}
	status := query.Get("status")
	where, args := "", []any{}
	if status != "" {
		if status != "pending" && status != "sending" && status != "failed" && status != "sent" && status != "cancelled" {
			fail(400, "通知状态无效")
		}
		where = " WHERE status=?"
		args = append(args, status)
	}
	tx, err := a.Store.db.Begin()
	must(err)
	defer tx.Rollback()
	var total, queued, failed, skipped int64
	must(tx.QueryRow("SELECT count(*) FROM app_notification_jobs"+where, args...).Scan(&total))
	// A worker or another administrator may have removed this page's last item.
	if int64(offset) >= total {
		offset = int(max(int64(0), (total-1)/50*50))
	}
	must(tx.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status IN ('pending','sending')").Scan(&queued))
	must(tx.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status='failed'").Scan(&failed))
	must(tx.QueryRow("SELECT coalesce((SELECT skipped FROM app_notification_overflow WHERE id=1),0)").Scan(&skipped))
	args = append(args, offset)
	rows, err := tx.Query("SELECT id,provider,status,attempts,next_at,last_error,created_at FROM app_notification_jobs"+where+" ORDER BY created_at DESC,id DESC LIMIT 50 OFFSET ?", args...)
	must(err)
	defer rows.Close()
	jobs := []M{}
	for rows.Next() {
		var id, provider, status, message string
		var attempts int
		var next, created int64
		must(rows.Scan(&id, &provider, &status, &attempts, &next, &message, &created))
		jobs = append(jobs, M{"id": id, "provider": provider, "status": status, "attempts": attempts, "nextAt": next, "error": message, "createdAt": created})
	}
	must(rows.Err())
	next := -1
	if int64(offset+len(jobs)) < total {
		next = offset + len(jobs)
	}
	return M{"jobs": jobs, "offset": offset, "nextOffset": next, "total": total, "status": status, "queued": queued, "failed": failed, "skipped": skipped}
}

func cancelNotifications(tx *sql.Tx, u User, b M) {
	requireAdmin(u)
	if s(b, "confirm") != "取消所选通知" {
		fail(400, "请输入取消所选通知以确认")
	}
	ids := unique(b["ids"], 50, "通知任务")
	if len(ids) == 0 {
		fail(400, "请先选择通知任务")
	}
	for _, id := range ids {
		result, err := tx.Exec("UPDATE app_notification_jobs SET status='cancelled',last_error='管理员取消发送',next_at=0 WHERE id=? AND status IN ('pending','failed')", id)
		must(err)
		count, err := result.RowsAffected()
		must(err)
		if count != 1 {
			fail(409, "部分任务状态已变化，请刷新后重新选择；正在发送的任务无法撤回")
		}
	}
}

func retryNotification(tx *sql.Tx, u User, b M) {
	requireAdmin(u)
	var queued int
	must(tx.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status IN ('pending','sending')").Scan(&queued))
	if queued >= 5000 {
		fail(409, "通知队列已满，请先取消部分待发任务后重试；业务保存不受影响")
	}
	id := textField(b, "id", 64)
	// Keep original recipient fingerprint. Changed recipients must never receive
	// historical business messages through a manual retry.
	result, err := tx.Exec("UPDATE app_notification_jobs SET status='pending',attempts=0,next_at=?,last_error='' WHERE id=? AND status='failed'", time.Now().Unix(), id)
	must(err)
	count, err := result.RowsAffected()
	must(err)
	if count != 1 {
		fail(409, "只有失败的任务可以重试，请刷新列表")
	}
}
