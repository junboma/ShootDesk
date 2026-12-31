package main

import (
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func writeGalleryJPEG(t *testing.T, full string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(full)
	if err != nil {
		t.Fatal(err)
	}
	if err = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 24, 36)), nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestGallerySummarySelectionAndRevocation(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	for _, name := range []string{"a.jpg", "nested/b.jpg", "secret.jpg"} {
		writeGalleryJPEG(t, filepath.Join(root, name))
	}
	os.WriteFile(filepath.Join(root, "fake.jpg"), []byte("not a photo"), 0600)
	st.Media = []M{{"id": "m", "path": root, "kind": "folder", "purpose": "sample", "files": []any{"a.jpg", "nested/b.jpg"}}}
	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?media=m&summary=1", nil))
		return w
	}
	w := get()
	var result M
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	json.Unmarshal(w.Body.Bytes(), &result)
	if n(result, "count") != 2 || !yes(result, "complete") || len(s(result, "displayKey")) != 64 {
		t.Fatal(result)
	}
	st.Media[0]["files"] = []any{}
	w = get()
	json.Unmarshal(w.Body.Bytes(), &result)
	if n(result, "count") != 0 {
		t.Fatal(result)
	}
	delete(st.Media[0], "files")
	w = get()
	json.Unmarshal(w.Body.Bytes(), &result)
	if n(result, "count") != 3 {
		t.Fatal(result)
	}
	a.DevUser = ""
	a.FileAPI = func(method string, b M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, raw := range arr(b["path"]) {
			rows = append(rows, M{"path": raw, "readable": raw != filepath.Join(root, "secret.jpg")})
		}
		return rows
	}
	w = get()
	json.Unmarshal(w.Body.Bytes(), &result)
	if n(result, "count") != 2 {
		t.Fatal(result)
	}
	u.Role = "photographer"
	u.MemberID = "unassigned"
	st.Media[0]["purpose"] = "client"
	if w = get(); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestGalleryYearMonthNavigation(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	writeGalleryJPEG(t, filepath.Join(root, "2026年", "12月", "12-26 小林", "a.jpg"))
	for _, parent := range []string{"", "2026年", "2026年/12月"} {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.galleryAlbums(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?parent="+url.QueryEscape(parent), nil))
		if w.Code != 200 {
			t.Fatal(parent, w.Code, w.Body.String())
		}
		var result M
		json.Unmarshal(w.Body.Bytes(), &result)
		albums := arr(result["albums"])
		if len(albums) != 1 {
			t.Fatal(parent, result)
		}
		if yes(obj(albums[0]), "container") != (parent != "2026年/12月") {
			t.Fatal(parent, result)
		}
	}
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?directory="+url.QueryEscape("2026年/12月/12-26 小林")+"&summary=1", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestGalleryPresentationPersistsAndValidates(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	writeGalleryJPEG(t, filepath.Join(root, "album", "a.jpg"))
	call := func(b M, user User) int {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.galleryPresentation(st, user, b); send(w, 200, M{}) })(w, httptest.NewRequest("POST", "/", nil))
		return w.Code
	}
	body := M{"directory": "album", "pinned": true, "rank": -2, "covers": []any{"a.jpg"}}
	if code := call(body, u); code != 200 {
		t.Fatal(code)
	}
	key := galleryDisplayKey(root, "folder:album")
	pref := obj(obj(st.Settings["galleryPresentation"])[key])
	if !yes(pref, "pinned") || n(pref, "rank") != -2 {
		t.Fatal(pref)
	}
	st.Settings = settingsInput(st.Settings)
	if !yes(obj(obj(st.Settings["galleryPresentation"])[key]), "pinned") {
		t.Fatal(st.Settings)
	}
	if galleryDisplayKey(t.TempDir(), "folder:album") == key {
		t.Fatal("root identity collision")
	}
	if code := call(M{"directory": "album", "rank": 2}, u); code != 200 {
		t.Fatal(code)
	}
	if !yes(obj(obj(st.Settings["galleryPresentation"])[key]), "pinned") {
		t.Fatal("partial update cleared pin")
	}
	for _, covers := range [][]any{{"../outside.jpg"}, {"a.jpg", "b.jpg", "c.jpg", "d.jpg", "e.jpg"}} {
		if code := call(M{"directory": "album", "covers": covers}, u); code != 400 {
			t.Fatal(code)
		}
	}
	staff := u
	staff.Role = "photographer"
	if code := call(body, staff); code != 403 {
		t.Fatal(code)
	}
	st.Media = []M{{"id": "m", "path": filepath.Join(root, "album"), "kind": "folder", "files": []any{}}}
	if code := call(M{"media": "m", "covers": []any{"a.jpg"}}, u); code != 403 {
		t.Fatal(code)
	}
}

func TestGalleryPresentationVisibility(t *testing.T) {
	_, st, _, root := galleryFixture(t)
	publicKey := galleryDisplayKey(root, "media:public")
	privateKey := galleryDisplayKey(root, "media:private")
	folderKey := galleryDisplayKey(root, "folder:secret")
	st.Media = []M{{"id": "public", "purpose": "sample"}, {"id": "private", "ownerId": "someone-else"}}
	st.Settings["galleryPresentation"] = M{publicKey: M{"covers": []any{"public.jpg"}}, privateKey: M{"covers": []any{"private.jpg"}}, folderKey: M{"covers": []any{"secret.jpg"}}}
	view := visibleState(*st, User{Role: "assistant", MemberID: "assistant"})
	prefs := obj(obj(view["settings"])["galleryPresentation"])
	if len(prefs) != 1 || prefs[publicKey] == nil {
		t.Fatal(prefs)
	}
	if len(obj(st.Settings["galleryPresentation"])) != 3 {
		t.Fatal("visibility mutated stored preferences")
	}
}
