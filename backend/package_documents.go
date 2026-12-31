package main

import (
	"net/url"
	"strings"
)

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
