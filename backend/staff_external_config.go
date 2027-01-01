package main

import (
	"database/sql"
	"encoding/json"
	"time"
)

// Runtime configuration and remote IDs deliberately do not enter business backups.
type staffExternalConfig struct {
	Tasks         bool   `json:"tasks"`
	Calendar      bool   `json:"calendar"`
	Bitable       bool   `json:"bitable"`
	CalendarID    string `json:"calendarId"`
	BaseToken     string `json:"baseToken"`
	TableID       string `json:"tableId"`
	MonthlyBudget int    `json:"monthlyBudget"`
	PollMinutes   int    `json:"pollMinutes"`
}
type staffDBReader interface{ QueryRow(string, ...any) *sql.Row }

func readStaffExternalConfig(db staffDBReader) staffExternalConfig {
	cfg := staffExternalConfig{PollMinutes: 60}
	var raw string
	err := db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='staff_external'").Scan(&raw)
	if err == sql.ErrNoRows {
		// User-confirmed tenant entitlement; existing saved budgets, including
		// an explicit zero, are never overwritten by this new-install default.
		cfg.MonthlyBudget = 1_000_000
		return cfg
	}
	if err != sql.ErrNoRows {
		must(err)
		must(json.Unmarshal([]byte(raw), &cfg))
	}
	return cfg
}
func staffMonth() string {
	return time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01")
}
func (a *App) staffExternalView(cfg feishuAppConfig) M {
	options := readStaffExternalConfig(a.Store.db)
	var used int
	var paused int64
	must(a.Store.db.QueryRow("SELECT coalesce((SELECT until_at FROM app_staff_api_pause WHERE app_id=? AND tenant=?),0)", cfg.AppID, cfg.TenantKey).Scan(&paused))
	must(a.Store.db.QueryRow("SELECT coalesce((SELECT used FROM app_staff_usage WHERE month=? AND app_id=? AND tenant=?),0)", staffMonth(), cfg.AppID, cfg.TenantKey).Scan(&used))
	rows, err := a.Store.db.Query("SELECT id,kind,booking_id,member_id,status,error,remote_id,synced_body='' FROM app_staff_external WHERE app_id=? AND tenant=? ORDER BY rowid DESC LIMIT 100", cfg.AppID, cfg.TenantKey)
	must(err)
	defer rows.Close()
	jobs := []M{}
	for rows.Next() {
		var id, kind, booking, member, status, message, remote string
		var unverified bool
		must(rows.Scan(&id, &kind, &booking, &member, &status, &message, &remote, &unverified))
		jobs = append(jobs, M{"id": id, "kind": kind, "bookingId": booking, "memberId": member, "status": status, "error": message, "remoteId": remote, "needsResourceCheck": unverified && (status == "uncertain" || remote != "")})
	}
	must(rows.Err())
	return M{"config": options, "used": used, "pausedUntil": paused, "month": staffMonth(), "jobs": jobs, "usageScope": "仅本系统已计数的REST请求（含可能豁免的请求），不代表飞书企业官方用量或余额"}
}
