package main

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// This module owns the browser resource allowlist and response types. Keep
// this explicit: map-picker.html belongs to its authenticated map endpoint,
// and new files in WWW must never automatically become public resources.
func (a *App) serveFrontendAsset(w http.ResponseWriter, r *http.Request, route string) {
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
	a.serveAsset(w, r, filepath.Join(a.WWW, file))
}

// Only fixed, shipped frontend resources enter this bounded cache. It never
// holds business responses, user images, tokens or authorization decisions.
type frontendAssetCache struct {
	mu      sync.Mutex
	entries map[string]frontendAssetEncoding
	bytes   int
}
type frontendAssetEncoding struct {
	size     int64
	modified time.Time
	gzip     []byte
}

func acceptsFrontendGzip(header string) bool {
	explicit, wildcard := -1.0, 0.0
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		coding := strings.ToLower(strings.TrimSpace(fields[0]))
		if coding != "gzip" && coding != "*" {
			continue
		}
		quality := 1.0
		for _, parameter := range fields[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if strings.EqualFold(strings.TrimSpace(key), "q") {
				parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if !ok || err != nil || !(parsed >= 0 && parsed <= 1) {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		if coding == "gzip" {
			explicit = quality
		} else {
			wildcard = quality
		}
	}
	if explicit >= 0 {
		return explicit > 0
	}
	return wildcard > 0
}

func (cache *frontendAssetCache) compressed(file string) []byte {
	info, err := os.Stat(file)
	must(err)
	// Large/unexpected resources retain the uncached path. Known frontend
	// resources currently total less than 1 MiB uncompressed.
	if info.Size() < 512 || info.Size() > 2*1024*1024 {
		return nil
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if entry, ok := cache.entries[file]; ok && entry.size == info.Size() && entry.modified.Equal(info.ModTime()) {
		return entry.gzip
	}
	data, err := os.ReadFile(file)
	must(err)
	var output bytes.Buffer
	writer, err := gzip.NewWriterLevel(&output, gzip.BestSpeed)
	must(err)
	_, err = writer.Write(data)
	must(err)
	must(writer.Close())
	encoded := output.Bytes()
	if len(encoded) >= len(data) {
		return nil
	}
	if cache.entries == nil || len(cache.entries) >= 64 || cache.bytes+len(encoded) > 4*1024*1024 {
		cache.entries = make(map[string]frontendAssetEncoding)
		cache.bytes = 0
	}
	if prior, ok := cache.entries[file]; ok {
		cache.bytes -= len(prior.gzip)
	}
	cache.entries[file] = frontendAssetEncoding{info.Size(), info.ModTime(), encoded}
	cache.bytes += len(encoded)
	return encoded
}

func (a *App) serveAsset(w http.ResponseWriter, r *http.Request, file string) {
	w.Header().Add("Vary", "Accept-Encoding")
	var data []byte
	if acceptsFrontendGzip(strings.Join(r.Header.Values("Accept-Encoding"), ",")) {
		data = a.Assets.compressed(file)
	}
	if data != nil {
		w.Header().Set("Content-Encoding", "gzip")
	} else {
		data, err := os.ReadFile(file)
		must(err)
		serveFrontendBytes(w, file, data)
		return
	}
	serveFrontendBytes(w, file, data)
}

func serveFrontendBytes(w http.ResponseWriter, file string, data []byte) {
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
