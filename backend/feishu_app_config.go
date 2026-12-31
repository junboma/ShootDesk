package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strings"
)

// Kept outside business settings so credentials never enter state or backups.
type feishuAppConfig struct {
	DetailBaseURL string `json:"detailBaseUrl,omitempty"`
	AppID         string `json:"appId"`
	AppSecret     string `json:"appSecret"`
	TenantKey     string `json:"tenantKey"`
}

func readFeishuAppConfig(db interface{ QueryRow(string, ...any) *sql.Row }) feishuAppConfig {
	cfg, _ := readFeishuAppConfigSnapshot(db)
	return cfg
}

func readFeishuAppConfigSnapshot(db interface{ QueryRow(string, ...any) *sql.Row }) (feishuAppConfig, string) {
	var raw, revision string
	// One statement gives the flags and their opaque revision the same snapshot.
	err := db.QueryRow("SELECT coalesce((SELECT value FROM app_integration_secrets WHERE name='feishu_app'),'{}'), coalesce((SELECT value FROM app_integration_secrets WHERE name='feishu_app_revision'),'initial')").Scan(&raw, &revision)
	must(err)
	var cfg feishuAppConfig
	must(json.Unmarshal([]byte(raw), &cfg))
	return cfg, revision
}

func advanceFeishuAppConfigRevision(tx *sql.Tx) {
	_, err := tx.Exec("UPDATE app_staff_jobs SET status='cancelled',error='应用配置变化，旧投递已取消' WHERE status IN ('pending','sending','failed')")
	must(err)
	_, err = tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu_app_revision',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", randomID(16))
	must(err)
}

func saveFeishuAppConfig(u User, tx *sql.Tx, payload M) {
	raw, supplied := payload["feishuAppConfig"]
	if !supplied {
		return
	}
	requireAdmin(u)
	b, ok := raw.(map[string]any)
	if !ok {
		fail(400, "飞书应用配置格式不正确")
	}
	input := M(b)
	for key := range input {
		if !containsStrings([]string{"appId", "appSecret", "tenantKey", "detailBaseUrl", "clear"}, key) {
			fail(400, "飞书应用配置包含不支持的字段")
		}
	}
	if value, exists := input["clear"]; exists {
		if _, valid := value.(bool); !valid {
			fail(400, "清除飞书配置选项格式不正确")
		}
	}
	if yes(input, "clear") {
		staffReset(tx)
		_, err := tx.Exec("DELETE FROM app_integration_secrets WHERE name='feishu_app'")
		must(err)
		advanceFeishuAppConfigRevision(tx)
		return
	}
	cfg := readFeishuAppConfig(tx)
	before := cfg
	if _, ok := input["detailBaseUrl"]; ok {
		cfg.DetailBaseURL = strings.TrimRight(textField(input, "detailBaseUrl", 1000), "/")
		safeURL(cfg.DetailBaseURL, true)
		if cfg.DetailBaseURL != "" {
			parsed, err := url.Parse(cfg.DetailBaseURL)
			must(err)
			if strings.Contains(cfg.DetailBaseURL, "#") || (parsed.Path != "" && parsed.Path != prefix) {
				fail(400, "NAS访问地址只填协议、域名和端口；不要包含其他网页路径")
			}
			parsed.Path, parsed.RawPath = "", ""
			cfg.DetailBaseURL = parsed.String()
		}
	}
	previousID := cfg.AppID
	previousTenant := cfg.TenantKey
	secretChanged := false
	for _, field := range []struct {
		key string
		dst *string
		max int
	}{{"appId", &cfg.AppID, 128}, {"appSecret", &cfg.AppSecret, 256}, {"tenantKey", &cfg.TenantKey, 128}} {
		value, exists := input[field.key]
		if !exists {
			continue
		}
		str, valid := value.(string)
		if !valid {
			fail(400, "飞书配置字段必须为文本")
		}
		str = strings.TrimSpace(str)
		if str == "" {
			continue // Empty fields preserve existing values, including the write-only secret.
		}
		if len(str) > field.max || strings.ContainsAny(str, " \t\r\n") {
			fail(400, "飞书配置字段长度或格式不正确")
		}
		*field.dst = str
		if field.key == "appSecret" {
			secretChanged = true
		}
	}
	if cfg.AppID == "" || cfg.AppSecret == "" {
		fail(400, "请填写企业自建应用 App ID 和 App Secret")
	}
	if previousID != "" && previousID != cfg.AppID {
		staffReset(tx)
		if !secretChanged {
			fail(400, "更换 App ID 时请同时填写新应用的 App Secret")
		}
		// Explicitly supplied enterprise scope can stay the same across apps.
		// Missing scope must not be silently carried over to an unrelated app.
		cfg.TenantKey = strings.TrimSpace(s(input, "tenantKey"))
	}
	if previousTenant != "" && previousTenant != cfg.TenantKey {
		staffReset(tx)
	}
	if cfg == before {
		return // An unchanged save must not write credentials or restart a live connection.
	}
	_, err := tx.Exec("INSERT INTO app_integration_secrets(name,value) VALUES('feishu_app',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", jsonText(cfg))
	must(err)
	advanceFeishuAppConfigRevision(tx)
}

func (a *App) feishuAppState(u User) M {
	if u.Role != "admin" {
		return nil
	}
	cfg, configRevision := readFeishuAppConfigSnapshot(a.Store.db)
	return M{"detailBaseUrl": cfg.DetailBaseURL, "appId": cfg.AppID, "tenantKey": cfg.TenantKey, "configRevision": configRevision, "configured": cfg.AppID != "" && cfg.AppSecret != "", "appIdConfigured": cfg.AppID != "", "appSecretConfigured": cfg.AppSecret != "", "tenantKeyConfigured": cfg.TenantKey != ""}
}
