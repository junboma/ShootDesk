package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGalleryPreviewBudgetRejectsBeforeDecode(t *testing.T) {
	t.Setenv("LUMOTIONFLOW_PREVIEW_MEMORY_MB", "64")
	a, _, _, root := galleryFixture(t)
	f, err := os.Create(filepath.Join(root, "oversized.jpg"))
	must(err)
	defer f.Close()
	must(jpeg.Encode(f, image.NewGray(image.Rect(0, 0, 2200, 2200)), nil))
	info, err := f.Stat()
	must(err)
	_, _, err = a.previewImage(context.Background(), f, f.Name(), info, nil, "preview")
	if err == nil || !strings.Contains(err.Error(), "内存预算") {
		t.Fatalf("expected budget rejection, got %v", err)
	}
	t.Setenv("LUMOTIONFLOW_PREVIEW_MEMORY_MB", "invalid")
	eq(t, galleryPreviewPixelLimit(), int64(512*1024*1024/16))
	t.Setenv("LUMOTIONFLOW_PREVIEW_MEMORY_MB", "2048")
	eq(t, galleryPreviewPixelLimit(), int64(100_000_000))
}

func TestGalleryPreviewUsesBoundedImages(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	source := image.NewRGBA(image.Rect(0, 0, 2400, 1600))
	for y := 0; y < 1600; y++ {
		for x := 0; x < 2400; x++ {
			source.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x * y), 255})
		}
	}
	f, e := os.Create(filepath.Join(root, "large.jpg"))
	if e != nil {
		t.Fatal(e)
	}
	jpeg.Encode(f, source, &jpeg.Options{Quality: 92})
	f.Close()
	for _, test := range []struct {
		view  string
		limit int
	}{{"thumb", 1600}, {"preview", 2560}} {
		t.Run(test.view, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", "/?file=large.jpg&view="+test.view, nil)
			serveGalleryEventually(t, a, st, u, w, r)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			cfg, _, e := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
			if e != nil {
				t.Fatal(e)
			}
			if cfg.Width > test.limit || cfg.Height > test.limit {
				t.Fatalf("%s transferred full-resolution image: %dx%d, expected <=%d; bytes=%d", test.view, cfg.Width, cfg.Height, test.limit, w.Body.Len())
			}
			if max(cfg.Width, cfg.Height) != min(2400, test.limit) {
				t.Fatalf("%s too small for a clear compressed preview: %dx%d", test.view, cfg.Width, cfg.Height)
			}
		})
	}
}

func TestPreviewQualityUpgradeInvalidatesOldCache(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "photo-*.jpg")
	must(err)
	defer file.Close()
	must(jpeg.Encode(file, image.NewGray(image.Rect(0, 0, 800, 600)), nil))
	info, err := file.Stat()
	must(err)
	head := []byte("fixture-header")
	legacyIdentity := fmt.Sprintf("gallery-v2\x00%s\x00%d\x00%d\x00%x", file.Name(), info.Size(), info.ModTime().UnixNano(), sha256.Sum256(head))
	legacyKey := fmt.Sprintf("%x", sha256.Sum256([]byte(legacyIdentity)))
	if mediaCacheKey(file.Name(), info, head) == legacyKey {
		t.Fatal("upgrade would continue using the old low-resolution cache")
	}
	videoPath := filepath.Join(filepath.Dir(file.Name()), "video.mp4")
	videoIdentity := fmt.Sprintf("gallery-v2\x00%s\x00%d\x00%d\x00%x", videoPath, info.Size(), info.ModTime().UnixNano(), sha256.Sum256(head))
	if mediaCacheKey(videoPath, info, head) != fmt.Sprintf("%x", sha256.Sum256([]byte(videoIdentity))) {
		t.Fatal("image quality update unnecessarily invalidated video previews")
	}
}

func TestGalleryPreviewCacheInvalidatesAndChecksACL(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	filename := filepath.Join(root, "source.jpg")
	write := func(c color.Color) {
		f, e := os.Create(filename)
		if e != nil {
			t.Fatal(e)
		}
		img := image.NewRGBA(image.Rect(0, 0, 800, 600))
		for y := 0; y < 600; y++ {
			for x := 0; x < 800; x++ {
				img.Set(x, y, c)
			}
		}
		if e = jpeg.Encode(f, img, nil); e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
	write(color.RGBA{240, 20, 10, 255})
	original, _ := os.ReadFile(filename)
	sourceHash := sha256.Sum256(original)
	get := func(tag string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/?file=source.jpg&view=thumb", nil)
		if tag != "" {
			r.Header.Set("If-None-Match", tag)
		}
		serveGalleryEventually(t, a, st, u, w, r)
		return w
	}
	first := get("")
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	tag := first.Header().Get("ETag")
	if tag == "" || first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatal("missing private validation headers")
	}
	again := get(tag)
	if again.Code != 304 {
		t.Fatalf("cached request status %d", again.Code)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.Preview.jobs.mu.Lock()
		busy := len(a.Preview.jobs.pending) > 0
		a.Preview.jobs.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not finish both variants")
		}
		time.Sleep(time.Millisecond)
	}
	files, _ := os.ReadDir(filepath.Join(filepath.Dir(a.Images.dir), "gallery-cache"))
	if len(files) != 2 {
		t.Fatal("one decode should create both variants", len(files))
	}
	after, _ := os.ReadFile(filename)
	if sourceHash != sha256.Sum256(after) {
		t.Fatal("preview changed source")
	}
	write(color.RGBA{10, 20, 240, 255})
	stamp := time.Now().Add(time.Second)
	os.Chtimes(filename, stamp, stamp)
	changed := get(tag)
	if changed.Code != 200 || changed.Header().Get("ETag") == tag || bytes.Equal(first.Body.Bytes(), changed.Body.Bytes()) {
		t.Fatal("stale preview after source replacement")
	}
	a.DevUser = ""
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, path := range arr(data["path"]) {
			rows = append(rows, M{"path": path, "readable": path != filename})
		}
		return rows
	}
	denied := get(changed.Header().Get("ETag"))
	if denied.Code != 403 {
		t.Fatal("cached preview bypassed revoked user ACL", denied.Code)
	}
}
func TestGalleryPreviewRejectsUnselectedAndInvalidImages(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	os.WriteFile(filepath.Join(root, "bad.png"), []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600)
	get := func(query string) int {
		w := httptest.NewRecorder()
		serveGalleryEventually(t, a, st, u, w, httptest.NewRequest("GET", "/?"+query, nil))
		return w.Code
	}
	if code := get("file=bad.png&view=thumb"); code != 422 {
		t.Fatal("corrupt image", code)
	}
	st.Media = []M{{"id": "limited", "kind": "folder", "path": root, "purpose": "sample", "files": []any{}}}
	if code := get("media=limited&file=bad.png&view=thumb"); code != 403 {
		t.Fatal("selection bypass", code)
	}
}
func TestGalleryPreviewOrientation(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	source.Set(0, 0, color.RGBA{255, 0, 0, 255})
	source.Set(1, 0, color.RGBA{0, 0, 255, 255})
	rotated := resizeGalleryImage(source, 480, 6)
	if rotated.Bounds().Dx() != 1 || rotated.Bounds().Dy() != 2 {
		t.Fatal("portrait orientation lost")
	}
	r, _, _, _ := rotated.At(0, 0).RGBA()
	_, _, b, _ := rotated.At(0, 1).RGBA()
	if r != 65535 || b != 65535 {
		t.Fatal("incorrect orientation")
	}
}

func TestGalleryAlbumCover(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	os.Mkdir(filepath.Join(root, "nested"), 0700)
	f, err := os.Create(filepath.Join(root, "nested", "photo#.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 800, 600)), nil)
	f.Close()
	st.Media = []M{{"id": "album", "kind": "folder", "purpose": "sample", "path": root, "files": []any{"missing.jpg", "nested/photo#.jpg"}}}
	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/?media=album&cover=1", nil)
		serveGalleryEventually(t, a, st, u, w, r)
		return w
	}
	w := get()
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil || cfg.Width != 800 || cfg.Height != 600 {
		t.Fatal(cfg, err)
	}
	st.Media[0]["files"] = []any{}
	if w = get(); w.Code != 404 {
		t.Fatal("empty selection exposed a cover", w.Code)
	}
	delete(st.Media[0], "files")
	if w = get(); w.Code != 200 {
		t.Fatal("folder cover", w.Code, w.Body.String())
	}
	st.Media[0]["files"] = []any{"../outside.jpg"}
	if w = get(); w.Code != 404 {
		t.Fatal("escaped selection", w.Code)
	}
}

// Existing cache/content assertions now wait for the asynchronous worker.
func serveGalleryEventually(t *testing.T, a *App, st *State, u User, w *httptest.ResponseRecorder, r *http.Request) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		next := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(next, r)
		if next.Code != http.StatusAccepted {
			*w = *next
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("media worker did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
