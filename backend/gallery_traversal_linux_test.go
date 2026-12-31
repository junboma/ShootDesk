//go:build linux

package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fnOS may grant an application access to one child without allowing it to
// list the user's personal parent directory. Run as a real non-root UID.
func traversalOnlyGallery(t *testing.T) (*App, *State, User, string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root Linux UID; root bypasses DAC")
	}
	a, st, u, base := galleryFixture(t)
	parent := filepath.Join(base, "personal")
	photos := filepath.Join(parent, "photos")
	must(os.MkdirAll(photos, 0700))
	writeGalleryJPEG(t, filepath.Join(photos, "a.jpg"))
	st.Settings["galleryRoot"] = photos
	a.DevUser = ""
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{photos}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": true, "writable": true, "deletable": true})
		}
		return rows
	}
	must(os.Chmod(parent, 0111))
	t.Cleanup(func() { os.Chmod(parent, 0700) })
	if _, err := os.ReadDir(parent); !os.IsPermission(err) {
		t.Fatalf("fixture must deny parent listing: %v", err)
	}
	f, err := os.Open(filepath.Join(photos, "a.jpg"))
	must(err)
	f.Close()
	return a, st, u, photos
}

func TestGalleryNativeTraversalOnlyAncestorRead(t *testing.T) {
	a, st, u, _ := traversalOnlyGallery(t)
	for _, query := range []string{"", "?file=a.jpg"} {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/"+query, nil))
		if w.Code != 200 {
			t.Fatalf("authorized leaf behind traversal-only parent: status=%d body=%s", w.Code, w.Body.String())
		}
	}
}

func TestGalleryNativeTraversalOnlyAncestorMutations(t *testing.T) {
	a, st, u, root := traversalOnlyGallery(t)
	data := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)))
	for _, body := range []M{{"action": "mkdir", "name": "new"}, {"action": "upload", "name": "new.png", "data": data}, {"action": "rename", "name": "new.png", "newName": "renamed.png"}, {"action": "delete", "name": "renamed.png", "confirm": "renamed.png"}} {
		if status := galleryStatus(a, st, u, body); status != 200 {
			t.Fatalf("%s behind traversal-only parent: %d", s(body, "action"), status)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "renamed.png")); !os.IsNotExist(err) {
		t.Fatal("delete did not finish")
	}
}

func TestGalleryNativeDeniedLeafRemainsDenied(t *testing.T) {
	a, st, u, root := traversalOnlyGallery(t)
	must(os.Chmod(root, 0000))
	defer os.Chmod(root, 0700)
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 403 {
		t.Fatalf("unreadable leaf must stay denied: %d %s", w.Code, w.Body.String())
	}
}
