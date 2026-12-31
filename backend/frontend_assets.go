package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// This module owns the browser resource allowlist and response types. Keep
// this explicit: map-picker.html belongs to its authenticated map endpoint,
// and new files in WWW must never automatically become public resources.
func (a *App) serveFrontendAsset(w http.ResponseWriter, route string) {
	var file string
	switch route {
	case "/":
		file = "index.html"
	case "/api-client.js", "/app.js", "/auth.js", "/booking-tags.js",
		"/booking-view.js", "/conflicts.js", "/contracts.js", "/control-pickers.js",
		"/costs.js", "/daily-income.js", "/dialog-session.js", "/editing.js", "/editor-session.js",
		"/features.js", "/feishu-app.js", "/feishu-help.js", "/feishu-settings.js", "/feishu-usage.js",
		"/fnos-authorization.js", "/fnos-sdk.js", "/gallery.js",
		"/gallery-callback.html", "/gallery-callback.js", "/ledger.js", "/lunar.js",
		"/map-errors.js", "/map-picker.js", "/map-worker.js", "/maps.js",
		"/mobile.css", "/mobile.js", "/notification-jobs.js", "/payment-methods.js",
		"/people.js", "/poster.js", "/preparation.js", "/responsive.css",
		"/settings.css", "/settings-page.js", "/shoot-card.js", "/staff.js",
		"/staff-integrations.js", "/style.css", "/team.js", "/ui-tokens.css",
		"/ui.css", "/ui.js", "/weather.js", "/workflow.css", "/workflow.js":
		file = strings.TrimPrefix(route, "/")
	default:
		fail(404, "路径不存在")
	}
	serveAsset(w, filepath.Join(a.WWW, file))
}

func serveAsset(w http.ResponseWriter, file string) {
	data, err := os.ReadFile(file)
	must(err)
	kind := "text/html; charset=utf-8"
	switch filepath.Ext(file) {
	case ".js":
		kind = "text/javascript; charset=utf-8"
	case ".css":
		kind = "text/css; charset=utf-8"
	}
	w.Header().Set("Content-Type", kind)
	w.WriteHeader(200)
	_, _ = w.Write(data)
}
