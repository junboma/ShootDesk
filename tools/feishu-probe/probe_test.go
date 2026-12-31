package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
)

func testProbe(t *testing.T) *probe {
	t.Helper()
	p, err := newProbe("cli_test", "tenant_test", "ou_test")
	if err != nil {
		t.Fatal(err)
	}
	p.recordMessage("om_test")
	return p
}

func eventJSON(p *probe) map[string]any {
	return map[string]any{
		"schema": "2.0",
		"header": map[string]any{"event_id": "event-1", "event_type": "card.action.trigger", "app_id": p.appID, "tenant_key": p.tenant},
		"event": map[string]any{
			"operator": map[string]any{"open_id": p.openID, "tenant_key": p.tenant},
			"action":   map[string]any{"tag": "button", "value": map[string]any{"lumotionflow_probe": p.nonce}},
			"context":  map[string]any{"open_message_id": "om_test"},
		},
	}
}

func TestOfficialDispatcherCallbackAndReplay(t *testing.T) {
	p := testProbe(t)
	d := p.dispatcher()
	body, _ := json.Marshal(eventJSON(p))
	for i := 0; i < 2; i++ {
		result, err := d.Do(context.Background(), body)
		if err != nil {
			t.Fatal(err)
		}
		response, ok := result.(*callback.CardActionTriggerResponse)
		if !ok || response.Toast.Type != "success" || response.Card == nil || response.Card.Type != "raw" {
			t.Fatalf("unexpected response: %#v", result)
		}
		if i == 1 && !strings.Contains(response.Toast.Content, "未重复") {
			t.Fatal("duplicate callback did not report current result")
		}
	}
	select {
	case <-p.verified:
	default:
		t.Fatal("matching callback was not verified")
	}
}

func TestUntrustedOrStaleCallbackDenied(t *testing.T) {
	for _, field := range []string{"app_id", "tenant_key", "event_id", "event_type", "open_id", "operator_tenant", "nonce", "message", "tag", "no_event", "no_operator", "no_action", "no_context"} {
		t.Run(field, func(t *testing.T) {
			p := testProbe(t)
			body := eventJSON(p)
			header := body["header"].(map[string]any)
			event := body["event"].(map[string]any)
			switch field {
			case "app_id", "tenant_key", "event_type":
				header[field] = "wrong"
			case "event_id":
				header[field] = ""
			case "open_id":
				event["operator"].(map[string]any)["open_id"] = "another-user"
			case "operator_tenant":
				event["operator"].(map[string]any)["tenant_key"] = "another-tenant"
			case "nonce":
				event["action"].(map[string]any)["value"] = map[string]any{"lumotionflow_probe": "old-session"}
			case "message":
				event["context"].(map[string]any)["open_message_id"] = "old-message"
			case "tag":
				event["action"].(map[string]any)["tag"] = "input"
			case "no_event":
				body["event"] = nil
			default:
				delete(event, strings.TrimPrefix(field, "no_"))
			}
			data, _ := json.Marshal(body)
			var e callback.CardActionTriggerEvent
			if err := json.Unmarshal(data, &e); err != nil {
				t.Fatal(err)
			}
			response, err := p.handle(context.Background(), &e)
			if err != nil || response.Toast.Type != "error" || p.accepted || response.Card != nil {
				t.Fatal("untrusted callback accepted or exposed card")
			}
		})
	}
}

func TestConcurrentClicksAreIdempotent(t *testing.T) {
	p := testProbe(t)
	data, _ := json.Marshal(eventJSON(p))
	var event callback.CardActionTriggerEvent
	json.Unmarshal(data, &event)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			response, err := p.handle(context.Background(), &event)
			if err != nil || response.Toast.Type != "success" {
				t.Error("concurrent click failed")
			}
		}()
	}
	wg.Wait()
}

func TestRejectedCallbackReportsSpecificReasonAndAllowsCorrectRetry(t *testing.T) {
	for _, tc := range []struct{ field, code string }{
		{"app_id", "F03"}, {"tenant_key", "F04"}, {"open_id", "F06"},
		{"operator_tenant", "F08"}, {"nonce", "F09"}, {"message", "F11"},
		{"event_id", "F02"}, {"not_ready", "F10"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			p := testProbe(t)
			var reported []string
			p.onReject = func(message string) { reported = append(reported, message) }
			data := eventJSON(p)
			header := data["header"].(map[string]any)
			event := data["event"].(map[string]any)
			switch tc.field {
			case "app_id", "tenant_key":
				header[tc.field] = "private-wrong-value"
			case "event_id":
				header[tc.field] = ""
			case "open_id":
				event["operator"].(map[string]any)["open_id"] = "private-wrong-value"
			case "operator_tenant":
				event["operator"].(map[string]any)["tenant_key"] = "private-wrong-value"
			case "nonce":
				event["action"].(map[string]any)["value"] = map[string]any{"lumotionflow_probe": "private-wrong-value"}
			case "message":
				event["context"].(map[string]any)["open_message_id"] = "private-wrong-value"
			case "not_ready":
				p.recordMessage("")
			}
			raw, _ := json.Marshal(data)
			var e callback.CardActionTriggerEvent
			json.Unmarshal(raw, &e)
			response, err := p.handle(context.Background(), &e)
			if err != nil || response.Toast.Type != "error" || !strings.Contains(response.Toast.Content, tc.code) || len(reported) != 1 || reported[0] != response.Toast.Content {
				t.Fatal("rejection did not reach both client and status with expected reason")
			}
			for _, value := range []string{p.appID, p.tenant, p.openID, p.nonce, "private-wrong-value", "om_test"} {
				if strings.Contains(reported[0], value) {
					t.Fatal("raw identifier leaked")
				}
			}
			select {
			case <-p.verified:
				t.Fatal("rejection marked verified")
			default:
			}
			p.recordMessage("om_test")
			valid, _ := json.Marshal(eventJSON(p))
			json.Unmarshal(valid, &e)
			response, err = p.handle(context.Background(), &e)
			if err != nil || response.Toast.Type != "success" {
				t.Fatal("correct retry rejected")
			}
		})
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendChecksBusinessResponseWithoutLeakingRawErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		wantError  bool
	}{
		{"success", `{"code":0,"data":{"message_id":"om_new"}}`, 200, false},
		{"business_error", `{"code":99991672,"msg":"DO_NOT_LOG_THIS"}`, 200, true},
		{"missing_message", `{"code":0,"data":{}}`, 200, true},
		{"http_error", `{"code":0,"data":{"message_id":"om_wrong"}}`, 500, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testProbe(t)
			p.recordMessage("")
			now := time.Now()
			client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "open.feishu.cn" {
					t.Fatal("unexpected API host")
				}
				body, status := tc.body, tc.status
				if strings.Contains(r.URL.Path, "tenant_access_token") {
					body, status = `{"code":0,"tenant_access_token":"test-only-token","expire":7200}`, 200
				} else {
					var sent map[string]any
					json.NewDecoder(r.Body).Decode(&sent)
					if sent["receive_id"] != p.openID || sent["uuid"] != p.nonce || sent["msg_type"] != "interactive" {
						t.Fatal("wrong recipient, idempotency ID or message type")
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}, Request: r}, nil
			})}
			err := sendTest(context.Background(), imClient(p.appID, "test-only-secret", client), p)
			if (err != nil) != tc.wantError || (err != nil && strings.Contains(err.Error(), "DO_NOT_LOG_THIS")) {
				t.Fatalf("wrong result: %v", err)
			}
			if !tc.wantError && p.messageID != "om_new" {
				t.Fatal("message correlation not saved")
			}
			if time.Since(now) > time.Second {
				t.Fatal("mock send should not wait for a retry")
			}
		})
	}
	p := testProbe(t)
	err := sendTest(context.Background(), imClient("network-error-app", "secret", &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("SECRET-MUST-NOT-LEAK")
	})}), p)
	if err == nil || strings.Contains(err.Error(), "SECRET-MUST-NOT-LEAK") {
		t.Fatal("raw transport error leaked")
	}
}

func TestCLIIsOfflineByDefaultAndRejectsIncompleteConfig(t *testing.T) {
	var out bytes.Buffer
	err := run(nil, func(string) string { t.Fatal("offline mode accessed credentials"); return "" }, &out)
	if err != nil || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "M0") {
		t.Fatal("offline card generation failed")
	}
	for _, args := range [][]string{{"--send-test"}, {"--connect"}, {"unexpected"}} {
		if run(args, func(string) string { return "" }, io.Discard) == nil {
			t.Fatal("invalid CLI configuration accepted")
		}
	}
	for _, timeout := range []time.Duration{0, 9 * time.Second, 16 * time.Minute} {
		if validConfig("app", "secret", "tenant", "user", timeout, true) == nil {
			t.Fatal("unbounded test duration accepted")
		}
	}
	if validConfig("app", "secret", "", "", time.Minute, false) != nil {
		t.Fatal("connection-only probe should not require recipient identifiers")
	}
	if validConfig("app", "secret", "", "", time.Minute, true) == nil {
		t.Fatal("sending without a scoped recipient must be rejected")
	}
}

func TestManagedModeUsesStdinAndReturnsSafeJSONErrors(t *testing.T) {
	for _, tc := range []struct {
		input string
		args  []string
	}{
		{`{"appId":"cli_test","appSecret":"never-echo-this"}`, []string{"--managed", "--connect", "--send-test"}},
		{`{"appId":"cli_test","appSecret":"never-echo-this"}`, []string{"--managed", "--connect", "--timeout", "1s"}},
		{`{"appId":"cli_test","appSecret":"never-echo-this","unexpected":true}`, []string{"--managed", "--connect"}},
		{`invalid private input`, []string{"--managed", "--connect"}},
	} {
		var out bytes.Buffer
		err := runWithInput(tc.args, func(string) string { t.Fatal("managed mode accessed parent environment"); return "" }, &out, strings.NewReader(tc.input))
		if err == nil || strings.Contains(out.String(), "never-echo-this") || strings.Contains(out.String(), "private input") {
			t.Fatal("invalid managed configuration accepted or leaked")
		}
		var event map[string]string
		if json.Unmarshal(out.Bytes(), &event) != nil || event["status"] != "failed" {
			t.Fatal("missing structured safe error status")
		}
	}
}
