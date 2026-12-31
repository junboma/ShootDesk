package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type notificationRoundTripper struct {
	body []byte
	url  string
}

func (r *notificationRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	r.body, _ = io.ReadAll(req.Body)
	r.url = req.URL.String()
	reply := `{"errcode":0}`
	if req.URL.Host == "open.feishu.cn" {
		reply = `{"code":0}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: make(http.Header), Request: req}, nil
}

func TestFeishuNotificationKeepsSecretServerSide(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.db.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu',?)", `{"webhook":"https://open.feishu.cn/open-apis/bot/v2/hook/test-token","secret":"top-secret"}`)
	if err != nil {
		t.Fatal(err)
	}
	f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true, "notificationProvider": "feishu"}, nil), 200)
	state := f.req("admin", "state", "GET", nil, nil)
	f.status(state, 200)
	if strings.Contains(string(state.raw), "top-secret") || strings.Contains(string(state.raw), "example.com/hook") {
		t.Fatal("notification secret leaked in state")
	}
	if !yes(obj(state.body["notification"]), "enabled") || !yes(obj(state.body["notification"]), "configured") {
		t.Fatal("notification state missing")
	}
}

func TestFeishuNotificationSignsTestMessage(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.db.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu',?)", `{"webhook":"https://open.feishu.cn/open-apis/bot/v2/hook/test-token","secret":"secret"}`)
	if err != nil {
		t.Fatal(err)
	}
	f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true, "notificationProvider": "feishu"}, nil), 200)
	transport := &notificationRoundTripper{}
	f.app.NotifyHTTP = &http.Client{Transport: transport}
	f.status(f.req("admin", "notifications/test", "POST", M{}, nil), 200)
	if !strings.Contains(string(transport.body), `"timestamp"`) || !strings.Contains(string(transport.body), `"sign"`) {
		t.Fatal("signed feishu payload missing signature")
	}
	var payload struct {
		Timestamp string `json:"timestamp"`
		Sign      string `json:"sign"`
	}
	if err := json.Unmarshal(transport.body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Sign != feishuSignature(payload.Timestamp, "secret") {
		t.Fatal("signature mismatch")
	}
	if strings.Contains(string(transport.body), "secret") {
		t.Fatal("secret leaked in payload")
	}
}

func TestOtherNotificationPayloads(t *testing.T) {
	for _, provider := range []string{"dingtalk", "wecom"} {
		t.Run(provider, func(t *testing.T) {
			f := newFixture(t)
			secret := ""
			if provider == "dingtalk" {
				secret = "ding-secret"
			}
			_, err := f.store.db.Exec("INSERT INTO app_integration_secrets(name,value) VALUES(?,?)", provider, jsonText(M{"webhook": map[string]string{"dingtalk": "https://oapi.dingtalk.com/robot/send?access_token=test-token", "wecom": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=test-token"}[provider], "secret": secret}))
			if err != nil {
				t.Fatal(err)
			}
			f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true, "notificationProvider": provider}, nil), 200)
			transport := &notificationRoundTripper{}
			f.app.NotifyHTTP = &http.Client{Transport: transport}
			f.status(f.req("admin", "notifications/test", "POST", M{}, nil), 200)
			if !strings.Contains(string(transport.body), `"msgtype":"text"`) {
				t.Fatal("text payload missing")
			}
			if provider == "dingtalk" && (!strings.Contains(transport.url, "timestamp=") || !strings.Contains(transport.url, "sign=")) {
				t.Fatal("dingtalk signature query missing")
			}
		})
	}
}

func TestNotificationReplyAndAddressValidation(t *testing.T) {
	for _, provider := range []string{"feishu", "dingtalk", "wecom"} {
		for _, body := range []string{"", "invalid", "{}", "null", `{"code":123,"errcode":123,"msg":"secret-token","errmsg":"secret-token"}`} {
			err := notificationReply(provider, []byte(body))
			if err == nil {
				t.Fatalf("%s accepted %q", provider, body)
			}
			if strings.Contains(err.Error(), "secret-token") {
				t.Fatal("provider secret leaked")
			}
		}
	}
	if notificationReply("feishu", []byte(`{"StatusCode":0}`)) != nil {
		t.Fatal("legacy success rejected")
	}
	if notificationReply("wecom", []byte(`{"code":0}`)) == nil {
		t.Fatal("wrong provider status accepted")
	}
	for _, address := range []string{"https://127.0.0.1/hook", "https://open.feishu.cn.evil.test/open-apis/bot/v2/hook/token", "https://open.feishu.cn:443/open-apis/bot/v2/hook/token", "https://open.feishu.cn/open-apis/bot/v2/hook/token#fragment", "https://open.feishu.cn/open-apis/bot/v2/hook/../token"} {
		if validWebhook(address, "feishu") {
			t.Fatalf("unsafe address accepted %s", address)
		}
	}
	if validWebhook("https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=a&key=b", "wecom") {
		t.Fatal("duplicate token accepted")
	}
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"notificationProvider": "feishu", "notificationWebhook": "https://127.0.0.1/private"}, nil), 400)
	_, err := f.store.db.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu',?)", jsonText(M{"webhook": "https://127.0.0.1/private"}))
	if err != nil {
		t.Fatal(err)
	}
	if f.app.sendFeishu("test") == nil {
		t.Fatal("previously stored arbitrary address accepted")
	}
}

func TestFeishuOfficialSignatureVector(t *testing.T) {
	if got := feishuSignature("1600000000", "test-secret"); got != "BwqgZGo8lGLJAUAc/kiJR0TDtnLVnsITtszoHeRuXV0=" {
		t.Fatal(got)
	}
}

func TestNotificationConfigurationConsistency(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("admin", "settings", "PATCH", M{"notificationEnabled": true}, nil), 400)
	f.status(f.req("admin", "settings", "PATCH", M{"notificationProvider": "wecom", "notificationEnabled": true, "notificationWebhook": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=test"}, nil), 200)
	f.status(f.req("admin", "settings", "PATCH", M{"notificationSecret": "new-secret"}, nil), 200)
	eq(t, f.app.webhookConfig("wecom").Secret, "new-secret")
	eq(t, f.app.webhookConfig("feishu").Secret, "")
	f.status(f.req("admin", "settings", "PATCH", M{"notificationProvider": "feishu"}, nil), 400)
	f.status(f.req("admin", "settings", "PATCH", M{"clearNotification": true}, nil), 400)
	if f.app.webhookConfig("wecom").Webhook == "" {
		t.Fatal("failed clear did not roll back")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"clearNotification": true, "notificationEnabled": false}, nil), 200)
	eq(t, f.app.webhookConfig("wecom").Webhook, "")
}
