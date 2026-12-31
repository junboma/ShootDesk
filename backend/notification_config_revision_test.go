package main

import (
	"strings"
	"testing"
)

func TestNotificationConfigVersionOnlyTracksConfigurationAndStaysPrivate(t *testing.T) {
	f := newFixture(t)
	version := func() string {
		r := f.req("admin", "state", "GET", nil, nil)
		f.status(r, 200)
		return s(obj(r.body["notification"]), "configRevision")
	}
	initial := version()
	if initial == "" {
		t.Fatal("missing initial concurrency marker")
	}
	webhook := "https://open.feishu.cn/open-apis/bot/v2/hook/local-config-test"
	f.status(f.req("admin", "settings", "PATCH", M{"notificationProvider": "feishu", "notificationWebhook": webhook, "notificationSecret": "local-private-secret", "notificationEnabled": true}, nil), 200)
	configured := version()
	if configured == initial {
		t.Fatal("credential update did not advance marker")
	}
	f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
	eq(t, version(), configured)
	f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "厦门"}, nil), 200)
	eq(t, version(), configured)
	for _, payload := range []M{{"notificationEnabled": false}, {"notificationSecret": "replacement-private-secret"}, {"notificationProvider": "wecom"}, {"clearNotification": true}} {
		before := version()
		f.status(f.req("admin", "settings", "PATCH", payload, nil), 200)
		if version() == before {
			t.Fatal("notification configuration change kept stale marker")
		}
	}
	before := version()
	f.status(f.req("admin", "settings", "PATCH", M{"notificationWebhook": "invalid-url"}, nil), 400)
	eq(t, version(), before)
	state := f.req("alice", "state", "GET", nil, nil)
	if state.body["notification"] != nil {
		t.Fatal("non-admin received private configuration metadata")
	}
	for _, route := range []string{"state", "backup"} {
		r := f.req("admin", route, "GET", nil, nil)
		f.status(r, 200)
		if strings.Contains(string(r.raw), webhook) || strings.Contains(string(r.raw), "private-secret") {
			t.Fatal("credential leaked")
		}
		if route == "backup" && (strings.Contains(string(r.raw), before) || strings.Contains(string(r.raw), "notification_config_revision")) {
			t.Fatal("runtime version entered business backup")
		}
	}
}
