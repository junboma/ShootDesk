package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const staffDeliveryLease = 30 * time.Second

type staffDelivery struct {
	id, body, messageID, openID, token string
	attempts                           int
	config                             feishuAppConfig
}

// Claim under the same write reservation used by account/configuration changes.
// A lease also prevents another process from sending the same job concurrently.
func (a *App) staffClaimDelivery(revision string) (delivery *staffDelivery, err error) {
	defer func() {
		if v := recover(); v != nil {
			delivery = nil
			if e, ok := v.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("无法领取协作通知")
			}
		}
	}()
	// Idle, delayed or budget-paused delivery must not compete with business
	// writes. This is only a read-side hint: the reservation below repeats all
	// identity/configuration/budget checks and still owns lease recovery/claim.
	preConfig, preRevision := readFeishuAppConfigSnapshot(a.Store.db)
	var preRaw string
	must(a.Store.db.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&preRaw))
	preSettings := M{}
	must(jsonUnmarshal(preRaw, &preSettings))
	if preRevision != revision || !yes(preSettings, "staffCollaborationEnabled") || !staffBudgetAvailable(a.Store.db, preConfig) {
		return nil, nil
	}
	preNow := time.Now().Unix()
	var due bool
	must(a.Store.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM app_staff_jobs WHERE
(status='pending' AND app_revision=? AND next_at<=? AND delivery_until<=?) OR
(status='sending' AND delivery_until<=?))`, revision, preNow, preNow, preNow).Scan(&due))
	if !due {
		return nil, nil
	}
	a.Store.writes.Lock()
	defer a.Store.writes.Unlock()
	tx, e := a.Store.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	_, e = tx.Exec("UPDATE studio_meta SET revision=revision WHERE id=1")
	must(e)
	cfg, current := readFeishuAppConfigSnapshot(tx)
	var rawSettings string
	must(tx.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&rawSettings))
	settings := M{}
	must(jsonUnmarshal(rawSettings, &settings))
	if current != revision || !yes(settings, "staffCollaborationEnabled") {
		return nil, nil
	}
	if !staffBudgetAvailable(tx, cfg) {
		return nil, nil
	}
	now := time.Now().Unix()
	_, e = tx.Exec(`UPDATE app_staff_jobs SET status=CASE WHEN attempts>=5 THEN 'failed' ELSE 'pending' END,delivery_token='',delivery_until=0,error='上次投递未完成，可能已送达' WHERE status='sending' AND delivery_until<=?`, now)
	must(e)
	d := &staffDelivery{config: cfg}
	var member, generation string
	e = tx.QueryRow(`SELECT id,member_id,generation,body,message_id,attempts FROM app_staff_jobs WHERE status='pending' AND app_revision=? AND next_at<=? AND delivery_until<=? ORDER BY updated_at,id LIMIT 1`, revision, now, now).Scan(&d.id, &member, &generation, &d.body, &d.messageID, &d.attempts)
	if e == sql.ErrNoRows {
		must(tx.Commit())
		return nil, nil
	}
	must(e)
	valid := false
	if strings.HasPrefix(member, "guest:") {
		d.openID = strings.TrimPrefix(member, "guest:")
		valid = generation == cfg.TenantKey && d.openID != ""
	} else {
		var currentGeneration string
		d.openID, currentGeneration = staffBinding(tx, cfg, member)
		valid = d.openID != "" && currentGeneration == generation
	}
	if !valid {
		_, e = tx.Exec("UPDATE app_staff_jobs SET status='cancelled',error='绑定或账号已失效',delivery_token='',delivery_until=0 WHERE id=?", d.id)
		must(e)
		must(tx.Commit())
		return nil, nil
	}
	d.token = randomID(16)
	d.attempts++
	_, e = tx.Exec("UPDATE app_staff_jobs SET status='sending',attempts=?,delivery_token=?,delivery_until=? WHERE id=?", d.attempts, d.token, time.Now().Add(staffDeliveryLease).Unix(), d.id)
	must(e)
	must(tx.Commit())
	return d, nil
}

func (a *App) staffFinishDelivery(d *staffDelivery, messageID string, failure error) {
	var remote staffOutboundError
	if d.messageID != "" && errors.As(failure, &remote) && remote.code == 230031 {
		if replaced, err := a.staffReissueExpiredCard(d); replaced {
			return
		} else if err != nil {
			failure = err
		}
	}
	status, errorText, next, attempts := "sent", "", int64(0), 0
	if failure != nil {
		status = "pending"
		attempts = d.attempts
		if staffIsAPIDeferred(failure) {
			attempts = max(attempts-1, 0)
		}
		if attempts >= 5 {
			status = "failed"
		}
		errorText, next = staffOutboundRetry(failure, d.attempts, 8)
	} else if d.messageID == "" {
		// Create UUID deduplication can return a previously-created message after
		// an ambiguous timeout. Persist its ID, then PATCH the current content.
		status = "pending"
	}
	// Cancellation and a newer body win over an old network response. Keep a
	// learned message ID so a newer body can update that message instead of
	// creating another one; a replaced lease cannot mutate this job at all.
	_, _ = a.Store.db.Exec(`UPDATE app_staff_jobs SET
message_id=CASE WHEN message_id='' AND ?<>'' THEN ? ELSE message_id END,
status=CASE WHEN status='sending' AND body=? THEN ? ELSE status END,
error=CASE WHEN status='sending' AND body=? THEN ? ELSE error END,
next_at=CASE WHEN status='sending' AND body=? THEN ? ELSE next_at END,
attempts=CASE WHEN status='sending' AND body=? THEN ? ELSE attempts END,
delivery_token='',delivery_until=0 WHERE id=? AND delivery_token=?`, messageID, messageID, d.body, status, d.body, errorText, d.body, next, d.body, attempts, d.id, d.token)
}

// A rejected PATCH cannot update an old message. Issue a new message instead,
// retaining the business job and rechecking its lease/body before replacement.
func (a *App) staffReissueExpiredCard(d *staffDelivery) (bool, error) {
	a.Store.writes.Lock()
	defer a.Store.writes.Unlock()
	tx, err := a.Store.db.Begin()
	if err != nil {
		return false, fmt.Errorf("无法重新排队最新工作卡片")
	}
	defer tx.Rollback()
	id := randomID(16)
	result, err := tx.Exec(`UPDATE app_staff_jobs SET id=?,message_id='',status='pending',attempts=0,next_at=0,
error='原卡片超过可更新时间，等待发送最新工作卡片',updated_at=?,delivery_token='',delivery_until=0
WHERE id=? AND delivery_token=? AND body=? AND message_id=? AND status='sending'`, id, time.Now().Unix(), d.id, d.token, d.body, d.messageID)
	if err != nil {
		return false, fmt.Errorf("无法重新排队最新工作卡片")
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return false, err
	}
	_, err = tx.Exec("UPDATE app_staff_actions SET job_id=?,expires=max(expires,?) WHERE job_id=?", id, time.Now().Add(30*24*time.Hour).Unix(), d.id)
	if err != nil {
		return false, fmt.Errorf("无法迁移最新工作卡片的动作关联")
	}
	if err = tx.Commit(); err != nil {
		return false, fmt.Errorf("无法保存最新工作卡片")
	}
	return true, nil
}
