package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

func galleryDisplayKey(root, target string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Clean(root)+"\x00"+target)))
}

// Keep upload metadata bounded even for a curated album with 1,000 long paths.
func gallerySelectionKey(files any) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(jsonText(files))))
}

// One bounded inventory supplies both collage and photo wall through the
// same checked-directory interface used by original reads and covers.
func (d *galleryDirectory) summary() M {
	items := []M{}
	remaining := 2000
	complete := true
	inspect := func(names []string) {
		d.inspectFiles(names, func(name string, f *os.File, info os.FileInfo) bool {
			head := make([]byte, 512)
			n, _ := f.Read(head)
			if !galleryContentOK(name, head[:n]) {
				return true
			}
			items = append(items, M{"name": filepath.Base(name), "relative": filepath.ToSlash(name), "version": fmt.Sprintf("%x-%x", info.Size(), info.ModTime().UnixNano())})
			return true
		})
	}
	if d.limited {
		names := []string{}
		for _, raw := range d.selection {
			if name, ok := raw.(string); ok {
				names = append(names, filepath.FromSlash(name))
			}
		}
		inspect(names)
	} else {
		dirs := []string{"."}
		for len(dirs) > 0 && remaining > 0 {
			relative := dirs[0]
			dirs = dirs[1:]
			entries, err := d.scan(relative, remaining+1)
			if err != nil && err != io.EOF {
				complete = false
				continue
			}
			if len(entries) > remaining {
				entries = entries[:remaining]
				complete = false
			}
			remaining -= len(entries)
			names := []string{}
			for _, entry := range entries {
				if isGalleryInternal(entry.Name()) || entry.Type()&os.ModeSymlink != 0 {
					continue
				}
				name := filepath.Join(relative, entry.Name())
				if entry.IsDir() {
					dirs = append(dirs, name)
				} else if galleryMIME(name) != "" {
					names = append(names, name)
				}
			}
			inspect(names)
		}
		if len(dirs) > 0 {
			complete = false
		}
	}
	sort.Slice(items, func(i, j int) bool { return s(items[i], "relative") < s(items[j], "relative") })
	return M{"photos": items, "count": len(items), "complete": complete}
}

func (a *App) galleryPresentation(st *State, u User, b M) {
	if !manages(u) {
		fail(403, "仅管理员和统筹可调整图集展示")
	}
	id, directory := s(b, "media"), textField(b, "directory", 2000)
	if id == "" && directory == "" {
		fail(400, "请选择图集")
	}
	access := a.openGalleryDirectory(*st, u, id, directory)
	defer access.Close()
	root := access.root
	target := "media:" + id
	if id == "" {
		target = "folder:" + filepath.ToSlash(mustRelative(root, access.base))
	}
	key := galleryDisplayKey(root, target)
	prefs := obj(st.Settings["galleryPresentation"])
	if len(prefs) >= 2000 && prefs[key] == nil {
		fail(400, "最多保存 2000 组图集展示设置")
	}
	next := merge(obj(prefs[key]), M{})
	if _, ok := b["pinned"]; ok {
		next["pinned"] = yes(b, "pinned")
	}
	if _, ok := b["rank"]; ok {
		next["rank"] = integer(b["rank"], -1000000000, 1000000000, "排序位置")
	}
	if raw, ok := b["covers"]; ok {
		covers := gallerySelection(raw)
		if len(covers) > 4 {
			fail(400, "拼图封面最多选择 4 张")
		}
		for _, raw := range covers {
			f := access.open(raw.(string), false)
			f.Close()
		}
		next["covers"] = covers
	}
	prefs[key] = next
	st.Settings["galleryPresentation"] = prefs
}

func mustRelative(root, full string) string {
	rel, err := filepath.Rel(root, full)
	must(err)
	return rel
}

// Covers share the same selection and ACL rules as original reads.
func (d *galleryDirectory) cover() string {
	cover := ""
	choose := func(candidates []string) bool {
		d.inspectFiles(candidates, func(name string, file *os.File, _ os.FileInfo) bool {
			var head [512]byte
			count, _ := file.Read(head[:])
			if !galleryContentOK(name, head[:count]) {
				return true
			}
			cover = name
			return false
		})
		return cover != ""
	}
	if d.limited {
		candidates := []string{}
		for _, raw := range d.selection {
			if name, ok := raw.(string); ok {
				candidates = append(candidates, filepath.FromSlash(name))
			}
		}
		choose(candidates)
	} else {
		dirs := []string{"."}
		remaining := 1000
		for len(dirs) > 0 && remaining > 0 {
			relative := dirs[0]
			dirs = dirs[1:]
			entries, err := d.scan(relative, remaining)
			if err != nil && err != io.EOF {
				continue
			}
			remaining -= len(entries)
			candidates := []string{}
			for _, entry := range entries {
				if isGalleryInternal(entry.Name()) || entry.Type()&os.ModeSymlink != 0 {
					continue
				}
				name := filepath.Join(relative, entry.Name())
				if entry.IsDir() {
					dirs = append(dirs, name)
				} else if galleryMIME(name) != "" {
					candidates = append(candidates, name)
				}
			}
			if choose(candidates) {
				break
			}
		}
	}
	return cover
}
