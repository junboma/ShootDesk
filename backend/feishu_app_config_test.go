package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestFeishuAppConfigVersionSeparatesUnrelatedUpdates(t *testing.T) {
	f := newFixture(t)
	readVersion := func() string {
		res := f.req("admin", "state", "GET", nil, nil)
		f.status(res, 200)
		return s(obj(res.body["feishuApp"]), "configRevision")
	}
	initial := readVersion()
	if initial == "" {
		t.Fatal("missing configuration version")
	}
	oldGlobal := f.snapshot().Revision
	f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "北京"}, nil), 200)
	if readVersion() != initial {
		t.Fatal("unrelated settings invalidated Feishu form")
	}
	config := M{"appId": "cli_version", "appSecret": "private-version-secret", "tenantKey": "tenant_old"}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": config}, map[string]string{"If-Match": fmt.Sprint(oldGlobal)}), 200)
	if readVersion() == initial {
		t.Fatal("direct administrator save did not change configuration version")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": config}, nil), 200)
	saved := readVersion()
	if saved == initial {
		t.Fatal("actual config update did not invalidate old forms")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appSecret": "rolled-back"}, "notificationEnabled": true}, nil), 400)
	if readVersion() != saved {
		t.Fatal("failed transaction changed configuration version")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_new", "appSecret": "new-secret"}}, nil), 200)
	cfg := readFeishuAppConfig(f.store.db)
	if cfg.AppID != "cli_new" || cfg.TenantKey != "" {
		t.Fatal("two-field application switch retained old recipient")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_new", "tenantKey": "tenant_old"}}, nil), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_switched", "appSecret": "another-secret", "tenantKey": "tenant_old"}}, nil), 200)
	cfg = readFeishuAppConfig(f.store.db)
	if cfg.TenantKey != "tenant_old" {
		t.Fatal("explicitly confirmed enterprise scope was lost")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"clear": true}}, nil), 200)
	cleared := readVersion()
	if cleared == initial || cleared == saved {
		t.Fatal("clear reused an old version")
	}
}

func TestFeishuAppConfigPrivatePersistence(t *testing.T) {
	f := newFixture(t)
	config := M{"appId": "cli_private_app", "appSecret": "private-app-secret", "tenantKey": "private-tenant"}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": config}, nil), 200)
	got := readFeishuAppConfig(f.store.db)
	if got.AppID != s(config, "appId") || got.AppSecret != s(config, "appSecret") || got.TenantKey != s(config, "tenantKey") {
		t.Fatal("application configuration was not persisted")
	}
	for _, route := range []string{"state", "backup"} {
		res := f.req("admin", route, "GET", nil, nil)
		f.status(res, 200)
		for key, value := range config {
			if (route == "backup" || key == "appSecret") && strings.Contains(string(res.raw), value.(string)) {
				t.Fatalf("private application configuration leaked into %s", route)
			}
		}
		if route == "state" {
			state := obj(res.body["feishuApp"])
			for _, key := range []string{"appId", "tenantKey"} {
				eq(t, s(state, key), s(config, key))
			}
			if _, exists := state["appSecret"]; exists {
				t.Fatal("secret field returned to frontend")
			}
			if !yes(state, "configured") || !yes(state, "tenantKeyConfigured") {
				t.Fatal("saved enterprise configuration incorrectly reported as missing")
			}
		}
	}
	for _, user := range []string{"alice", "reception"} {
		res := f.req(user, "state", "GET", nil, nil)
		f.status(res, 200)
		if _, exists := res.body["feishuApp"]; exists {
			t.Fatal("non-admin received application configuration state")
		}
		f.status(f.req(user, "settings", "PATCH", M{"feishuAppConfig": M{"clear": true}}, nil), 403)
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "", "appSecret": "", "tenantKey": ""}}, nil), 200)
	if readFeishuAppConfig(f.store.db) != got {
		t.Fatal("blank form erased saved credentials")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"clear": true}}, nil), 200)
	if readFeishuAppConfig(f.store.db) != (feishuAppConfig{}) {
		t.Fatal("clear did not remove application configuration")
	}
}

func TestFeishuAppConfigValidationAndRollback(t *testing.T) {
	f := newFixture(t)
	for _, input := range []any{nil, "invalid", M{"appId": "cli_only"}, M{"appId": "cli_a", "appSecret": "secret", "tenantKey": 42}, M{"appId": "cli_a", "appSecret": "bad\nsecret"}, M{"clear": "true"}} {
		f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": input}, nil), 400)
		if readFeishuAppConfig(f.store.db) != (feishuAppConfig{}) {
			t.Fatal("invalid configuration was partially saved")
		}
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_first", "appSecret": "first-secret"}}, nil), 200)
	before := readFeishuAppConfig(f.store.db)
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_second"}}, nil), 400)
	if readFeishuAppConfig(f.store.db) != before {
		t.Fatal("application switch reused the old application's secret")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appSecret": "replacement"}, "notificationEnabled": true}, nil), 400)
	if readFeishuAppConfig(f.store.db) != before {
		t.Fatal("failed settings transaction persisted a credential change")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"feishuAppConfig": M{"appId": "cli_second", "appSecret": "new-secret", "tenantKey": "new-tenant"}}, nil), 200)
	if readFeishuAppConfig(f.store.db).AppID != "cli_second" {
		t.Fatal("complete application replacement failed")
	}
}
