package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderAlbumsDiscovery(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	for _, name := range []string{"婚礼 #1/a.png", "多层/精修/a.png", "已登记/a.png", "空目录/readme.txt", "无权/a.png"} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	st.Media = []M{{"id": "curated", "kind": "folder", "path": filepath.Join(root, "已登记"), "files": []any{"a.png"}}}
	a.DevUser = ""
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": !strings.Contains(p.(string), "无权")})
		}
		return rows
	}
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.galleryAlbums(w, r, *st, u) })(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out struct {
		Albums []M `json:"albums"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range out.Albums {
		names[s(m, "title")] = true
		if !yes(m, "automatic") {
			t.Fatal(m)
		}
	}
	if len(names) != 2 || !names["婚礼 #1"] || !names["多层"] {
		t.Fatal(names)
	}
	// Discovery does not insert media records.
	if len(st.Media) != 1 {
		t.Fatal(st.Media)
	}
}

func TestFolderAlbumsPagingAndAuthorization(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	for i := 0; i < 24; i++ {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprint(i)), 0750); err != nil {
			t.Fatal(err)
		}
	}
	get := func(query string, user User) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.galleryAlbums(w, r, *st, user) })(w, httptest.NewRequest("GET", "/?"+query, nil))
		return w
	}
	w := get("", u)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"nextOffset":20`) {
		t.Fatal(w.Code, w.Body.String())
	}
	w = get("offset=20", u)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"nextOffset":0`) {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, q := range []string{"offset=-1", "offset=oops", "offset=100001"} {
		if w := get(q, u); w.Code != 400 {
			t.Fatal(q, w.Code)
		}
	}
	u.Role = "photographer"
	if w := get("", u); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestCuratedRootDoesNotHideChildFolders(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	child := filepath.Join(root, "新疆")
	if err := os.Mkdir(child, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "a.png"), []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	st.Media = []M{{"id": "old", "kind": "folder", "path": root, "files": []any{"old.png"}}}
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.galleryAlbums(w, r, *st, u) })(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"title":"新疆"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestAutomaticAlbumReadIsConfined(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	if err := os.Mkdir(filepath.Join(root, "婚礼 #1"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "婚礼 #1", "a.png"), []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	get := func(q url.Values, user User) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, user) })(w, httptest.NewRequest("GET", "/?"+q.Encode(), nil))
		return w
	}
	q := url.Values{"directory": {"婚礼 #1"}}
	if w := get(q, u); w.Code != 200 || !strings.Contains(w.Body.String(), "a.png") {
		t.Fatal(w.Code, w.Body.String())
	}
	q.Set("file", "a.png")
	if w := get(q, u); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	q.Set("folder", "../")
	if w := get(q, u); w.Code != 403 {
		t.Fatal(w.Code)
	}
	q.Del("folder")
	q.Del("file")
	u.Role = "assistant"
	if w := get(q, u); w.Code != 403 {
		t.Fatal(w.Code)
	}
	u.Role = "admin"
	for _, name := range []string{"..", "../escape", "nested/../child", "nested\\child"} {
		q.Set("directory", name)
		if w := get(q, u); w.Code != 400 {
			t.Fatal(name, w.Code)
		}
	}
	q.Set("directory", "婚礼 #1")
	q.Set("media", "any")
	if w := get(q, u); w.Code != 403 {
		t.Fatal(w.Code)
	}
	q.Del("media")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err == nil {
		q.Set("directory", "link")
		if w := get(q, u); w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
