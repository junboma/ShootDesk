package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// A prepared write owns both the album scope and the pinned writable parent.
// It is closed after preflight, and constructed again inside the transaction.
type preparedGalleryWrite struct {
	directory              *galleryDirectory
	parent                 *os.Root
	folder, name, relative string
}

func (p *preparedGalleryWrite) Close() { p.parent.Close(); p.directory.Close() }

func (a *App) prepareGalleryWrite(st State, u User, b M) *preparedGalleryWrite {
	a.Store.requireGalleryReady()
	location := a.resolveGalleryLocation(st, u, s(b, "media"), "", true)
	d := a.openGalleryLocation(u, location, false)
	accepted := false
	defer func() {
		if !accepted {
			d.Close()
		}
	}()
	name := txt(b["name"], 180, true)
	validGalleryName(name)
	if s(b, "action") == "upload" && b["expectedRoot"] != nil {
		expected := "null"
		if s(b, "media") != "" {
			expected = gallerySelectionKey(d.selection)
		}
		if s(b, "expectedRoot") != d.root || s(b, "expectedPath") != d.base || s(b, "expectedSelection") != expected {
			fail(409, "客片目录或照片范围已变更，请重新选择上传位置；已上传照片保留在原目录")
		}
	}
	parent, folder := d.writableParent(textField(b, "folder", 2000))
	accepted = true
	return &preparedGalleryWrite{d, parent, folder, name, filepath.Join(mustRelative(d.base, folder), name)}
}
func (a *App) validateGalleryWrite(st State, u User, b M) {
	p := a.prepareGalleryWrite(st, u, b)
	p.Close()
}

// Destructive operations additionally require the source-specific NAS rights.
func (d *galleryDirectory) mutationSource(parent *os.Root, folder, name, relative string, rename bool) func() {
	absolute := checkedPath(d.root, filepath.Join(folder, name))
	info, err := parent.Lstat(name)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		fail(403, "文件操作目标不可用或为链接")
	}
	if d.limited && (!info.Mode().IsRegular() || !d.allows(relative, false)) {
		fail(403, "只能重命名或删除此图集已选择的照片；管理整个目录请从照片文件管理进入")
	}
	if !d.app.fileACL(d.user, []string{absolute}, "deletable")[absolute] {
		fail(403, "当前用户无权重命名或删除此项")
	}
	if rename && !d.app.fileACL(d.user, []string{absolute}, "writable")[absolute] {
		fail(403, "当前用户无权修改此项")
	}
	return func() {
		verifyGalleryParent(parent, folder)
		current, err := parent.Lstat(name)
		if err != nil || !os.SameFile(info, current) {
			fail(409, "文件操作目标在权限检查期间已变化，请刷新后重试")
		}
	}
}

// Bind the pinned parent to the absolute path checked by the NAS ACL adapter.
// This guard is also used immediately before recording an online mutation.
func verifyGalleryParent(parent *os.Root, folder string) {
	current, err := openGalleryRoot(folder)
	if err != nil {
		fail(409, "文件操作目录已变化，请刷新后重试")
	}
	defer current.Close()
	before, e1 := parent.Stat(".")
	after, e2 := current.Stat(".")
	if e1 != nil || e2 != nil || !os.SameFile(before, after) {
		fail(409, "文件操作目录在权限检查期间已变化，请刷新后重试")
	}
}

func validGalleryName(v string) {
	if isGalleryInternal(v) {
		fail(400, "此名称为系统暂存文件保留")
	}
	if v == "." || v == ".." || strings.ContainsAny(v, "/\\:\x00") || strings.TrimSpace(v) != v || strings.HasSuffix(v, ".") {
		fail(400, "名称不能包含路径、冒号或末尾空格和点")
	}
}

// Validate again inside the business transaction before changing NAS files.
func (a *App) galleryWrite(st *State, u User, b M) {
	p := a.prepareGalleryWrite(*st, u, b)
	defer p.Close()
	handle, base, folder, name := p.parent, p.folder, p.folder, p.name
	folderRel := "."
	target, absolute := name, filepath.Join(folder, name)
	var e error
	switch s(b, "action") {
	case "mkdir":
		staged := filepath.Join(folderRel, ".lumotionflow-"+randomID(16))
		if e = handle.Mkdir(staged, 0750); e != nil {
			fail(409, "新建文件夹失败，名称可能已存在或应用无写权限")
		}
		defer func() {
			if a.Store != nil {
				if _, err := os.Stat(a.Store.galleryJournal()); err == nil {
					return
				}
			}
			_ = handle.Remove(staged)
		}()
		if e = a.galleryMove(handle, base, staged, target, "create"); e != nil {
			fail(409, "新建文件夹失败，名称可能已存在或应用无写权限")
		}
	case "upload":
		reader, ok := b["uploadReader"].(io.Reader)
		if !ok {
			data, err := base64.StdEncoding.DecodeString(s(b, "data"))
			if err != nil {
				fail(400, "图片数据无效")
			}
			reader = bytes.NewReader(data)
		}
		buffered := bufio.NewReader(reader)
		head, _ := buffered.Peek(512)
		typ := photoMIME(name)
		if typ == "" || http.DetectContentType(head) != typ {
			fail(400, "仅支持内容与扩展名相符的 JPG、PNG、WebP、GIF 图片")
		}
		staged := filepath.Join(folderRel, ".lumotionflow-"+randomID(16))
		f, e := handle.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0640)
		if e != nil {
			fail(409, "上传失败，文件已存在或应用无写权限")
		}
		_, e = io.Copy(f, buffered)
		if e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		if e != nil || closeErr != nil {
			_ = handle.Remove(staged)
			fail(500, "图片保存失败")
		}
		defer func() {
			if a.Store != nil {
				if _, err := os.Stat(a.Store.galleryJournal()); err == nil {
					return
				}
			}
			_ = handle.Remove(staged)
		}()
		if e = a.galleryMove(handle, base, staged, target, "create"); e != nil {
			fail(409, "上传失败，文件已存在或应用无写权限")
		}
	case "rename", "delete":
		verifySource := p.directory.mutationSource(handle, folder, name, p.relative, s(b, "action") == "rename")
		if s(b, "action") == "delete" {
			if s(b, "confirm") != name {
				fail(400, "请填写完整名称以确认删除")
			}
			for _, m := range st.Media {
				if s(m, "kind") == "folder" && within(absolute, filepath.Clean(s(m, "path"))) {
					fail(409, "文件夹已被客片记录引用，请先移除关联记录")
				}
			}
			if info, err := handle.Stat(target); err == nil && info.IsDir() {
				dir, err := openGalleryEntry(handle, target)
				must(err)
				entries, readErr := dir.ReadDir(1)
				dir.Close()
				if len(entries) > 0 || readErr != nil && readErr != io.EOF {
					fail(409, "删除失败；文件夹必须为空")
				}
			}
			if a.Store == nil {
				verifySource()
				e = handle.Remove(target)
			} else {
				verifySource()
				e = a.galleryMove(handle, base, target, filepath.Join(folderRel, ".lumotionflow-"+randomID(16)), "delete")
			}
			if e != nil {
				fail(409, "删除失败；文件夹必须为空，且应用需要删除权限")
			}
		} else {
			next := txt(b["newName"], 180, true)
			validGalleryName(next)
			destination := filepath.Join(folderRel, next)
			verifySource()
			if e = a.galleryMove(handle, base, target, destination, "rename"); e != nil {
				fail(409, "重命名失败，新名称可能已存在或应用无权限")
			}

			for _, m := range st.Media {
				if raw, ok := m["files"]; ok {
					oldBase := s(m, "path")
					for i, v := range arr(raw) {
						original := filepath.Join(oldBase, filepath.FromSlash(v.(string)))
						if within(absolute, original) && !within(absolute, oldBase) {
							tail, _ := filepath.Rel(absolute, original)
							updated, _ := filepath.Rel(oldBase, filepath.Join(folder, next, tail))
							arr(raw)[i] = filepath.ToSlash(updated)
						}
					}
				}
				if s(m, "kind") == "folder" && within(absolute, filepath.Clean(s(m, "path"))) {
					tail, _ := filepath.Rel(absolute, s(m, "path"))
					m["path"] = filepath.Join(folder, next, tail)
				}
			}
		}
	default:
		fail(400, "不支持的文件操作")
	}
}

func (a *App) galleryMove(scope *os.Root, root, source, target, kind string) error {
	verifyGalleryParent(scope, root)
	if a.Store == nil {
		return renameGalleryEntry(scope, source, target)
	}
	op := a.Store.prepareGalleryOperation(root, source, target, kind)
	if _, err := a.Store.fileTx.Exec("INSERT INTO app_file_commits(id) VALUES(?)", op.ID); err != nil {
		return err
	}
	if err := renameGalleryEntry(scope, source, target); err != nil {
		return err
	}
	return syncDirectory(filepath.Join(root, filepath.Dir(source)))
}
