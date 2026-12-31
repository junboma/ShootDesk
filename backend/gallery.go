package main

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

func photoMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	}
	return ""
}
func (a *App) gallery(w http.ResponseWriter, r *http.Request, st State, u User) {
	id, directory := r.URL.Query().Get("media"), r.URL.Query().Get("directory")
	access := a.openGalleryDirectory(st, u, id, directory)
	defer access.Close()
	root, base := access.root, access.base
	if r.URL.Query().Get("summary") == "1" {
		if id == "" && directory == "" {
			fail(400, "请选择一组客片")
		}
		out := access.summary()
		target := "media:" + id
		if directory != "" {
			target = "folder:" + filepath.ToSlash(mustRelative(root, base))
		}
		out["displayKey"] = galleryDisplayKey(root, target)
		send(w, 200, out)
		return
	}
	if r.URL.Query().Get("cover") == "1" {
		if id == "" && directory == "" {
			fail(400, "封面必须关联客片")
		}
		coverRelative := filepath.FromSlash(r.URL.Query().Get("folder"))
		if filepath.IsAbs(coverRelative) {
			fail(400, "子目录路径不正确")
		}
		coverAccess := access.child(coverRelative)
		defer coverAccess.Close()
		cover := coverAccess.cover()
		if cover == "" {
			fail(404, "暂无可读取的封面照片")
		}
		q := r.URL.Query()
		q.Set("folder", filepath.ToSlash(filepath.Join(coverRelative, filepath.Dir(cover))))
		q.Set("file", filepath.Base(cover))
		q.Set("view", "thumb")
		r.URL.RawQuery = q.Encode()
	}
	rel := r.URL.Query().Get("folder")
	if filepath.IsAbs(rel) {
		fail(400, "子目录路径不正确")
	}
	folder := filepath.Join(base, filepath.FromSlash(rel))
	if file := r.URL.Query().Get("file"); file != "" {
		if filepath.Base(file) != file || file == "." {
			fail(400, "图片文件名不正确")
		}
		path := filepath.Join(folder, file)
		f := access.open(filepath.Join(filepath.FromSlash(rel), file), false)
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() || !gallerySizeOK(file, info.Size()) {
			fail(400, "仅支持普通图片文件或不超过 20 GB 的视频")
		}
		typ := galleryMIME(file)
		if typ == "" {
			fail(400, "不支持此图片格式")
		}
		head := make([]byte, 512)
		count, _ := f.Read(head)
		if !galleryContentOK(file, head[:count]) {
			fail(400, "图片内容与扩展名不符")
		}
		_, e = f.Seek(0, 0)
		must(e)
		if view := r.URL.Query().Get("view"); view != "" {
			if view != "thumb" && view != "preview" {
				fail(400, "预览尺寸无效")
			}
			a.serveGalleryPreview(w, r, f, path, info, head[:count], view)
			return
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("Content-Disposition", "inline")
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	result, next := access.page(rel, offset, 200)
	send(w, 200, M{"folder": filepath.ToSlash(rel), "path": folder, "displayPath": a.semanticPathLabels([]string{folder})[folder], "entries": result, "nextOffset": next, "local": a.DevUser != ""})
}
