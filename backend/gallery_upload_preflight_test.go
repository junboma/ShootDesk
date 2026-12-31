package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type countedUploadBody struct {
	reader io.Reader
	read   int
}

func (b *countedUploadBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += n
	return n, err
}

func TestGalleryUploadRejectsInvalidFormatBeforeStagingBody(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header []byte
		limit  int
	}{
		{"invalid.txt", nil, 0},
		{"invalid.txt", []byte{255, 216, 255}, 0},
		{"invalid.jpg", nil, 512},
		{"wrong-type.jpg", []byte{137, 80, 78, 71, 13, 10, 26, 10}, 512},
	} {
		t.Run(tc.name+fmt.Sprint(tc.header), func(t *testing.T) {
			f := newFixture(t)
			f.app.DevUser = "admin"
			root := t.TempDir()
			_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) { st.Settings["galleryRoot"] = root })
			must(err)
			before := f.snapshot()
			body := &countedUploadBody{reader: io.MultiReader(bytes.NewReader(tc.header), strings.NewReader(strings.Repeat("x", 1<<20)))}
			r := httptest.NewRequest("POST", prefix+"/api/gallery-files?"+url.Values{"name": {tc.name}, "expectedRoot": {root}, "expectedPath": {root}, "expectedSelection": {"null"}}.Encode(), body)
			r.Header.Set("Content-Type", "application/octet-stream")
			r.Header.Set("X-LumotionFlow-Request", "1")
			r.Header.Set("X-Trim-Userid", "admin")
			r.Header.Set("X-Trim-Username", "admin")
			r.Header.Set("X-Trim-Isadmin", "true")
			r.Header.Set("If-Match", fmt.Sprint(before.Revision))
			w := httptest.NewRecorder()
			f.app.private().ServeHTTP(w, r)
			eq(t, w.Code, 400)
			if body.read > tc.limit {
				t.Fatalf("invalid upload consumed %d bytes, expected at most %d", body.read, tc.limit)
			}
			if _, err := os.Stat(filepath.Join(f.store.dir, "upload-staging")); !os.IsNotExist(err) {
				t.Fatalf("invalid upload created private staging directory: %v", err)
			}
			eq(t, f.snapshot(), before)
			entries, err := os.ReadDir(root)
			must(err)
			eq(t, len(entries), 0)
		})
	}
}
