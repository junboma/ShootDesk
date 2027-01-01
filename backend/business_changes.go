package main

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// Web and trusted Feishu events enter this module after transport decoding.
// It owns business transaction ordering; adapters never invoke collaboration
// reconciliation or queue synchronization themselves.
type webChange struct {
	revision      string
	actor         User
	route, method string
	payload       M
}

type webChangeResult struct {
	revision            int64
	id                  string
	staff               M
	notificationSkipped bool
	warning             string
}

func (a *App) applyWebChange(request webChange) (webChangeResult, error) {
	route, method, payload := request.route, request.method, request.payload
	var resultID string
	var notificationSkipped bool
	var staffResult M
	var warning string
	// Configuration is an explicit administrator save against the latest
	// transaction state. Background business revisions cannot block it.
	directSettings := route == "/api/settings" && method == "PATCH" || route == "/api/staff" && method == "POST" && containsStrings([]string{"sync-config", "sync-toggle", "enable-service"}, s(payload, "action"))
	result, err := a.Store.changeTxPolicy(request.revision, storeChangePolicy{current: directSettings}, func(draft *State, tx *sql.Tx) {
		user := a.authorizedInTx(*draft, request.actor, tx)
		if directSettings {
			requireAdmin(user)
		}
		if route == "/api/notifications/retry" && method == "POST" {
			retryNotification(tx, user, payload)
			return
		}
		if route == "/api/notifications/cancel" && method == "POST" {
			cancelNotifications(tx, user, payload)
			return
		}
		if route == "/api/settings" && method == "PATCH" {
			a.saveMapSecret(user, tx, payload)
			a.saveWeatherSecret(user, tx, payload)
			a.saveNotificationSecret(user, tx, payload, s(draft.Settings, "notificationProvider"))
			saveFeishuAppConfig(user, tx, payload)
			// First complete configuration starts collaboration automatically.
			// An explicit stop remains authoritative on later saves/restarts.
			if payload["feishuAppConfig"] != nil && draft.Settings["staffCollaborationEnabled"] == nil {
				cfg := readFeishuAppConfig(tx)
				if cfg.AppID != "" && cfg.AppSecret != "" && cfg.TenantKey != "" {
					draft.Settings["staffCollaborationEnabled"] = true
				}
			}
		}
		if strings.HasPrefix(route, "/api/accounts/") {
			accountID := strings.TrimPrefix(route, "/api/accounts/")
			a.accountWrite(draft, user, tx, accountID, method, payload)
			staffAccountBindingChanged(tx, accountID)
			return
		}
		// draft has just been decoded/copied by Store and contains JSON values.
		// Keep an isolated pre-change view without a second JSON round trip.
		// Runtime-only notification/account branches above do not need this copy.
		oldStaff := copyStoredState(*draft)
		if route == "/api/staff" && method == "POST" {
			staffResult = a.staffWeb(draft, tx, user, payload)
			a.staffSync(draft, oldStaff, tx)
			return
		}
		if route == "/api/restore" && method == "POST" {
			warning = a.restoreBusiness(draft, user, payload)
		} else {
			resultID = a.mutate(draft, user, route, method, payload)
		}
		if strings.HasPrefix(route, "/api/bookings") {
			staffReconcileBookings(draft, oldStaff, user)
		}
		if route == "/api/settings" && method == "PATCH" {
			_, enabledChanged := payload["notificationEnabled"]
			_, providerChanged := payload["notificationProvider"]
			if (enabledChanged || providerChanged || yes(payload, "clearNotification") || yes(payload, "clearFeishuWebhook")) && yes(draft.Settings, "notificationEnabled") {
				provider := s(draft.Settings, "notificationProvider")
				if provider == "" {
					provider = "feishu"
				}
				if !validWebhook(webhookConfigTx(tx, provider).Webhook, provider) {
					fail(400, "启用通知前请先配置所选服务商的官方 Webhook；清除时请同时关闭通知")
				}
			}
			cancelObsoleteNotifications(tx, draft.Settings)
			advanceNotificationConfigRevision(tx, payload, false)
		}
		if strings.HasPrefix(route, "/api/members/") && !a.testIdentity {
			id := strings.TrimPrefix(route, "/api/members/")
			before := find(oldStaff.Members, id)
			after := find(draft.Members, id)
			if before != nil && after != nil && (s(before, "role") != s(after, "role") || memberCanRunBusiness(before) != memberCanRunBusiness(after) || jsonText(memberWorkRoles(before)) != jsonText(memberWorkRoles(after)) || yes(before, "active") != yes(after, "active")) {
				_, err := tx.Exec("UPDATE app_accounts SET version=version+1 WHERE member_id=?", id)
				must(err)
				_, err = tx.Exec("DELETE FROM app_sessions WHERE member_id=?", id)
				must(err)
				staffRevokeBinding(tx, id, "人员权限已变更，请重新绑定")
			}
		}
		if route == "/api/restore" && !a.testIdentity {
			// Keep current administrators usable when restoring older business backups.
			for _, m := range oldStaff.Members {
				if s(m, "role") == "admin" && yes(m, "active") && find(draft.Members, s(m, "id")) == nil {
					draft.Members = append(draft.Members, m)
				}
			}
			_, err := tx.Exec("DELETE FROM app_sessions")
			must(err)
		}
		if route == "/api/restore" {
			advanceNotificationConfigRevision(tx, nil, true)
			draft.Settings["staffCollaborationEnabled"] = false
			staffReset(tx)
			_, err := tx.Exec("UPDATE app_notification_jobs SET status='cancelled',last_error='业务数据已恢复，旧通知已取消' WHERE status IN ('pending','sending','failed')")
			must(err)
		}
		if !a.testIdentity {
			a.ensureAccountAdmin(*draft, tx)
		}
		notificationSkipped = enqueueNotification(tx, *draft, route, method, resultID)
		a.staffSync(draft, oldStaff, tx)
		if route == "/api/settings" && payload["feishuAppConfig"] != nil {
			a.staffSync(draft, State{}, tx)
		}
	})
	if err != nil {
		return webChangeResult{}, err
	}

	return webChangeResult{revision: result.Revision, id: resultID, staff: staffResult, notificationSkipped: notificationSkipped, warning: warning}, nil
}

// Only events persisted by the official authenticated dispatcher reach here.
type staffInboxEvent struct {
	id, revision, tenant, open, messageID, kind, raw string
}

func (a *App) applyStaffEvent(event staffInboxEvent) error {
	id, revision, tenant, open := event.id, event.revision, event.tenant, event.open
	messageID, kind, raw := event.messageID, event.kind, event.raw
	_, err := a.Store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
		var status string
		must(tx.QueryRow("SELECT status FROM app_staff_inbox WHERE id=?", id).Scan(&status))
		if status != "pending" {
			return
		}
		cfg, rev := readFeishuAppConfigSnapshot(tx)
		if rev != revision || !yes(st.Settings, "staffCollaborationEnabled") {
			fail(409, "旧连接请求已失效")
		}
		body := M{}
		must(json.Unmarshal([]byte(raw), &body))
		old := copyStoredState(*st)
		if kind == "message" {
			a.staffText(st, tx, cfg, rev, tenant, open, s(body, "text"), id)
		} else {
			u, generation := staffBoundUser(*st, tx, cfg.AppID, tenant, open)
			var command, owner, g, ar, job string
			var expires int64
			e := tx.QueryRow("SELECT command,member_id,generation,app_revision,job_id,expires FROM app_staff_actions WHERE id=?", s(body, "token")).Scan(&command, &owner, &g, &ar, &job, &expires)
			if e == sql.ErrNoRows {
				var usedOwner, usedGeneration, usedRevision, usedMessage string
				var until int64
				found := tx.QueryRow("SELECT member_id,generation,app_revision,message_id,expires FROM app_staff_action_receipts WHERE id=?", s(body, "token")).Scan(&usedOwner, &usedGeneration, &usedRevision, &usedMessage, &until)
				if found == nil && usedOwner == memberID(u) && usedGeneration == generation && usedRevision == rev && usedMessage == messageID && until >= time.Now().Unix() {
					_, e = tx.Exec("UPDATE app_staff_inbox SET status='done',body='{}' WHERE id=?", id)
					must(e)
					return
				}
				fail(409, "卡片已失效，请发送菜单获取最新卡片")
			}
			must(e)
			if owner != memberID(u) || g != generation || ar != rev || expires < time.Now().Unix() {
				fail(403, "卡片不属于当前有效账号")
			}
			var sentID string
			must(tx.QueryRow("SELECT message_id FROM app_staff_jobs WHERE id=?", job).Scan(&sentID))
			if sentID == "" || sentID != messageID {
				fail(403, "消息关联不匹配")
			}
			cmd := M{}
			must(json.Unmarshal([]byte(command), &cmd))
			cmd["operationId"] = s(body, "token")
			a.staffCommand(st, tx, cfg, rev, u, cmd, obj(body["form"]), id)
			_, e = tx.Exec("INSERT OR IGNORE INTO app_staff_action_receipts VALUES(?,?,?,?,?,?)", s(body, "token"), memberID(u), generation, rev, messageID, expires)
			must(e)
			completed := staffCard("操作已完成", "请求已保存。请查看最新的任务、申请或查询结果卡片；可发送“菜单”继续操作。")
			completed["_signature"] = "completed:" + id
			_, e = tx.Exec("UPDATE app_staff_jobs SET body=?,status='pending',attempts=0,next_at=0,error='',updated_at=? WHERE id=?", jsonText(completed), time.Now().Unix(), job)
			must(e)
			_, e = tx.Exec("DELETE FROM app_staff_actions WHERE job_id=?", job)
			must(e)
		}
		a.staffSync(st, old, tx)
		_, e := tx.Exec("UPDATE app_staff_inbox SET status='done',body='{}' WHERE id=?", id)
		must(e)
	})
	return err
}
