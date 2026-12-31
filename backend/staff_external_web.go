package main

import (
	"database/sql"
	"time"
)

func (a *App) staffExternalCommand(st *State, tx *sql.Tx, u User, raw M) (M, bool) {
	action := s(raw, "action")
	if action != "sync-config" && action != "sync-toggle" && action != "sync-retry" && action != "sync-check" && action != "sync-resume-quota" && action != "sync-confirm-absent" {
		return nil, false
	}
	if action == "sync-check" {
		staffRequestExternalCheck(tx, u)
		return M{}, true
	}
	requireAdmin(u)
	if action == "sync-toggle" {
		enabled, ok := raw["enabled"].(bool)
		if !ok {
			fail(400, "功能开关必须为布尔值")
		}
		feature := s(raw, "feature")
		cfg := readStaffExternalConfig(tx)
		var target *bool
		switch feature {
		case "tasks":
			target = &cfg.Tasks
		case "calendar":
			target = &cfg.Calendar
		case "bitable":
			target = &cfg.Bitable
		default:
			fail(400, "飞书功能不受支持")
		}
		if expected, exists := raw["expectedEnabled"]; exists {
			value, valid := expected.(bool)
			if !valid || value != *target {
				fail(409, "该功能开关已变化，请刷新后核对")
			}
		}
		if enabled && s(raw, "confirm") != "确认" {
			fail(400, "请确认启用此项飞书联动")
		}
		*target = enabled
		a.staffSaveExternalConfig(st, tx, u, cfg, "切换飞书联动："+feature)
		return M{}, true
	}
	if action == "sync-confirm-absent" {
		if s(raw, "confirm") != "已核对未创建" {
			fail(400, "必须先在飞书核对不存在对应资源，再输入已核对未创建")
		}
		var body, status, synced string
		var leaseUntil int64
		must(tx.QueryRow("SELECT body,status,synced_body,lease_until FROM app_staff_external WHERE id=?", s(raw, "id")).Scan(&body, &status, &synced, &leaseUntil))
		if status == "sending" || synced != "" || leaseUntil > time.Now().Unix() {
			fail(409, "资源已经确认或正在同步，不能当作未创建重建")
		}
		value := M{}
		must(jsonUnmarshal(body, &value))
		target := "pending"
		if !yes(value, "active") {
			target = "cancelled"
		}
		_, err := tx.Exec("UPDATE app_staff_external SET status=?,remote_id='',attendee_id='',create_token=?,create_body='',attempts=0,next_at=0,error='' WHERE id=?", target, staffExternalUUID(), s(raw, "id"))
		must(err)
		staffAudit(st, u, "人工确认飞书资源未创建", s(raw, "id"), "")
		return M{}, true
	}
	if action == "sync-retry" {
		staffExternalRetry(tx, raw)
		return M{}, true
	}
	if action == "sync-resume-quota" {
		if s(raw, "confirm") != "确认" {
			fail(400, "请核对企业官方额度后确认恢复")
		}
		cfg, _ := readFeishuAppConfigSnapshot(tx)
		_, err := tx.Exec("DELETE FROM app_staff_api_pause WHERE app_id=? AND tenant=?", cfg.AppID, cfg.TenantKey)
		must(err)
		staffAudit(st, u, "恢复飞书额度暂停", "", "")
		return M{}, true
	}
	if s(raw, "confirm") != "确认" {
		fail(400, "请确认同步范围和本地预算")
	}
	input := obj(raw["config"])
	for key := range input {
		if !containsStrings([]string{"tasks", "calendar", "bitable", "calendarId", "baseToken", "tableId", "monthlyBudget", "pollMinutes"}, key) {
			fail(400, "联动配置字段不受支持")
		}
	}
	for _, key := range []string{"tasks", "calendar", "bitable"} {
		if _, ok := input[key].(bool); !ok {
			fail(400, "联动开关格式不正确")
		}
	}
	cfg := staffExternalConfig{Tasks: yes(input, "tasks"), Calendar: yes(input, "calendar"), Bitable: yes(input, "bitable"), CalendarID: textField(input, "calendarId", 256), BaseToken: textField(input, "baseToken", 128), TableID: textField(input, "tableId", 128), MonthlyBudget: int(integer(def(input, "monthlyBudget", 0), 0, 100000000, "本地月度预算")), PollMinutes: int(integer(def(input, "pollMinutes", 60), 60, 1440, "任务对账间隔"))}
	a.staffSaveExternalConfig(st, tx, u, cfg, "更新飞书可选联动配置")
	return M{}, true
}

func staffRequestExternalCheck(tx *sql.Tx, u User) {
	cfg, _ := readFeishuAppConfigSnapshot(tx)
	_, err := tx.Exec(`UPDATE app_staff_external SET check_requested=1 WHERE id IN(SELECT id FROM app_staff_external WHERE app_id=? AND tenant=? AND kind='task' AND status IN ('synced','poll-failed') AND json_extract(body,'$.active')=1 AND (? OR member_id=?) AND cast(json_extract(body,'$.start') AS INTEGER)<=? AND cast(json_extract(body,'$.end') AS INTEGER)>=? ORDER BY polled_at,id LIMIT 50)`, cfg.AppID, cfg.TenantKey, manages(u), memberID(u), time.Now().Add(7*24*time.Hour).UnixMilli(), time.Now().Add(-7*24*time.Hour).UnixMilli())
	must(err)
}

// Toggle commands merge into the current transaction config, never into a stale
// copy supplied by the browser. Turning one feature off preserves all others.
func (a *App) staffSaveExternalConfig(st *State, tx *sql.Tx, u User, cfg staffExternalConfig, audit string) {
	if (cfg.Tasks || cfg.Calendar || cfg.Bitable) && cfg.MonthlyBudget <= 0 {
		fail(400, "实际额度尚未核实时，请先设置保守的本地月度预算")
	}
	if cfg.Calendar && !match(`^[A-Za-z0-9_@.:-]+$`, cfg.CalendarID) {
		fail(400, "请填写应用有写权限的日历ID")
	}
	if cfg.Bitable && (!match(`^[A-Za-z0-9_]+$`, cfg.BaseToken) || !match(`^[A-Za-z0-9_]+$`, cfg.TableID)) {
		fail(400, "请填写已授权给应用的多维表格 app_token 与 table_id")
	}
	app, _ := readFeishuAppConfigSnapshot(tx)
	if (cfg.Tasks || cfg.Calendar || cfg.Bitable) && (app.AppID == "" || app.TenantKey == "") {
		fail(400, "请先配置企业应用和 tenant_key")
	}
	// A settings save is not a forced resynchronization command. Validate the
	// current permissions and input first, then leave queues and audit history
	// alone when the effective configuration is unchanged.
	if cfg == readStaffExternalConfig(tx) {
		return
	}
	_, err := tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('staff_external',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", jsonText(cfg))
	must(err)
	a.staffExternalPlan(st, State{}, tx)
	staffAudit(st, u, audit, "", "")
}
