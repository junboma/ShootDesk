package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFeishuEnterpriseConfigPreservesRealCredentialsAndHidesLegacyRecipient(t *testing.T) {
	f := newFixture(t)
	legacy := M{"appId": "cli_real", "appSecret": "private-real-secret", "tenantKey": "tenant_real", "testOpenId": "ou_legacy_private"}
	_, err := f.store.db.Exec("INSERT OR REPLACE INTO app_integration_secrets(name,value) VALUES('feishu_app',?)", jsonText(legacy))
	must(err)
	res := f.req("admin", "state", "GET", nil, nil)
	f.status(res, 200)
	config := obj(res.body["feishuApp"])
	eq(t, s(config, "appId"), "cli_real")
	eq(t, s(config, "tenantKey"), "tenant_real")
	for _, key := range []string{"test", "testOpenId", "testOpenIdConfigured", "testConfigured", "connectionStatus", "appSecret"} {
		if _, exists := config[key]; exists {
			t.Fatalf("retired or private field returned: %s", key)
		}
	}
	if strings.Contains(string(res.raw), "ou_legacy_private") || strings.Contains(string(res.raw), "private-real-secret") {
		t.Fatal("private legacy configuration leaked")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "", "appSecret": "", "tenantKey": ""}}, nil), 200)
	cfg := readFeishuAppConfig(f.store.db)
	if cfg.AppID != "cli_real" || cfg.TenantKey != "tenant_real" || cfg.AppSecret != "private-real-secret" {
		t.Fatal("upgrade save changed existing enterprise credentials")
	}
	var raw string
	must(f.store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='feishu_app'").Scan(&raw))
	if strings.Contains(raw, "testOpenId") {
		t.Fatal("next save retained obsolete test recipient")
	}
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": true}, nil), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"testOpenId": "ou_old_page"}}, nil), 400)
}

func TestRetiredFeishuTestEndpointsCannotStartConnectionsOrSendCards(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.db.Exec("DROP TABLE booking_staff")
	must(err)
	_, err = f.store.db.Exec("DROP TABLE bookings")
	must(err)
	for _, route := range []string{"/api/feishu-app/test", "/api/feishu-app/status"} {
		for _, method := range []string{"GET", "POST"} {
			for _, who := range []struct {
				name   string
				status int
			}{{"", 401}, {"alice", 403}, {"admin", 410}} {
				r := httptest.NewRequest(method, prefix+route, strings.NewReader(`{"action":"send"}`))
				if who.name != "" {
					r.Header.Set("X-Trim-Userid", who.name)
					r.Header.Set("X-Trim-Username", who.name)
					if who.name == "admin" {
						r.Header.Set("X-Trim-Isadmin", "true")
					}
				}
				w := httptest.NewRecorder()
				f.app.private().ServeHTTP(w, r)
				eq(t, w.Code, who.status)
			}
		}
	}
	var jobs int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs").Scan(&jobs))
	eq(t, jobs, 0)
}

func TestEnterpriseBusinessCardsNeedNoTestRecipientOrTemplate(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_real_alice")
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "", "appSecret": "", "tenantKey": ""}}, nil), 200)
	var bindings int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", f.ids["alice"]).Scan(&bindings))
	eq(t, bindings, 1)
	_, err := f.store.db.Exec("DELETE FROM app_staff_jobs")
	must(err)
	booking := staffBooking(t, f, M{"title": "真实企业拍摄"})
	var body string
	must(f.store.db.QueryRow("SELECT body FROM app_staff_jobs WHERE member_id=? AND logical_key LIKE ?", f.ids["alice"], "%:booking:"+s(booking, "id")).Scan(&body))
	for _, content := range []string{"真实企业拍摄", "确认接单", "无法接单", "staff_action"} {
		if !strings.Contains(body, content) {
			t.Fatalf("generated business card missing %s", content)
		}
	}
	_, revision := readFeishuAppConfigSnapshot(f.store.db)
	delivery, err := f.app.staffClaimDelivery(revision)
	if err != nil || delivery == nil || delivery.openID != "ou_real_alice" {
		t.Fatalf("business card could not be claimed for real bound employee: %v", err)
	}
}
