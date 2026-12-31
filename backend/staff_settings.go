package main

import "time"

// Settings needs a small, administrator-only view, not all bookings, events or
// staff job bodies. Credentials are intentionally absent from this projection.
func (a *App) staffSettingsView(st State, u User) M {
	requireAdmin(u)
	cfg, revision := readFeishuAppConfigSnapshot(a.Store.db)
	config := readStaffExternalConfig(a.Store.db)
	var bound, pending, used int
	var paused int64
	must(a.Store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE app_id=? AND tenant=?", cfg.AppID, cfg.TenantKey).Scan(&bound))
	must(a.Store.db.QueryRow("SELECT count(*) FROM app_staff_invites WHERE status='requested' AND app_revision=? AND expires>?", revision, time.Now().Unix()).Scan(&pending))
	must(a.Store.db.QueryRow("SELECT coalesce((SELECT used FROM app_staff_usage WHERE month=? AND app_id=? AND tenant=?),0)", staffMonth(), cfg.AppID, cfg.TenantKey).Scan(&used))
	must(a.Store.db.QueryRow("SELECT coalesce((SELECT until_at FROM app_staff_api_pause WHERE app_id=? AND tenant=?),0)", cfg.AppID, cfg.TenantKey).Scan(&paused))
	return M{"revision": st.Revision, "enabled": yes(st.Settings, "staffCollaborationEnabled"), "appReady": cfg.AppID != "" && cfg.AppSecret != "" && cfg.TenantKey != "", "runtime": a.staffStatus(), "config": config, "bindings": bound, "pendingBindings": pending, "used": used, "month": staffMonth(), "pausedUntil": paused}
}
