package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGalleryDirectorySelectionAppliesToAllReaders(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	writeGalleryJPEG(t, filepath.Join(root, "nested", "chosen.jpg"))
	writeGalleryJPEG(t, filepath.Join(root, "nested", "other.jpg"))
	st.Media = []M{{"id": "m", "kind": "folder", "path": root, "files": []any{"nested/chosen.jpg"}}}
	for _, mode := range []string{"selected", "empty", "whole"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "empty" {
				st.Media[0]["files"] = []any{}
			}
			if mode == "whole" {
				delete(st.Media[0], "files")
			}
			d := a.openGalleryDirectory(*st, u, "m", "")
			defer d.Close()
			child := d.child("nested")
			defer child.Close()
			page, _ := child.page(".", 0, 200)
			want := 1
			if mode == "empty" {
				want = 0
			}
			if mode == "whole" {
				want = 2
			}
			eq(t, len(page), want)
			eq(t, n(child.summary(), "count"), int64(want))
			if mode == "empty" {
				eq(t, child.cover(), "")
			} else if child.cover() == "" {
				t.Fatal("readable selection has no cover")
			}
			err := catch(func() { f := child.open("other.jpg", false); f.Close() })
			if (mode != "whole") != (err != nil) {
				t.Fatalf("selection %s open=%v", mode, err)
			}
		})
	}
}

func TestGalleryDirectoryNeverCachesGrantOrUserACLBetweenRequests(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	granted := true
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			paths := []any{}
			if granted {
				paths = append(paths, root)
			}
			return M{"paths": paths}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": n(data, "uid") == 1000})
		}
		return rows
	}
	d := a.openGalleryDirectory(*st, u, "", "")
	d.Close()
	other := u
	other.UID = "1001"
	if catch(func() { d := a.openGalleryDirectory(*st, other, "", ""); d.Close() }) == nil {
		t.Fatal("another NAS user inherited ACL")
	}
	granted = false
	if catch(func() { d := a.openGalleryDirectory(*st, u, "", ""); d.Close() }) == nil {
		t.Fatal("revoked grant survived new request")
	}
}

func TestGalleryMutationDoesNotRequireListingPermissionOnWritableAlbum(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	base := filepath.Join(root, "dropbox")
	must(os.Mkdir(base, 0700))
	st.Media = []M{{"id": "m", "kind": "folder", "path": base}}
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": p == root, "writable": p == base})
		}
		return rows
	}
	if catch(func() { d := a.openGalleryDirectory(*st, u, "m", ""); d.Close() }) == nil {
		t.Fatal("read access unexpectedly granted")
	}
	eq(t, galleryStatus(a, st, u, M{"action": "mkdir", "media": "m", "name": "new"}), 200)
	if _, err := os.Stat(filepath.Join(base, "new")); err != nil {
		t.Fatal(err)
	}
}

func TestGalleryReadersPropagatePlatformFailure(t *testing.T) {
	for _, operation := range []string{"open", "page", "summary", "cover"} {
		t.Run(operation, func(t *testing.T) {
			a, st, u, root := galleryFixture(t)
			a.DevUser = ""
			writeGalleryJPEG(t, filepath.Join(root, "a.jpg"))
			armed := false
			a.FileAPI = func(method string, data M) any {
				if method == "trim.file.getSharedAccessibleFolders" {
					return M{"paths": []any{root}}
				}
				rows := []any{}
				for _, p := range arr(data["path"]) {
					if armed && strings.HasSuffix(p.(string), "a.jpg") {
						fail(503, "platform unavailable")
					}
					rows = append(rows, M{"path": p, "readable": true})
				}
				return rows
			}
			d := a.openGalleryDirectory(*st, u, "", "")
			defer d.Close()
			armed = true
			err := catch(func() {
				switch operation {
				case "open":
					f := d.open("a.jpg", false)
					f.Close()
				case "page":
					d.page(".", 0, 200)
				case "summary":
					d.summary()
				case "cover":
					d.cover()
				}
			})
			if e, ok := err.(appError); !ok || e.Status != 503 {
				t.Fatalf("platform failure became a successful empty result: %v", err)
			}
		})
	}
}

type galleryUploadTransitionReader struct {
	io.Reader
	transition func()
}

func (r *galleryUploadTransitionReader) Read(p []byte) (int, error) {
	if r.transition != nil {
		r.transition()
		r.transition = nil
	}
	return r.Reader.Read(p)
}

func TestGalleryUploadRechecksNASPermissionAfterReceivingBody(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	st := f.snapshot()
	_, err := f.store.change(fmt.Sprint(st.Revision), func(st *State) { st.Settings["galleryRoot"] = root })
	must(err)
	writable := true
	f.app.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": true, "writable": writable})
		}
		return rows
	}
	reader := &galleryUploadTransitionReader{Reader: strings.NewReader("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)), transition: func() { writable = false }}
	query := url.Values{"name": {"a.png"}, "expectedRoot": {root}, "expectedPath": {root}, "expectedSelection": {"null"}}
	r := httptest.NewRequest("POST", prefix+"/api/gallery-files?"+query.Encode(), reader)
	r.Header.Set("X-LumotionFlow-Request", "1")
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set("X-Trim-Userid", "1000")
	r.Header.Set("X-Trim-Username", "admin")
	r.Header.Set("X-Trim-Isadmin", "true")
	r.Header.Set("If-Match", fmt.Sprint(f.snapshot().Revision))
	w := httptest.NewRecorder()
	f.app.private().ServeHTTP(w, r)
	eq(t, w.Code, 403)
	if writable {
		t.Fatal("test never entered the body-receive phase")
	}
	if _, err := os.Stat(filepath.Join(root, "a.png")); !os.IsNotExist(err) {
		t.Fatal("stale preflight permission was used to publish upload")
	}
	entries, err := os.ReadDir(filepath.Join(f.store.dir, "upload-staging"))
	must(err)
	eq(t, len(entries), 0)
}

func TestGalleryDirectoryRejectsAncestorReplacementDuringACL(t *testing.T) {
	for _, operation := range []string{"open", "page", "summary", "cover", "write", "rename", "delete"} {
		t.Run(operation, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("Windows pins open directories against rename; execute this race on Linux")
			}
			a, st, u, root := galleryFixture(t)
			a.DevUser = ""
			base := filepath.Join(root, "album")
			file := filepath.Join(base, "a.jpg")
			writeGalleryJPEG(t, file)
			st.Media = []M{{"id": "m", "kind": "folder", "path": base}}
			armed, swapped := false, false
			a.FileAPI = func(method string, data M) any {
				if method == "trim.file.getSharedAccessibleFolders" {
					return M{"paths": []any{root}}
				}
				rows := []any{}
				for _, p := range arr(data["path"]) {
					trigger := p == file
					if operation == "write" {
						trigger = p == base
					}
					if armed && !swapped && trigger {
						swapped = true
						must(os.Rename(base, filepath.Join(root, "old-album")))
						writeGalleryJPEG(t, file)
					}
					rows = append(rows, M{"path": p, "readable": true, "writable": true, "deletable": true})
				}
				return rows
			}
			d := a.openGalleryDirectory(*st, u, "m", "")
			defer d.Close()
			armed = true
			switch operation {
			case "open":
				if catch(func() { f := d.open("a.jpg", false); f.Close() }) == nil {
					t.Fatal("replaced ancestor accepted")
				}
			case "page":
				rows, _ := d.page(".", 0, 200)
				eq(t, len(rows), 0)
			case "summary":
				eq(t, n(d.summary(), "count"), int64(0))
			case "cover":
				eq(t, d.cover(), "")
			case "rename", "delete":
				eq(t, galleryStatus(a, st, u, M{"action": operation, "media": "m", "name": "a.jpg", "newName": "b.jpg", "confirm": "a.jpg"}), 409)
			case "write":
				if catch(func() {
					p := a.prepareGalleryWrite(*st, u, M{"action": "mkdir", "media": "m", "name": "new"})
					p.Close()
				}) == nil {
					t.Fatal("replaced writable parent accepted")
				}
			}
			if !swapped {
				t.Fatal("replacement trigger was not reached")
			}
		})
	}
}

func TestGalleryInventoryBatchesACLAndClosesVisitedFiles(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	a.DevUser = ""
	names := []string{}
	for i := 0; i < 65; i++ {
		name := fmt.Sprintf("%03d.jpg", i)
		writeGalleryJPEG(t, filepath.Join(root, name))
		names = append(names, name)
	}
	calls := 0
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{root}}
		}
		calls++
		if len(arr(data["path"])) > 100 {
			t.Fatal("ACL batch exceeds platform request budget")
		}
		rows := []any{}
		for _, p := range arr(data["path"]) {
			rows = append(rows, M{"path": p, "readable": true})
		}
		return rows
	}
	d := a.openGalleryDirectory(*st, u, "", "")
	defer d.Close()
	calls = 0
	visited := []*os.File{}
	d.inspectFiles(names, func(_ string, f *os.File, _ os.FileInfo) bool { visited = append(visited, f); return true })
	eq(t, len(visited), 65)
	if calls < 1 || calls > 5 {
		t.Fatalf("unbounded ACL round-trips: %d", calls)
	}
	for _, f := range visited {
		if _, err := f.Stat(); err == nil {
			t.Fatal("inventory retained a visited handle")
		}
	}
	var captured *os.File
	err := catch(func() {
		d.inspectFiles(names, func(_ string, f *os.File, _ os.FileInfo) bool {
			captured = f
			fail(400, "stop inventory")
			return false
		})
	})
	if err == nil || captured == nil {
		t.Fatal("expected interrupted inventory")
	}
	if _, err := captured.Stat(); err == nil {
		t.Fatal("interrupted inventory leaked a handle")
	}
}

func TestGalleryWorkerDuplicateKeepsAuthorizedObject(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	file := filepath.Join(root, "a.jpg")
	writeGalleryJPEG(t, file)
	d := a.openGalleryDirectory(*st, u, "", "")
	f := d.open("a.jpg", false)
	expected, err := io.ReadAll(f)
	must(err)
	worker, err := duplicateGalleryFile(f)
	must(err)
	defer worker.Close()
	f.Close()
	d.Close()
	if err := os.Rename(file, file+".old"); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		// Windows denies renaming the file while this worker handle is open.
		actual, e := io.ReadAll(worker)
		must(e)
		if !bytes.Equal(actual, expected) {
			t.Fatal("worker lost the checked object")
		}
		worker.Close()
		must(os.Rename(file, file+".old"))
		return
	}
	must(os.WriteFile(file, []byte(strings.Repeat("replacement", 100)), 0600))
	actual, err := io.ReadAll(worker)
	must(err)
	if !bytes.Equal(actual, expected) {
		t.Fatal("worker switched from the checked object to a replacement")
	}
}

func TestGalleryDirectoryEntriesKeepMetadataAfterHandleClose(t *testing.T) {
	a, st, u, root := galleryFixture(t)
	name := "metadata-from-scope.jpg"
	writeGalleryJPEG(t, filepath.Join(root, name))
	want, err := os.Stat(filepath.Join(root, name))
	must(err)
	d := a.openGalleryDirectory(*st, u, "", "")
	f := d.open(".", true)
	entries, err := f.ReadDir(10)
	must(err)
	f.Close()
	d.Close()
	eq(t, len(entries), 1)
	info, err := entries[0].Info()
	must(err)
	eq(t, info.Name(), name)
	eq(t, info.Size(), want.Size())
}
