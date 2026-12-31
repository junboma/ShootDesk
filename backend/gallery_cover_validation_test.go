package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGalleryCoverSkipsInvalidContent(t *testing.T) {
	for _, kind := range []string{"curated", "directory", "nested", "video"} {
		t.Run(kind, func(t *testing.T) {
			a, st, user, root := galleryFixture(t)
			must(os.WriteFile(filepath.Join(root, "bad.jpg"), []byte("not a JPEG"), 0600))
			valid := "valid.jpg"
			if kind == "nested" {
				valid = "nested/valid.jpg"
			}
			if kind == "video" {
				valid = "valid.mp4"
				must(os.WriteFile(filepath.Join(root, valid), []byte("\x00\x00\x00\x18ftypisom"), 0600))
			} else {
				writeGalleryJPEG(t, filepath.Join(root, filepath.FromSlash(valid)))
			}
			media := M{"id": "cover", "path": root, "kind": "folder", "purpose": "sample"}
			if kind == "curated" || kind == "video" {
				media["files"] = []any{"bad.jpg", valid}
			}
			st.Media = []M{media}
			request := httptest.NewRequest("GET", "/?media=cover&cover=1", nil)
			response := httptest.NewRecorder()
			guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, user) })(response, request)
			if response.Code != http.StatusOK && response.Code != http.StatusAccepted {
				t.Fatalf("valid later cover rejected: %d %s", response.Code, response.Body.String())
			}
			if request.URL.Query().Get("file") != filepath.Base(valid) {
				t.Fatal("invalid candidate selected", request.URL.Query())
			}
		})
	}
}

func TestGalleryCoverInvalidContentDoesNotBroadenSelectionOrACL(t *testing.T) {
	a, st, user, root := galleryFixture(t)
	must(os.WriteFile(filepath.Join(root, "bad.jpg"), []byte("not a JPEG"), 0600))
	writeGalleryJPEG(t, filepath.Join(root, "private.jpg"))
	st.Media = []M{{"id": "cover", "path": root, "kind": "folder", "purpose": "sample", "files": []any{"bad.jpg"}}}
	request := func() int {
		response := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.gallery(w, r, *st, user) })(response, httptest.NewRequest("GET", "/?media=cover&cover=1", nil))
		return response.Code
	}
	eq(t, request(), http.StatusNotFound)
	st.Media[0]["files"] = []any{"bad.jpg", "private.jpg"}
	a.DevUser = ""
	a.FileAPI = func(method string, input M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, path := range arr(input["path"]) {
			rows = append(rows, M{"path": path, "readable": path != filepath.Join(root, "private.jpg")})
		}
		return rows
	}
	eq(t, request(), http.StatusNotFound)
}
