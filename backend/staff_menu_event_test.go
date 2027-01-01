package main

import (
	"context"
	"testing"
)

func TestStaffMenuEventUsesVerifiedCommandPath(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_menu")
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	event := func(id, key, tenant string) M {
		return M{"schema": "2.0", "header": M{"event_id": id, "event_type": "application.bot.menu_v6", "app_id": cfg.AppID, "tenant_key": tenant}, "event": M{"event_key": key, "operator": M{"operator_id": M{"open_id": "ou_menu"}}}}
	}
	dispatch := func(e M) {
		_, err := f.app.staffDispatcher(cfg, rev).Do(context.Background(), []byte(jsonText(e)))
		must(err)
	}
	dispatch(event("menu-event", "lf_today", cfg.TenantKey))
	dispatch(event("menu-event", "lf_today", cfg.TenantKey))
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE id='menu-event'").Scan(&count))
	eq(t, count, 1)
	f.app.staffProcessInbox()
	var status string
	must(f.store.db.QueryRow("SELECT status FROM app_staff_inbox WHERE id='menu-event'").Scan(&status))
	eq(t, status, "done")
	dispatch(event("wrong-tenant", "lf_today", "other"))
	dispatch(event("unknown-menu", "send_alarm", cfg.TenantKey))
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE id IN ('wrong-tenant','unknown-menu')").Scan(&count))
	eq(t, count, 0)
	dispatch(event("forbidden-menu", "lf_manage", cfg.TenantKey))
	f.app.staffProcessInbox()
	must(f.store.db.QueryRow("SELECT status FROM app_staff_inbox WHERE id='forbidden-menu'").Scan(&status))
	eq(t, status, "failed")
}

func TestFirstCompleteFeishuConfigAutoStartsButHonorsStop(t *testing.T) {
	f := newFixture(t)
	config := M{"appId": "cli_auto", "appSecret": "private-test", "tenantKey": "tenant_auto"}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": config}, nil), 200)
	eq(t, yes(f.snapshot().Settings, "staffCollaborationEnabled"), true)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": false}, nil), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": config}, nil), 200)
	eq(t, yes(f.snapshot().Settings, "staffCollaborationEnabled"), false)
}
