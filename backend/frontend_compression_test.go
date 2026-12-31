package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFrontendCompressionNegotiationAndContent(t *testing.T) {
	app := &App{WWW: filepath.Join("..", "package", "app", "www")}
	original, err := os.ReadFile(filepath.Join(app.WWW, "app.js"))
	must(err)
	for _, tc := range []struct {
		header     string
		compressed bool
	}{
		{"", false}, {"gzip", true}, {"br, GZip; q=0.5", true}, {"gzip;q=0, *;q=1", false},
		{"*;q=0.5", true}, {"gzip;q=bogus", false}, {"gzip;q=NaN", false}, {"gzip;q=2", false}, {"br", false},
	} {
		t.Run(tc.header, func(t *testing.T) {
			r := httptest.NewRequest("GET", prefix+"/app.js", nil)
			r.Header.Set("Accept-Encoding", tc.header)
			w := httptest.NewRecorder()
			app.private().ServeHTTP(w, r)
			eq(t, w.Code, 200)
			eq(t, w.Header().Get("Vary"), "Accept-Encoding")
			eq(t, w.Header().Get("Cache-Control"), "no-store")
			eq(t, w.Header().Get("Content-Type"), "text/javascript; charset=utf-8")
			data := w.Body.Bytes()
			if tc.compressed {
				eq(t, w.Header().Get("Content-Encoding"), "gzip")
				reader, err := gzip.NewReader(bytes.NewReader(data))
				must(err)
				decoded, err := io.ReadAll(reader)
				must(err)
				must(reader.Close())
				if !bytes.Equal(decoded, original) || len(data) >= len(original) {
					t.Fatal("compressed resource changed or grew")
				}
			} else {
				eq(t, w.Header().Get("Content-Encoding"), "")
				if !bytes.Equal(data, original) {
					t.Fatal("identity response changed")
				}
			}
		})
	}
	for _, route := range []string{"/unknown.js", "/map-picker.html", "/../manifest"} {
		r := httptest.NewRequest("GET", prefix+route, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		app.private().ServeHTTP(w, r)
		eq(t, w.Code, 404)
		eq(t, w.Header().Get("Content-Encoding"), "")
	}
}

func TestFrontendCompressionCacheRefreshAndBounds(t *testing.T) {
	dir := t.TempDir()
	cache := &frontendAssetCache{}
	file := filepath.Join(dir, "asset.js")
	write := func(data string, stamp time.Time) {
		must(os.WriteFile(file, []byte(data), 0600))
		must(os.Chtimes(file, stamp, stamp))
	}
	write(strings.Repeat("const a=1;", 200), time.Now().Add(-time.Hour))
	first := append([]byte{}, cache.compressed(file)...)
	write(strings.Repeat("const a=2;", 200), time.Now())
	second := cache.compressed(file)
	if bytes.Equal(first, second) {
		t.Fatal("same-size changed resource used old cache")
	}
	var tasks sync.WaitGroup
	for range 8 {
		tasks.Go(func() {
			for range 10 {
				if len(cache.compressed(file)) == 0 {
					t.Error("missing concurrent response")
				}
			}
		})
	}
	tasks.Wait()
	for i := 0; i < 80; i++ {
		name := filepath.Join(dir, fmt.Sprint(i, ".js"))
		must(os.WriteFile(name, []byte(strings.Repeat("export const x=1;", 100)), 0600))
		cache.compressed(name)
	}
	if len(cache.entries) > 64 || cache.bytes > 4*1024*1024 {
		t.Fatal("resource cache is unbounded")
	}
	must(os.WriteFile(file, []byte("small"), 0600))
	eq(t, len(cache.compressed(file)), 0)
}

func TestFrontendGzipOverHTTP(t *testing.T) {
	app := &App{WWW: filepath.Join("..", "package", "app", "www")}
	server := httptest.NewServer(app.private())
	defer server.Close()
	response, err := server.Client().Get(server.URL + prefix + "/style.css")
	must(err)
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	must(err)
	original, err := os.ReadFile(filepath.Join(app.WWW, "style.css"))
	must(err)
	if !response.Uncompressed || !bytes.Equal(data, original) {
		t.Fatal("HTTP client could not transparently decode resource")
	}
}

func BenchmarkFrontendCompressionWarm(b *testing.B) {
	for _, encoding := range []string{"identity", "gzip"} {
		b.Run(encoding, func(b *testing.B) {
			a := &App{WWW: filepath.Join("..", "package", "app", "www")}
			handler := a.private()
			r := httptest.NewRequest("GET", prefix+"/app.js", nil)
			r.Header.Set("Accept-Encoding", encoding)
			handler.ServeHTTP(httptest.NewRecorder(), r)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != 200 {
					b.Fatal(w.Code)
				}
				b.ReportMetric(float64(w.Body.Len()), "wire-B/op")
			}
		})
	}
}
