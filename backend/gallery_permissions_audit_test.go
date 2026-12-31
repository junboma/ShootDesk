package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRevokedGrantCannotSurviveStartupEnvironment(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", root)
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": true, "writable": true, "deletable": true})
		}
		return rows
	}
	w := httptest.NewRecorder()
	guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 403 {
		t.Fatalf("revoked grant from startup snapshot still readable: %d", w.Code)
	}
	if code := galleryStatus(a, st, u, M{"action": "mkdir", "name": "blocked"}); code != 403 {
		t.Fatalf("revoked write: %d", code)
	}
}

func TestNASWritePermissionMatrix(t *testing.T) {
	for _, tc := range []struct {
		action        string
		write, remove bool
		want          int
	}{
		{"mkdir", false, false, 403}, {"mkdir", true, false, 200},
		{"upload", false, false, 403}, {"upload", true, false, 200},
		{"rename", true, false, 403}, {"rename", false, true, 403}, {"rename", true, true, 200},
		{"delete", true, false, 403}, {"delete", true, true, 200},
	} {
		t.Run(fmt.Sprintf("%s-write%v-delete%v", tc.action, tc.write, tc.remove), func(t *testing.T) {
			a, st, u, root := galleryFixture(t)
			a.DevUser = ""
			u.UID = "1007"
			t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
			t.Setenv("TRIM_DATA_SHARE_PATHS", "")
			data := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
			name := "new.png"
			if tc.action == "rename" || tc.action == "delete" {
				name = "old.png"
				if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			a.FileAPI = func(method string, b M) any {
				if method == "trim.file.getSharedAccessibleFolders" {
					return M{"paths": []any{root}}
				}
				eq(t, n(b, "uid"), int64(1007))
				rows := []any{}
				for _, p := range arr(b["path"]) {
					rows = append(rows, M{"path": p, "readable": true, "writable": tc.write, "deletable": tc.remove})
				}
				return rows
			}
			code := galleryStatus(a, st, u, M{"action": tc.action, "name": name, "newName": "renamed.png", "confirm": name, "data": base64.StdEncoding.EncodeToString(data)})
			if code != tc.want {
				t.Fatalf("%s writable=%v deletable=%v got %d want %d", tc.action, tc.write, tc.remove, code, tc.want)
			}
		})
	}
}

func TestCachedPreviewStillRequiresCurrentUserACL(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	content := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	full := filepath.Join(root, "a.png")
	if err := os.WriteFile(full, content, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(filepath.Dir(a.Images.dir), "gallery-cache")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, mediaCacheKey(full, info, content)+"-thumb.jpg"), []byte("cached-preview"), 0600); err != nil {
		t.Fatal(err)
	}
	readable := true
	a.FileAPI = func(method string, b M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, p := range arr(b["path"]) {
			rows = append(rows, M{"path": p, "readable": p != full || readable})
		}
		return rows
	}
	request := func() int {
		w := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, u) })(w, httptest.NewRequest("GET", "/?file=a.png&view=thumb", nil))
		return w.Code
	}
	eq(t, request(), 200)
	readable = false
	eq(t, request(), 403)
}

func TestCuratedAlbumCannotModifyUnselectedSibling(t *testing.T) {
	for _, action := range []string{"rename", "delete"} {
		t.Run(action, func(t *testing.T) {
			a, st, u, root := galleryFixture(t)
			for _, name := range []string{"chosen.png", "private.png"} {
				if err := os.WriteFile(filepath.Join(root, name), []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			st.Media = []M{{"id": "selected", "kind": "folder", "path": root, "files": []any{"chosen.png"}}}
			code := galleryStatus(a, st, u, M{"media": "selected", "action": action, "name": "private.png", "newName": "changed.png", "confirm": "private.png"})
			if code != 403 {
				t.Fatalf("unselected file %s returned %d", action, code)
			}
			if _, err := os.Stat(filepath.Join(root, "private.png")); err != nil {
				t.Fatal("unselected file was changed", err)
			}
		})
	}
}

func TestRootChoicesAreFilteredByCurrentNASUser(t *testing.T) {
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	f := newFixture(t)
	allowed, denied := t.TempDir(), t.TempDir()
	f.app.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{allowed, denied}}
		}
		if method == "trim.file.convertPath" {
			return M{"result": []any{}}
		}
		eq(t, n(data, "uid"), int64(1000))
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": p == allowed})
		}
		return rows
	}
	r := f.req("admin", "gallery-roots", "GET", nil, map[string]string{"X-Trim-Userid": "1000"})
	f.status(r, 200)
	eq(t, r.body["paths"], []any{allowed})
}

func TestSavingSameRootStillValidatesCurrentAuthorization(t *testing.T) {
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	f := newFixture(t)
	root := t.TempDir()
	granted := true
	f.app.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			if granted {
				return M{"paths": []any{root}}
			}
			return M{"paths": []any{}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": true})
		}
		return rows
	}
	headers := map[string]string{"X-Trim-Userid": "1000"}
	f.status(f.req("admin", "settings", "PATCH", M{"galleryRoot": root}, headers), 200)
	granted = false
	f.status(f.req("admin", "settings", "PATCH", M{"galleryRoot": root}, headers), 403)
}
