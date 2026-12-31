package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestGalleryStreamUploadOverTwelveMB(t *testing.T) {
	f := newFixture(t)
	f.app.DevUser = "admin"
	root := t.TempDir()
	st := f.snapshot()
	_, err := f.store.change(fmt.Sprint(st.Revision), func(s *State) { s.Settings["galleryRoot"] = root })
	must(err)
	var encoded bytes.Buffer
	must(jpeg.Encode(&encoded, image.NewGray(image.Rect(0, 0, 20, 20)), nil))
	data := make([]byte, 13<<20)
	copy(data, encoded.Bytes())
	req, err := http.NewRequest("POST", f.server.URL+prefix+"/api/gallery-files?"+url.Values{"name": {"large.jpg"}, "expectedRoot": {root}, "expectedPath": {root}, "expectedSelection": {"null"}}.Encode(), bytes.NewReader(data))
	must(err)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-LumotionFlow-Request", "1")
	req.Header.Set("X-Trim-Userid", "admin")
	req.Header.Set("X-Trim-Username", "admin")
	req.Header.Set("X-Trim-Isadmin", "true")
	req.Header.Set("If-Match", fmt.Sprint(f.snapshot().Revision))
	res, err := http.DefaultClient.Do(req)
	must(err)
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("upload rejected: %d", res.StatusCode)
	}
	info, err := os.Stat(filepath.Join(root, "large.jpg"))
	must(err)
	if info.Size() != int64(len(data)) {
		t.Fatal("incomplete stream")
	}
	f.status(f.req("admin", "gallery?file=large.jpg", "GET", nil, map[string]string{"If-Match": ""}), 200)
}
