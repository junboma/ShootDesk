package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type webhookConfig struct {
	Webhook string `json:"webhook"`
	Secret  string `json:"secret"`
}

func readWebhookConfig(row interface{ QueryRow(string, ...any) *sql.Row }, provider string) webhookConfig {
	var raw string
	if row.QueryRow("SELECT value FROM app_integration_secrets WHERE name=?", provider).Scan(&raw) != nil {
		return webhookConfig{}
	}
	var cfg webhookConfig
	if json.Unmarshal([]byte(raw), &cfg) != nil {
		return webhookConfig{}
	}
	return cfg
}
func (a *App) webhookConfig(provider string) webhookConfig {
	return readWebhookConfig(a.Store.db, provider)
}
func webhookConfigTx(tx *sql.Tx, provider string) webhookConfig {
	return readWebhookConfig(tx, provider)
}

func validWebhook(v, provider string) bool {
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || u.RawPath != "" || len(v) > 2000 {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	switch provider {
	case "feishu":
		token := strings.TrimPrefix(u.Path, "/open-apis/bot/v2/hook/")
		return u.Host == "open.feishu.cn" && strings.HasPrefix(u.Path, "/open-apis/bot/v2/hook/") && token != "" && !strings.ContainsAny(token, "/\\") && len(q) == 0
	case "dingtalk":
		return u.Host == "oapi.dingtalk.com" && u.Path == "/robot/send" && len(q) == 1 && len(q["access_token"]) == 1 && q.Get("access_token") != ""
	case "wecom":
		return u.Host == "qyapi.weixin.qq.com" && u.Path == "/cgi-bin/webhook/send" && len(q) == 1 && len(q["key"]) == 1 && q.Get("key") != ""
	}
	return false
}

func validateWebhook(v, provider string) string {
	v = strings.TrimSpace(v)
	if !validWebhook(v, provider) {
		fail(400, "请填写所选服务商的官方机器人 Webhook 地址")
	}
	return v
}

func feishuSignature(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(timestamp+"\n"+secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func notificationReply(provider string, body []byte) error {
	var reply struct {
		Code       *int `json:"code"`
		StatusCode *int `json:"StatusCode"`
		ErrCode    *int `json:"errcode"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return fmt.Errorf("通知机器人响应格式异常")
	}
	code := reply.ErrCode
	if provider == "feishu" {
		code = reply.Code
		if code == nil {
			code = reply.StatusCode
		}
	}
	if code == nil {
		return fmt.Errorf("通知机器人未返回成功状态")
	}
	if *code != 0 {
		return fmt.Errorf("通知机器人拒绝请求（错误码 %d）", *code)
	}
	return nil
}

func (a *App) saveNotificationSecret(u User, tx *sql.Tx, b M, currentProvider string) {
	provider := s(b, "notificationProvider")
	if provider == "" {
		provider = currentProvider
		if provider == "" {
			provider = "feishu"
		}
	}
	if provider != "feishu" && provider != "dingtalk" && provider != "wecom" {
		fail(400, "通知服务商不支持")
	}
	_, webhookOK := b["notificationWebhook"]
	_, secretOK := b["notificationSecret"]
	if !webhookOK {
		_, webhookOK = b["feishuWebhook"]
	}
	if !secretOK {
		_, secretOK = b["feishuSecret"]
	}
	if !webhookOK && !secretOK && !yes(b, "clearNotification") && !yes(b, "clearFeishuWebhook") {
		return
	}
	requireAdmin(u)
	cfg := webhookConfigTx(tx, provider)
	if yes(b, "clearNotification") || yes(b, "clearFeishuWebhook") {
		cfg = webhookConfig{}
	} else {
		if webhookOK {
			key := "notificationWebhook"
			if b[key] == nil {
				key = "feishuWebhook"
			}
			value := textField(b, key, 2000)
			if value != "" {
				cfg.Webhook = validateWebhook(value, provider)
			}
		}
		if secretOK {
			key := "notificationSecret"
			if b[key] == nil {
				key = "feishuSecret"
			}
			value := textField(b, key, 256)
			if value != "" {
				cfg.Secret = value
			}
		}
	}
	if cfg.Webhook == "" {
		if yes(b, "notificationEnabled") {
			fail(400, "启用通知前请先填写 Webhook")
		}
		if _, err := tx.Exec("DELETE FROM app_integration_secrets WHERE name=?", provider); err != nil {
			must(err)
		}
		return
	}
	raw, err := json.Marshal(cfg)
	must(err)
	_, err = tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", provider, string(raw))
	must(err)
}

func (a *App) notificationState(st State, u User) M {
	if u.Role != "admin" {
		return nil
	}
	provider := s(st.Settings, "notificationProvider")
	if provider == "" {
		provider = "feishu"
	}
	var queued, skipped int64
	var configRevision string
	must(a.Store.db.QueryRow("SELECT coalesce((SELECT value FROM app_integration_secrets WHERE name='notification_config_revision'),'initial')").Scan(&configRevision))
	must(a.Store.db.QueryRow("SELECT count(*) FROM app_notification_jobs WHERE status IN ('pending','sending')").Scan(&queued))
	must(a.Store.db.QueryRow("SELECT coalesce((SELECT skipped FROM app_notification_overflow WHERE id=1),0)").Scan(&skipped))
	return M{"provider": provider, "enabled": yes(st.Settings, "notificationEnabled"), "configured": a.webhookConfig(provider).Webhook != "", "configRevision": configRevision, "queued": queued, "skipped": skipped}
}

// Opaque administrator-only concurrency marker, never derived from credentials
// and never included in business backups. Settings, secrets and this marker
// commit together, so unrelated business edits need not discard secret drafts.
func advanceNotificationConfigRevision(tx *sql.Tx, payload M, restored bool) {
	changed := restored
	for _, key := range []string{"notificationProvider", "notificationEnabled", "notificationWebhook", "notificationSecret", "clearNotification", "feishuWebhook", "feishuSecret", "clearFeishuWebhook"} {
		if _, ok := payload[key]; ok {
			changed = true
		}
	}
	if changed {
		_, err := tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('notification_config_revision',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", randomID(16))
		must(err)
	}
}

func (a *App) sendNotification(text, provider string) error {
	return a.sendNotificationContext(context.Background(), text, provider)
}
func (a *App) sendNotificationContext(ctx context.Context, text, provider string) error {
	if provider == "" {
		provider = "feishu"
	}
	return a.sendNotificationConfig(ctx, text, provider, a.webhookConfig(provider))
}
func (a *App) sendNotificationConfig(ctx context.Context, text, provider string, cfg webhookConfig) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if provider == "" {
		provider = "feishu"
	}
	if cfg.Webhook == "" {
		return fmt.Errorf("机器人尚未配置")
	}
	if !validWebhook(cfg.Webhook, provider) {
		return fmt.Errorf("机器人地址无效，请重新配置官方 Webhook")
	}
	payload := M{}
	if provider == "feishu" {
		payload = M{"msg_type": "text", "content": M{"text": text}}
		if cfg.Secret != "" {
			ts := fmt.Sprint(time.Now().Unix())
			payload["timestamp"] = ts
			payload["sign"] = feishuSignature(ts, cfg.Secret)
		}
	} else if provider == "dingtalk" {
		if cfg.Secret != "" {
			ts := time.Now().UnixMilli()
			mac := hmac.New(sha256.New, []byte(cfg.Secret))
			_, _ = mac.Write([]byte(fmt.Sprint(ts) + "\n" + cfg.Secret))
			u, err := url.Parse(cfg.Webhook)
			if err != nil {
				return fmt.Errorf("钉钉 Webhook 无效")
			}
			q := u.Query()
			q.Set("timestamp", fmt.Sprint(ts))
			q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			u.RawQuery = q.Encode()
			cfg.Webhook = u.String()
		}
		payload = M{"msgtype": "text", "text": M{"content": text}}
	} else if provider == "wecom" {
		payload = M{"msgtype": "text", "text": M{"content": text}}
	} else {
		return fmt.Errorf("通知服务商不支持")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("通知内容编码失败")
	}
	if provider == "feishu" {
		if len(body) > 20*1024 {
			return fmt.Errorf("飞书通知内容超过 20 KB，请缩短内容")
		}
		if err := a.NotifyLimits.admit(time.Now()); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Webhook, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("创建通知请求失败")
	}
	req.Header.Set("Content-Type", "application/json")
	client := a.NotifyHTTP
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接通知机器人")
	}
	defer res.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(res.Body, 64*1024+1))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("通知机器人返回 HTTP %d", res.StatusCode)
	}
	if err != nil || len(responseBody) > 64*1024 {
		return fmt.Errorf("读取通知机器人响应失败")
	}
	return notificationReply(provider, responseBody)
}
func (a *App) sendFeishu(text string) error { return a.sendNotification(text, "feishu") }

func notificationMessage(after State, route, method, resultID string) string {
	parts := strings.Split(strings.TrimPrefix(route, "/api/"), "/")
	if len(parts) == 0 {
		return ""
	}
	var text string
	if parts[0] == "bookings" && (method == "POST" || method == "PATCH") {
		id := resultID
		if id == "" && len(parts) > 1 {
			id = parts[1]
		}
		if b := find(after.Bookings, id); b != nil {
			action := "修改预约"
			if method == "POST" {
				action = "新建预约"
			}
			status := map[string]string{"pending": "待人员确认", "confirmed": "已确认", "completed": "已拍摄", "cancelled": "已取消"}[s(b, "status")]
			if status == "" {
				status = "待确认"
			}
			text = fmt.Sprintf("【拍摄档期】%s\n拍摄：%s\n时间：%s 至 %s（北京时间）\n地点：%s\n摄影师：%s\n状态：%s", action, s(b, "title"), formatNotificationTime(s(b, "start")), formatNotificationTime(s(b, "end")), notificationLocation(b), memberName(after, s(b, "photographerId")), status)
		}
	}
	if parts[0] == "payments" && method == "POST" {
		if p := find(after.Payments, resultID); p != nil {
			label := map[string]string{"receipt": "收款", "refund": "退款"}[s(p, "type")]
			text = fmt.Sprintf("【拍摄档期】登记%s\n预约：%s\n金额：¥%.2f\n日期：%s", label, paymentBookingTitle(after, s(p, "bookingId")), float64(n(p, "amountCents"))/100, s(p, "date"))
		}
	}
	return text
}

func formatNotificationTime(value string) string {
	if len(value) >= 16 {
		return strings.Replace(value[:16], "T", " ", 1)
	}
	return value
}
func notificationLocation(b M) string {
	if s(b, "location") != "" {
		return s(b, "location")
	}
	return "未填写"
}

func memberName(st State, id string) string {
	if m := find(st.Members, id); m != nil {
		return s(m, "name")
	}
	return "未设置"
}
func paymentBookingTitle(st State, id string) string {
	if b := find(st.Bookings, id); b != nil {
		return s(b, "title")
	}
	return "未知预约"
}
