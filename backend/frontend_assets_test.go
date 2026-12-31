package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Exercise the HTTP adapter, not an independent copy of the asset list. A new
// browser import must be reachable through the same allowlist shipped on NAS.
func TestFrontendDependencyClosure(t *testing.T) {
	www := filepath.Join("..", "package", "app", "www")
	handler := (&App{WWW: www}).private()
	refs := regexp.MustCompile(`(?:from\s*|import\s*\(?\s*|(?:src|href)\s*=\s*)["'](?:\./|/app/lumotionflow/)([a-z0-9.-]+\.(?:js|css))["']`)
	queue := []string{"/", "/gallery-callback.html", "/map-picker.js", "/map-worker.js"}
	seen := map[string]bool{}
	for len(queue) > 0 {
		route := queue[0]
		queue = queue[1:]
		if seen[route] {
			continue
		}
		seen[route] = true
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+route, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("browser dependency %s returned %d: %s", route, w.Code, w.Body.String())
		}
		kind := "text/html"
		if strings.HasSuffix(route, ".js") {
			kind = "text/javascript"
		} else if strings.HasSuffix(route, ".css") {
			kind = "text/css"
		}
		if !strings.HasPrefix(w.Header().Get("Content-Type"), kind) {
			t.Fatalf("%s has incorrect content type", route)
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s lost private response headers", route)
		}
		for _, ref := range refs.FindAllStringSubmatch(w.Body.String(), -1) {
			queue = append(queue, "/"+ref[1])
		}
	}
	// The authenticated picker document has its own endpoint/CSP and must not
	// become a public asset when adding or reorganizing browser modules.
	for _, route := range []string{"/map-picker.html", "/manifest", "/../manifest", "/.local/config.json", "/settings-page.js.bak", "/unknown.js", "/feishu-diagnostics.js"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+route, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("unlisted resource %s returned %d", route, w.Code)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, prefix+"/app.js", nil))
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("unexpected method %s returned %d", method, w.Code)
		}
	}
}

func BenchmarkFrontendAssetRequest(b *testing.B) {
	www := b.TempDir()
	if err := os.WriteFile(filepath.Join(www, "ui.js"), []byte("export const ready=true;"), 0600); err != nil {
		b.Fatal(err)
	}
	handler := (&App{WWW: www}).private()
	req := httptest.NewRequest(http.MethodGet, prefix+"/ui.js", nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatal(w.Code)
		}
	}
}
