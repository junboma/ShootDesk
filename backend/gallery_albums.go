package main

import (
	"net/http"

	"path/filepath"
	"regexp"
	"strconv"
)

// Folder albums are a read-time view of disk, never persisted as media records.
// Root access remains restricted to managers; staff use explicitly assigned media.
func (a *App) galleryAlbums(w http.ResponseWriter, r *http.Request, st State, u User) {
	if !manages(u) {
		fail(403, "仅管理员和统筹可查看文件夹客片")
	}
	access := a.openGalleryDirectory(st, u, "", "")
	defer access.Close()
	if parent := r.URL.Query().Get("parent"); parent != "" {
		access = access.child(parent)
		defer access.Close()
	}
	root, base := access.root, access.base
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			fail(400, "分页位置无效")
		}
		offset = parsed
	}
	entries, next := access.page(".", offset, 20)
	albums := []M{}
	for _, entry := range entries {
		name := s(entry, "name")
		if !yes(entry, "directory") {
			continue
		}
		full := filepath.Join(base, name)
		relative := filepath.ToSlash(mustRelative(root, full))
		key := galleryDisplayKey(root, "folder:"+relative)
		if galleryCalendarFolder.MatchString(name) {
			albums = append(albums, M{"id": "directory:" + relative, "directory": relative, "title": name, "path": full, "kind": "folder", "automatic": true, "container": true, "displayKey": key})
			continue
		}
		// Registered folders (including curated selections) take precedence.
		represented := false
		for _, m := range st.Media {
			p := filepath.Clean(s(m, "path"))
			if _, curated := m["files"]; curated && p == filepath.Clean(root) {
				continue // A root-level selection does not represent every child folder.
			}
			if s(m, "kind") == "folder" && (within(full, p) || within(p, full)) {
				represented = true
				break
			}
		}
		if represented {
			continue
		}
		cover := ""
		err := catch(func() { child := access.child(name); defer child.Close(); cover = child.cover() })
		if err != nil {
			if e, ok := err.(appError); !ok || e.Status >= 500 {
				panic(err)
			}
			continue
		}
		if cover != "" {
			albums = append(albums, M{"id": "directory:" + relative, "directory": relative, "title": name, "path": full, "kind": "folder", "automatic": true, "displayKey": key})
		}
	}
	send(w, 200, M{"albums": albums, "nextOffset": next})
}

var galleryCalendarFolder = regexp.MustCompile(`^(?:[12][0-9]{3}年?|(?:0?[1-9]|1[0-2])月)$`)
