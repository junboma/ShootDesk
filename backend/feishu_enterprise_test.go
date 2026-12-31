package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestFeishuEnterpriseConfigKeepsCredentialsPrivateAndUnchanged(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_real", "appSecret": "private-real-secret", "tenantKey": "tenant_real"}}, nil), 200)
	_, revision := readFeishuAppConfigSnapshot(f.store.db)
	var original string
	must(f.store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='feishu_app'").Scan(&original))
	res := f.req("admin", "state", "GET", nil, nil)
	f.status(res, 200)
	config := obj(res.body["feishuApp"])
	eq(t, s(config, "appId"), "cli_real")
	eq(t, s(config, "tenantKey"), "tenant_real")
	for key := range config {
		if !containsStrings([]string{"detailBaseUrl", "appId", "tenantKey", "configRevision", "configured", "appIdConfigured", "appSecretConfigured", "tenantKeyConfigured"}, key) {
			t.Fatalf("unexpected or private configuration field returned: %s", key)
		}
	}
	if strings.Contains(string(res.raw), "private-real-secret") {
		t.Fatal("private enterprise credential leaked")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "", "appSecret": "", "tenantKey": ""}}, nil), 200)
	cfg, afterRevision := readFeishuAppConfigSnapshot(f.store.db)
	if cfg.AppID != "cli_real" || cfg.TenantKey != "tenant_real" || cfg.AppSecret != "private-real-secret" {
		t.Fatal("unchanged save changed enterprise credentials")
	}
	var after string
	must(f.store.db.QueryRow("SELECT value FROM app_integration_secrets WHERE name='feishu_app'").Scan(&after))
	eq(t, afterRevision, revision)
	eq(t, after, original)
	f.status(f.req("admin", "staff", "POST", M{"action": "enable-service", "enabled": true}, nil), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"unsupportedRecipient": "not-supported"}}, nil), 400)
}

func TestRemovedFeishuDiagnosticsUseOrdinaryUnknownEndpointBehavior(t *testing.T) {
	f := newFixture(t)
	requests := 0
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(*http.Request) (*http.Response, error) {
		requests++
		t.Fatal("unknown endpoint attempted an outbound request")
		return nil, nil
	})}
	before := f.snapshot()
	for _, method := range []string{"GET", "POST"} {
		for _, user := range []string{"", "alice", "admin"} {
			var body M
			if method == "POST" {
				body = M{"action": "send"}
			}
			ordinary := f.req(user, "unknown-diagnostic", method, body, nil)
			for _, route := range []string{"feishu-app/test", "feishu-app/status"} {
				response := f.req(user, route, method, body, nil)
				eq(t, response.code, ordinary.code)
				if response.code < 400 || response.code == 410 {
					t.Fatalf("removed diagnostic retained special handling: %s %s: %d", method, route, response.code)
				}
			}
		}
	}
	eq(t, f.snapshot(), before)
	eq(t, requests, 0)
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
