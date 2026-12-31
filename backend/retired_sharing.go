package main

import (
	"database/sql"
	"net/http"
	"net/url"
	"strings"
)

// Defense for legacy handler callers. Production no longer starts a public
// listener; even a historical token must never grant access to an image.
func (a *App) public() http.Handler {
	return guarded(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fail(http.StatusGone, "套餐分享链接已停用，请联系工作室获取套餐图片或飞书文档")
	})
}

// Keep legacy rows for backup compatibility, but revoke them and remove the
// retired address in the same startup transaction. Reopening is idempotent.
func retirePackageSharing(tx *sql.Tx) error {
	result, err := tx.Exec(`UPDATE shares SET payload=json_set(payload,'$.revoked',json('true')) WHERE coalesce(json_extract(payload,'$.revoked'),0)<>1`)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE studio_meta SET settings=json_remove(settings,'$.publicBaseUrl'),revision=revision+1 WHERE id=1 AND (? > 0 OR json_type(settings,'$.publicBaseUrl') IS NOT NULL)`, count)
	return err
}

// External document links are opened/copied by the user, never fetched by NAS.
func feishuDocumentURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		fail(400, "请填写 HTTPS 飞书文档链接")
	}
	host := strings.ToLower(u.Hostname())
	if host != "feishu.cn" && !strings.HasSuffix(host, ".feishu.cn") {
		fail(400, "请填写 feishu.cn 域名下的飞书文档链接")
	}
	if !match(`^/(docx|docs|wiki|sheets|base|mindnotes)/[^/]+`, u.Path) {
		fail(400, "请粘贴飞书文档、知识库或表格的完整分享链接")
	}
	return u.String()
}
