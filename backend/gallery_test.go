package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func galleryFixture(t *testing.T) (*App, *State, User, string) {
	t.Helper()
	root := t.TempDir()
	a := &App{DevUser: "admin", Images: Images{dir: filepath.Join(t.TempDir(), "images")}}
	t.Cleanup(a.Preview.jobs.close)
	t.Cleanup(a.Preview.videoJobs.close)
	st := &State{Settings: M{"galleryRoot": root}}
	return a, st, User{Role: "admin", UID: "1000"}, root
}

func TestSubfolderCoverUsesRequestedFolderAndSelection(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	if err := os.Mkdir(filepath.Join(root, "子目录"), 0750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"root.png", "子目录/selected.png", "子目录/private.png"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	st.Media = []M{{"id": "curated", "kind": "folder", "path": root, "files": []any{"root.png", "子目录/selected.png"}}}
	r := httptest.NewRequest("GET", "/?media=curated&cover=1&folder="+url.QueryEscape("子目录"), nil)
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, r)
	if w.Code != 202 && w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if r.URL.Query().Get("file") != "selected.png" || r.URL.Query().Get("folder") != "子目录" {
		t.Fatal("wrong subfolder cover", r.URL.Query())
	}
	st.Media[0]["files"] = []any{"root.png"}
	r = httptest.NewRequest("GET", "/?media=curated&cover=1&folder="+url.QueryEscape("子目录"), nil)
	w = httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, r)
	if w.Code != 404 {
		t.Fatal("unselected folder exposed a cover", w.Code)
	}
}

func TestFolderCoverChecksCurrentUserACL(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	child := filepath.Join(root, "子目录")
	if err := os.Mkdir(child, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "a.png"), []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	a.FileAPI = func(method string, b M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, p := range arr(b["path"]) {
			rows = append(rows, M{"path": p, "readable": p != child})
		}
		return rows
	}
	r := httptest.NewRequest("GET", "/?directory="+url.QueryEscape("子目录")+"&cover=1", nil)
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, r)
	if w.Code != 403 {
		t.Fatal("unreadable folder produced a cover", w.Code)
	}
}
func galleryStatus(a *App, st *State, u User, b M) int {
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.galleryWrite(st, u, b); send(w, 200, M{}) })(w, httptest.NewRequest("POST", "/", nil))
	return w.Code
}
func TestGalleryFileLifecycle(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	call := func(b M, want int) {
		t.Helper()
		if got := galleryStatus(a, st, u, b); got != want {
			t.Fatalf("%v status %d want %d", b["action"], got, want)
		}
	}
	call(M{"action": "mkdir", "name": "作品"}, 200)
	call(M{"action": "mkdir", "name": "../escape"}, 400)
	call(M{"action": "mkdir", "name": "bad", "folder": "../"}, 403)
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)))
	call(M{"action": "upload", "folder": "作品", "name": "a.png", "data": png}, 200)
	call(M{"action": "upload", "folder": "作品", "name": "a.png", "data": png}, 409)
	call(M{"action": "upload", "name": "fake.png", "data": base64.StdEncoding.EncodeToString([]byte("<html>bad</html>"))}, 400)
	call(M{"action": "rename", "folder": "作品", "name": "a.png", "newName": "b.png"}, 200)
	call(M{"action": "delete", "name": "作品", "confirm": "作品"}, 409)
	call(M{"action": "delete", "folder": "作品", "name": "b.png", "confirm": "wrong"}, 400)
	call(M{"action": "delete", "folder": "作品", "name": "b.png", "confirm": "b.png"}, 200)
	call(M{"action": "rename", "name": "作品", "newName": "精选"}, 200)
	call(M{"action": "delete", "name": "精选", "confirm": "精选"}, 200)
	if _, e := os.Stat(filepath.Join(root, "精选")); !os.IsNotExist(e) {
		t.Fatal("directory not removed")
	}
}
func TestGalleryRevokedWriteAndRoles(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	allowed := true
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": true, "writable": allowed, "deletable": false})
		}
		return rows
	}
	b := M{"action": "mkdir", "name": "new"}
	allowed = false
	if got := galleryStatus(a, st, u, b); got != 403 {
		t.Fatalf("write denial %d", got)
	}
	allowed = true
	if got := galleryStatus(a, st, u, b); got != 200 {
		t.Fatalf("write %d", got)
	}
	if got := galleryStatus(a, st, u, M{"action": "delete", "name": "new", "confirm": "new"}); got != 403 {
		t.Fatalf("delete denial %d", got)
	}
	u.Role = "photographer"
	if got := galleryStatus(a, st, u, b); got != 403 {
		t.Fatalf("root role %d", got)
	}
}
func TestGalleryReadAuthorizationAndSymlink(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	outside := t.TempDir()
	if e := os.Symlink(outside, filepath.Join(root, "escape")); e == nil {
		if got := galleryStatus(a, st, u, M{"action": "mkdir", "folder": "escape", "name": "bad"}); got != 403 {
			t.Fatalf("symlink %d", got)
		}
	}
	st.Media = []M{{"id": "private", "kind": "folder", "path": root, "purpose": "client", "ownerId": "other"}}
	u.Role = "photographer"
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?media=private", nil))
	if w.Code != 403 {
		t.Fatalf("private read %d", w.Code)
	}
}

func TestGallerySelectedPhotosAreEnforced(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	os.Mkdir(filepath.Join(root, "子目录"), 0750)
	for _, file := range []string{"a #.png", "hidden.png", "子目录/b.png"} {
		if e := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600); e != nil {
			t.Fatal(e)
		}
	}
	st.Media = []M{{"id": "selected", "kind": "folder", "path": root, "purpose": "sample", "files": []any{"a #.png", "子目录/b.png"}}}
	get := func(folder, file string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/?"+url.Values{"media": {"selected"}, "folder": {folder}, "file": {file}}.Encode(), nil)
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, r)
		return w
	}
	r := get("", "")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	var listing M
	json.Unmarshal(r.Body.Bytes(), &listing)
	entries := arr(listing["entries"])
	if len(entries) != 2 {
		t.Fatalf("unexpected entries: %s", r.Body.String())
	}
	if r = get("", "a #.png"); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r = get("", "hidden.png"); r.Code != 403 {
		t.Fatal("unselected photo accessible", r.Code)
	}
	if r = get("子目录", "b.png"); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	st.Media[0]["files"] = []any{}
	if r = get("", ""); r.Code != 200 {
		t.Fatal(r.Code)
	}
	json.Unmarshal(r.Body.Bytes(), &listing)
	if len(arr(listing["entries"])) != 0 {
		t.Fatal("empty selection exposed directory")
	}
}
func TestGallerySelectionMetadataAndRename(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	if e := os.WriteFile(filepath.Join(root, "one.png"), []byte("original"), 0600); e != nil {
		t.Fatal(e)
	}
	b := M{"title": "精选", "purpose": "client", "kind": "folder", "path": root, "files": []any{"one.png", "one.png"}}
	fields := mediaInput(b)
	if len(arr(fields["files"])) != 1 {
		t.Fatal("selection not normalized")
	}
	fields["id"] = "selected"
	st.Media = []M{fields}
	if got := galleryStatus(a, st, u, M{"action": "rename", "name": "one.png", "newName": "two.png"}); got != 200 {
		t.Fatal(got)
	}
	if arr(st.Media[0]["files"])[0] != "two.png" {
		t.Fatal("selection lost after rename")
	}
	st.Media[0]["ownerId"] = "administration"
	roundtrip := validateBackup(M{"application": "lumotionflow", "schema": currentSchema, "staffWorkflows": []any{}, "dailyIncome": []any{}, "contracts": []any{}, "contractTemplates": []any{}, "contractExports": []any{}, "revision": 0, "members": []any{}, "customers": []any{}, "bookings": []any{}, "media": []any{st.Media[0]}, "packages": []any{}, "payments": []any{}, "settings": M{}})
	if arr(roundtrip.Media[0]["files"])[0] != "two.png" {
		t.Fatal("backup lost selection")
	}
}
func TestGallerySelectionRejectsInvalidPaths(t *testing.T) {
	for _, name := range []string{"../a.png", "/a.png", "a/../../b.png", "a\\b.png", "bad.html"} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			guarded(func(w http.ResponseWriter, r *http.Request) { gallerySelection([]any{name}) })(w, httptest.NewRequest("POST", "/", nil))
			if w.Code != 400 {
				t.Fatalf("accepted %s", name)
			}
		})
	}
}

func TestGallerySelectionCanReturnToFolderMode(t *testing.T) {
	f := newFixture(t)
	f.app.DevUser = "admin"
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "one.png"), []byte("test"), 0600)
	f.status(f.req("admin", "settings", "PATCH", M{"galleryRoot": root}, nil), 200)
	payload := M{"title": "selected", "purpose": "client", "kind": "folder", "path": root, "files": []any{"one.png"}}
	created := f.req("admin", "media", "POST", payload, nil)
	f.status(created, 200)
	id := s(created.body, "id")
	if !contains(item(f.snapshot().Media, id)["files"], "one.png") {
		t.Fatal("database lost selected photo")
	}
	delete(payload, "files")
	f.status(f.req("admin", "media/"+id, "PATCH", payload, nil), 200)
	if _, ok := item(f.snapshot().Media, id)["files"]; ok {
		t.Fatal("whole folder mode kept previous selection")
	}
}

func TestGalleryRejectsLinkedRootAndAncestor(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "photos"), 0750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, candidate := range []string{link, filepath.Join(link, "photos")} {
		st.Settings["galleryRoot"] = candidate
		if got := galleryStatus(a, st, u, M{"action": "mkdir", "name": "escape"}); got != 403 {
			t.Fatalf("linked root status %d", got)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "escape")); !os.IsNotExist(err) {
		t.Fatal("write escaped root")
	}
}
