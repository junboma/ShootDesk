package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type observedUploadBody struct{ read bool }

func (b *observedUploadBody) Read([]byte) (int, error) { b.read = true; return 0, io.EOF }
func (*observedUploadBody) Close() error               { return nil }

func TestUnauthorizedStreamRejectedBeforeBodyRead(t *testing.T) {
	for _, kind := range []string{"revoked", "readonly", "wrong-destination", "invalid-name", "stale-revision"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			root := t.TempDir()
			st := f.snapshot()
			_, err := f.store.change(fmt.Sprint(st.Revision), func(s *State) { s.Settings["galleryRoot"] = root })
			must(err)
			f.app.FileAPI = func(method string, data M) any {
				if method == "trim.file.getSharedAccessibleFolders" {
					if kind == "revoked" {
						return M{"paths": []any{}}
					}
					return M{"paths": []any{root}}
				}
				rows := []any{}
				for _, p := range arr(data["path"]) {
					rows = append(rows, M{"path": p, "readable": true, "writable": kind != "readonly"})
				}
				return rows
			}
			q := url.Values{"name": {"test.jpg"}, "expectedRoot": {root}, "expectedPath": {root}, "expectedSelection": {"null"}}
			if kind == "wrong-destination" {
				q.Set("expectedRoot", root+"-old")
			}
			if kind == "invalid-name" {
				q.Set("name", "../bad.jpg")
			}
			body := &observedUploadBody{}
			r := httptest.NewRequest("POST", prefix+"/api/gallery-files?"+q.Encode(), body)
			r.Header.Set("Content-Type", "application/octet-stream")
			r.Header.Set("X-LumotionFlow-Request", "1")
			r.Header.Set("X-Trim-Userid", "1000")
			r.Header.Set("X-Trim-Username", "admin")
			r.Header.Set("X-Trim-Isadmin", "true")
			r.Header.Set("If-Match", fmt.Sprint(f.snapshot().Revision))
			if kind == "stale-revision" {
				r.Header.Set("If-Match", "0")
			}
			w := httptest.NewRecorder()
			f.app.private().ServeHTTP(w, r)
			if w.Code < 400 || body.read {
				t.Fatalf("status=%d read=%v body=%s", w.Code, body.read, w.Body.String())
			}
			if _, err := os.Stat(filepath.Join(f.store.dir, "upload-staging")); !os.IsNotExist(err) {
				t.Fatal("unauthorized upload created scratch directory")
			}
		})
	}
}

func TestUploadDestinationRemainsBoundAfterRevisionRefresh(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	b := M{"action": "upload", "name": "new.png", "expectedRoot": root, "expectedPath": root, "expectedSelection": "null", "data": ""}
	st.Settings["galleryRoot"] = t.TempDir()
	eq(t, galleryStatus(a, st, u, b), 409)
	st.Settings["galleryRoot"] = root
	st.Media = []M{{"id": "m", "kind": "folder", "path": root, "files": []any{"one.png"}}}
	b["media"] = "m"
	eq(t, galleryStatus(a, st, u, b), 409)
	files := make([]any, 1000)
	for i := range files {
		files[i] = fmt.Sprintf("%04d-%s.jpg", i, strings.Repeat("照", 100))
	}
	st.Media[0]["files"] = files
	visible := visibleState(*st, u)
	key := s(visible["media"].([]M)[0], "selectionKey")
	eq(t, len(key), 64)
	eq(t, key, gallerySelectionKey(files))
	if st.Media[0]["selectionKey"] != nil {
		t.Fatal("derived upload key mutated stored media")
	}
}

func TestGalleryACLReplacementNeverReturnsDifferentContent(t *testing.T) {
	for _, replacement := range []string{"file", "link"} {
		t.Run(replacement, func(t *testing.T) {
			a, st, u, root := galleryFixture(t)
			a.DevUser = ""
			u.UID = "1000"
			allowed := filepath.Join(root, "allowed.png")
			secret := filepath.Join(root, "secret.png")
			original := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("A", 32))
			private := bytes.ReplaceAll(original, []byte("A"), []byte("S"))
			must(os.WriteFile(allowed, original, 0600))
			must(os.WriteFile(secret, private, 0600))
			if replacement == "link" {
				probe := filepath.Join(root, "probe")
				if err := os.Symlink(secret, probe); err != nil {
					t.Skip("local user cannot create symlinks")
				}
				must(os.Remove(probe))
			}
			swapped := false
			a.FileAPI = func(method string, data M) any {
				if method == "trim.file.getSharedAccessibleFolders" {
					return M{"paths": []any{root}}
				}
				rows := []any{}
				for _, raw := range arr(data["path"]) {
					p := raw.(string)
					if p == allowed && !swapped {
						swapped = true
						must(os.Rename(allowed, allowed+".old"))
						if replacement == "link" {
							must(os.Symlink(secret, allowed))
						} else {
							must(os.Rename(secret, allowed))
						}
					}
					rows = append(rows, M{"path": p, "readable": p != secret})
				}
				return rows
			}
			w := httptest.NewRecorder()
			guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?file=allowed.png", nil))
			if w.Code < 400 || bytes.Contains(w.Body.Bytes(), private) {
				t.Fatalf("replacement exposed: status %d", w.Code)
			}
		})
	}
}

func TestPrivateScratchCleanupKeepsOriginalsAndRecentFiles(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	files := map[string]bool{"upload-staging/image-crashed": true, "gallery-cache/.media-output-crashed.mp4": true, "gallery-cache/.media-source-crashed": true, "gallery-cache/.gpu-image-crashed.jpg": true, "gallery-cache/.save-crashed": true, "gallery-cache/ready-thumb.jpg": false, "images/.upload-existing": false, "photos/.lumotionflow-journal-owned": false}
	for name := range files {
		p := filepath.Join(dir, name)
		must(os.MkdirAll(filepath.Dir(p), 0700))
		must(os.WriteFile(p, []byte("keep-or-clean"), 0600))
		must(os.Chtimes(p, old, old))
	}
	recent := filepath.Join(dir, "upload-staging/image-recent")
	must(os.WriteFile(recent, []byte("active"), 0600))
	must(cleanupPrivateScratch(dir))
	for name, removed := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if removed != os.IsNotExist(err) {
			t.Fatalf("%s removed=%v err=%v", name, removed, err)
		}
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatal(err)
	}
}

func TestFileMutationRejectsReplacementDuringNASACL(t *testing.T) {
	for _, action := range []string{"rename", "delete"} {
		t.Run(action, func(t *testing.T) {
			a, st, u, root := galleryFixture(t)
			a.DevUser = ""
			file := filepath.Join(root, "chosen.png")
			must(os.WriteFile(file, []byte("chosen"), 0600))
			swapped := false
			a.FileAPI = func(method string, data M) any {
				if method == "trim.file.getSharedAccessibleFolders" {
					return M{"paths": []any{root}}
				}
				rows := []any{}
				for _, p := range arr(data["path"]) {
					if p == file && !swapped {
						swapped = true
						must(os.Rename(file, file+".old"))
						must(os.WriteFile(file, []byte("replacement"), 0600))
					}
					rows = append(rows, M{"path": p, "readable": true, "writable": true, "deletable": true})
				}
				return rows
			}
			eq(t, galleryStatus(a, st, u, M{"action": action, "name": "chosen.png", "newName": "renamed.png", "confirm": "chosen.png"}), 409)
			contents, err := os.ReadFile(file)
			must(err)
			eq(t, string(contents), "replacement")
		})
	}
}
