package main

import (
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMediaQueueBoundsDeduplicatesAndClosesDescriptors(t *testing.T) {
	var q mediaQueue
	t.Cleanup(q.close)
	var released, ran atomic.Int32
	release := func() { released.Add(1) }
	started := make(chan struct{})
	q.enqueue("running", func(ctx context.Context) error { ran.Add(1); close(started); <-ctx.Done(); return ctx.Err() }, release)
	<-started
	for i := 0; i < 32; i++ {
		if q.enqueue(fmt.Sprint(i), func(context.Context) error { ran.Add(1); return nil }, release) != "processing" {
			t.Fatal("queue filled early")
		}
	}
	if q.enqueue("running", nil, release) != "processing" {
		t.Fatal("duplicate should reuse running job")
	}
	if q.enqueue("overflow", nil, release) != "full" {
		t.Fatal("unbounded queue")
	}
	q.close()
	if released.Load() != 35 || ran.Load() != 1 {
		t.Fatalf("released=%d ran=%d", released.Load(), ran.Load())
	}
	if q.enqueue("closed", nil, release) != "full" || released.Load() != 36 {
		t.Fatal("closed queue retained a descriptor")
	}
}

func TestMediaCacheMissReturnsWhileWorkerBusy(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	// The file passes signature validation; decode is deliberately queued behind a busy job.
	os.WriteFile(filepath.Join(root, "queued.png"), []byte("\x89PNG\r\n\x1a\n"), 0600)
	started := make(chan struct{})
	a.Preview.jobs.enqueue("busy", func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }, func() {})
	<-started
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?file=queued.png&view=thumb", nil))
	if w.Code != 202 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Retry-After") == "" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body.String())
	}
}

func TestLongVideoDoesNotBlockImageThumbnail(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	started := make(chan struct{})
	a.Preview.videoJobs.enqueue("long-video", func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }, func() {})
	<-started
	f, err := os.Create(filepath.Join(root, "photo.jpg"))
	must(err)
	must(jpeg.Encode(f, image.NewGray(image.Rect(0, 0, 100, 100)), nil))
	must(f.Close())
	w := httptest.NewRecorder()
	serveGalleryEventually(t, a, st, u, w, httptest.NewRequest("GET", "/?file=photo.jpg&view=thumb", nil))
	if w.Code != 200 {
		t.Fatal("video worker blocked image processing", w.Code, w.Body.String())
	}
}

func TestGalleryMediaHEADThroughAuthenticatedRouter(t *testing.T) {
	f := newFixture(t)
	f.app.DevUser = "admin"
	root := t.TempDir()
	file, err := os.Create(filepath.Join(root, "photo.jpg"))
	must(err)
	must(jpeg.Encode(file, image.NewGray(image.Rect(0, 0, 100, 100)), nil))
	must(file.Close())
	st := f.snapshot()
	_, err = f.store.change(fmt.Sprint(st.Revision), func(next *State) { next.Settings["galleryRoot"] = root })
	must(err)
	endpoint := "gallery?file=photo.jpg&view=thumb"
	deadline := time.Now().Add(5 * time.Second)
	for {
		response := f.req("admin", endpoint, "HEAD", nil, map[string]string{"If-Match": ""})
		if len(response.raw) != 0 {
			t.Fatal("HEAD returned a body")
		}
		if response.code == 200 {
			break
		}
		if response.code != 202 || time.Now().After(deadline) {
			t.Fatal("HEAD must reach the media queue through the real router", response.code)
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.status(f.req("admin", endpoint, "GET", nil, map[string]string{"If-Match": ""}), 200)
	f.status(f.req("", endpoint, "HEAD", nil, nil), 401)
	f.status(f.req("admin", "state", "HEAD", nil, nil), 405)
}

func TestGalleryVideoRangeAndSelectionsWithoutFFmpeg(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	t.Setenv("LUMOTIONFLOW_FFMPEG", filepath.Join(t.TempDir(), "missing-ffmpeg"))
	header := []byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42")
	f, err := os.Create(filepath.Join(root, "clip.mp4"))
	must(err)
	_, err = f.Write(header)
	must(err)
	must(f.Truncate(51 << 20))
	must(f.Close())
	get := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/?"+query, nil)
		r.Header.Set("Range", "bytes=0-11")
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, r)
		return w
	}
	w := get("file=clip.mp4")
	if w.Code != 206 || w.Header().Get("Content-Type") != "video/mp4" || w.Body.Len() != 12 {
		t.Fatalf("range %d %v", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "clip.mp4") {
		t.Fatal("video missing from directory listing", w.Body.String())
	}
	access := a.openGalleryDirectory(*st, u, "", "")
	summary := access.summary()
	access.Close()
	if n(summary, "count") != 1 {
		t.Fatal("video missing from album summary", summary)
	}
	// An unavailable transcoder must not affect serving the original video.
	w = httptest.NewRecorder()
	serveGalleryEventually(t, a, st, u, w, httptest.NewRequest("GET", "/?file=clip.mp4&view=preview", nil))
	if w.Code != 422 || get("file=clip.mp4").Code != 206 {
		t.Fatal("optional transcoder blocked original playback")
	}
	st.Media = []M{{"id": "limited", "kind": "folder", "path": root, "purpose": "sample", "files": []any{}}}
	if get("media=limited&file=clip.mp4").Code != 403 {
		t.Fatal("video escaped selection scope")
	}
}

func TestMediaQueueFailureCooldownAndPanicRecovery(t *testing.T) {
	var q mediaQueue
	t.Cleanup(q.close)
	finished := make(chan struct{})
	q.enqueue("broken", func(context.Context) error { panic("test") }, func() { close(finished) })
	<-finished
	deadline := time.Now().Add(time.Second)
	for {
		q.mu.Lock()
		failed := len(q.failed) > 0
		q.mu.Unlock()
		if failed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("panic killed worker")
		}
		time.Sleep(time.Millisecond)
	}
	if q.enqueue("broken", nil, func() {}) != "failed" {
		t.Fatal("failed job should cool down")
	}
	next := make(chan struct{})
	q.enqueue("next", func(context.Context) error { close(next); return nil }, func() {})
	select {
	case <-next:
	case <-time.After(time.Second):
		t.Fatal("worker did not recover")
	}
}

func TestMediaContainerValidation(t *testing.T) {
	for _, tc := range []struct {
		name, head string
		ok         bool
	}{
		{"a.MOV", "\x00\x00\x00\x14ftypqt  ", true},
		{"a.webm", "\x1aE\xdf\xa3header", true},
		{"a.mp4", "<html>bad</html>", false},
		{"a.jpg", "\x00\x00\x00\x14ftypisom", false},
	} {
		if galleryContentOK(tc.name, []byte(tc.head)) != tc.ok {
			t.Fatal(tc.name)
		}
	}
}
