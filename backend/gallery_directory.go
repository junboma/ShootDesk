package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// A galleryDirectory is owned by one request (or one write transaction). It is
// never stored on App and never survives upload preflight into final commit.
// Its scope is private: readers consume checked handles and filtered entries.
type galleryDirectory struct {
	app        *App
	user       User
	root, base string
	scope      *os.Root
	selection  []any
	limited    bool
}

type galleryLocation struct {
	root, base string
	selection  []any
	limited    bool
}

func (a *App) resolveGalleryLocation(st State, u User, mediaID, directory string, writing bool) galleryLocation {
	root := a.galleryRoot(st, u)
	location := galleryLocation{root: root, base: root}
	if directory != "" {
		if !manages(u) || mediaID != "" || writing {
			fail(403, "仅管理员和统筹可浏览自动识别的文件夹客片")
		}
		if directory == "." || strings.ContainsAny(directory, "\\:\x00") || path.Clean(directory) != directory || strings.HasPrefix(directory, "/") || directory == ".." || strings.HasPrefix(directory, "../") {
			fail(400, "客片文件夹名称无效")
		}
		location.base = checkedPath(root, filepath.Join(root, filepath.FromSlash(directory)))
	} else if mediaID != "" {
		m := item(st.Media, mediaID)
		if !mediaAccess(st, u, m) && (writing || s(m, "purpose") != "sample") {
			fail(403, "无权访问此组客片")
		}
		if s(m, "kind") != "folder" {
			fail(400, "此记录尚未关联文件夹")
		}
		location.base = checkedPath(root, s(m, "path"))
		if raw, ok := m["files"]; ok {
			location.selection = arr(raw)
			location.limited = true
		}
	} else if !manages(u) {
		fail(403, "仅管理员和统筹可浏览根文件夹")
	}
	return location
}

func (a *App) openGalleryDirectory(st State, u User, mediaID, directory string) *galleryDirectory {
	return a.openGalleryLocation(u, a.resolveGalleryLocation(st, u, mediaID, directory, false), true)
}

func (a *App) validateGalleryMedia(st State, u User, fields M) {
	root := a.galleryRoot(st, u)
	location := galleryLocation{root: root, base: checkedPath(root, s(fields, "path"))}
	if raw, ok := fields["files"]; ok {
		location.selection = arr(raw)
		location.limited = true
	}
	d := a.openGalleryLocation(u, location, true)
	defer d.Close()
	for _, raw := range location.selection {
		f := d.open(raw.(string), false)
		f.Close()
	}
}

func (a *App) galleryRootChoices(u User) []string {
	paths := a.sharedRoots()
	readable := a.acl(u, paths)
	visible := []string{}
	for _, p := range paths {
		if readable[p] {
			visible = append(visible, p)
		}
	}
	return visible
}

func (a *App) openGalleryLocation(u User, location galleryLocation, readable bool) *galleryDirectory {
	anchor, err := openGalleryRoot(location.root)
	if err != nil {
		galleryFilesystemFailure("root-open", err)
	}
	defer anchor.Close()
	scope, err := openGallerySubRoot(anchor, mustRelative(location.root, location.base))
	if err != nil {
		galleryFilesystemFailure("album-open", err)
	}
	d := &galleryDirectory{app: a, user: u, root: location.root, base: location.base, scope: scope, selection: location.selection, limited: location.limited}
	accepted := false
	defer func() {
		if !accepted {
			d.Close()
		}
	}()
	if readable {
		f := d.open(".", true)
		f.Close()
	}
	accepted = true
	return d
}

// A filesystem error is not evidence that fnOS revoked an application grant.
// Log only the operation and native code, never NAS paths or user data.
func galleryFilesystemFailure(operation string, err error) {
	var errno syscall.Errno
	errors.As(err, &errno)
	log.Printf("[gallery-filesystem] operation=%s errno=%d permission=%t missing=%t", operation, errno, os.IsPermission(err), os.IsNotExist(err))
	status := 503
	if os.IsPermission(err) {
		status = 403
	} else if os.IsNotExist(err) {
		status = 404
	}
	fail(status, "应用无法打开客片目录，请检查目录权限、挂载状态及应用日志")
}

func (d *galleryDirectory) Close() {
	if d.scope != nil {
		d.scope.Close()
		d.scope = nil
	}
}

func (d *galleryDirectory) allows(relative string, directory bool) bool {
	if !filepath.IsLocal(relative) {
		return false
	}
	for _, part := range strings.Split(filepath.Clean(relative), string(filepath.Separator)) {
		if isGalleryInternal(part) {
			return false
		}
	}
	return !d.limited || directory && filepath.Clean(relative) == "." || selectedGalleryPath(d.selection, relative, directory)
}

func (d *galleryDirectory) accessPaths(relative string) []string {
	paths := []string{}
	for part := filepath.Clean(relative); ; part = filepath.Dir(part) {
		paths = append(paths, filepath.Join(d.base, part))
		if part == "." {
			break
		}
	}
	return paths
}

// Open first, check the user's current ACL, then compare the path with the
// pinned object. Callers cannot accidentally serve a file checked under another path.
func (d *galleryDirectory) open(relative string, directory bool) *os.File {
	if d.scope == nil {
		fail(403, "客片目录访问已结束，请重新打开")
	}
	relative = filepath.Clean(filepath.FromSlash(relative))
	if !filepath.IsLocal(relative) || !directory && !d.allows(relative, false) {
		fail(403, "此文件或目录不在客片选择范围内")
	}
	checkedPath(d.base, filepath.Join(d.base, relative))
	f, err := openGalleryEntry(d.scope, relative)
	if err != nil {
		fail(403, "文件或目录已变化、为链接或不可读，请刷新后重试")
	}
	accepted := false
	defer func() {
		if !accepted {
			f.Close()
		}
	}()
	info, err := f.Stat()
	if err != nil || directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
		fail(403, "文件或目录类型不正确")
	}
	paths := d.accessPaths(relative)
	allowed := d.app.acl(d.user, paths)
	for _, p := range paths {
		if !allowed[p] {
			fail(403, "当前飞牛用户无权读取此文件或目录")
		}
	}
	current, err := d.current(relative)
	if err != nil {
		fail(403, "文件或目录在权限检查期间已变化，请刷新后重试")
	}
	defer current.Close()
	after, err := current.Stat()
	if err != nil || !os.SameFile(info, after) {
		fail(409, "文件或目录在权限检查期间已变化，请刷新后重试")
	}
	accepted = true
	return f
}

// The ACL adapter checks absolute NAS paths. Reopen that current path after
// the query as well, rather than comparing only within a possibly renamed scope.
func (d *galleryDirectory) current(relative string) (*os.File, error) {
	scope, err := openGalleryRoot(d.base)
	if err != nil {
		return nil, err
	}
	defer scope.Close()
	return openGalleryEntry(scope, relative)
}

// Descending projects the selection into the child directory. An empty
// projection stays explicitly empty, never becomes unrestricted.
func (d *galleryDirectory) child(relative string) *galleryDirectory {
	relative = filepath.Clean(filepath.FromSlash(relative))
	f := d.open(relative, true)
	defer f.Close()
	scope, err := openGallerySubRoot(d.scope, relative)
	if err != nil {
		fail(403, "客片子目录不可读")
	}
	accepted := false
	defer func() {
		if !accepted {
			scope.Close()
		}
	}()
	before, e1 := f.Stat()
	after, e2 := scope.Stat(".")
	if e1 != nil || e2 != nil || !os.SameFile(before, after) {
		fail(409, "客片子目录已变化，请刷新后重试")
	}
	selection := d.selection
	if d.limited && relative != "." {
		selection = []any{}
		base := filepath.Join(d.base, relative)
		for _, raw := range d.selection {
			name, _ := raw.(string)
			full := filepath.Join(d.base, filepath.FromSlash(name))
			if within(base, full) {
				selection = append(selection, filepath.ToSlash(mustRelative(base, full)))
			}
		}
	}
	accepted = true
	return &galleryDirectory{app: d.app, user: d.user, root: d.root, base: filepath.Join(d.base, relative), scope: scope, selection: selection, limited: d.limited}
}

// Inventory/cover scans skip unreadable entries but propagate platform outages.
// At most 32 pinned files are held while the batched ACL adapter is called.
func (d *galleryDirectory) inspectFiles(names []string, visit func(string, *os.File, os.FileInfo) bool) {
	for start := 0; start < len(names); start += 32 {
		stop := false
		func() {
			type pinned struct {
				name string
				file *os.File
				info os.FileInfo
			}
			files := []pinned{}
			defer func() {
				for _, p := range files {
					p.file.Close()
				}
			}()
			paths := []string{}
			for _, name := range names[start:min(start+32, len(names))] {
				if !d.allows(name, false) || galleryMIME(name) == "" {
					continue
				}
				f, err := openGalleryEntry(d.scope, name)
				if err != nil {
					continue
				}
				info, err := f.Stat()
				if err != nil || !info.Mode().IsRegular() || !gallerySizeOK(name, info.Size()) {
					f.Close()
					continue
				}
				files = append(files, pinned{name, f, info})
				paths = append(paths, d.accessPaths(name)...)
			}
			allowed := d.app.acl(d.user, paths)
			currentScope, err := openGalleryRoot(d.base)
			if err != nil {
				return
			}
			defer currentScope.Close()
			for _, p := range files {
				readable := true
				for _, path := range d.accessPaths(p.name) {
					if !allowed[path] {
						readable = false
						break
					}
				}
				if !readable {
					continue
				}
				current, err := openGalleryEntry(currentScope, p.name)
				if err != nil {
					continue
				}
				info, err := current.Stat()
				current.Close()
				if err != nil || !os.SameFile(p.info, info) {
					continue
				}
				if !visit(p.name, p.file, p.info) {
					stop = true
					return
				}
			}
		}()
		if stop {
			return
		}
	}
}

func (d *galleryDirectory) scan(relative string, limit int) (entries []os.DirEntry, err error) {
	caught := catch(func() { f := d.open(relative, true); defer f.Close(); entries, err = f.ReadDir(limit) })
	if caught != nil {
		if e, ok := caught.(appError); !ok || e.Status >= 500 {
			panic(caught)
		}
		err = caught
	}
	return
}

func (d *galleryDirectory) page(relative string, offset, size int) ([]M, int) {
	if offset < 0 || offset > 100000 || size < 1 || size > 200 {
		fail(400, "分页参数无效")
	}
	relative = filepath.Clean(filepath.FromSlash(relative))
	f := d.open(relative, true)
	defer f.Close()
	for remaining := offset; remaining > 0; {
		skipped, err := f.ReadDir(min(remaining, 200))
		remaining -= len(skipped)
		if err == io.EOF {
			return []M{}, 0
		}
		if err != nil {
			fail(400, "读取目录失败")
		}
		if len(skipped) == 0 {
			return []M{}, 0
		}
	}
	entries, err := f.ReadDir(size + 1)
	if err != nil && err != io.EOF {
		fail(400, "读取目录失败")
	}
	next := 0
	if len(entries) > size {
		entries = entries[:size]
		next = offset + size
	}
	type candidate struct {
		name, relative string
		info           os.FileInfo
	}
	candidates := []candidate{}
	paths := []string{}
	for _, entry := range entries {
		name := filepath.Join(relative, entry.Name())
		if !d.allows(name, entry.IsDir()) || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() && galleryMIME(entry.Name()) == "" {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.IsDir() && (!info.Mode().IsRegular() || !gallerySizeOK(name, info.Size())) {
			continue
		}
		candidates = append(candidates, candidate{entry.Name(), name, info})
		paths = append(paths, d.accessPaths(name)...)
	}
	allowed := d.app.acl(d.user, paths)
	currentScope, err := openGalleryRoot(d.base)
	if err != nil {
		fail(409, "客片目录在权限检查期间已变化，请刷新后重试")
	}
	defer currentScope.Close()
	result := []M{}
	for _, c := range candidates {
		readable := true
		for _, p := range d.accessPaths(c.relative) {
			if !allowed[p] {
				readable = false
				break
			}
		}
		if !readable {
			continue
		}
		current, err := currentScope.Lstat(c.relative)
		if err != nil || !os.SameFile(c.info, current) {
			continue
		}
		result = append(result, M{"name": c.name, "directory": c.info.IsDir(), "size": c.info.Size(), "version": fmt.Sprintf("%x-%x", c.info.Size(), c.info.ModTime().UnixNano())})
	}
	return result, next
}

// Prepare the parent for a mutation, with a fresh writable ACL and a pinned
// directory identity. It deliberately does not apply curated-file filtering:
// upload/mkdir may add items, whereas destructive actions check the source.
func (d *galleryDirectory) writableParent(relative string) (*os.Root, string) {
	if filepath.IsAbs(relative) {
		fail(400, "子目录无效")
	}
	folder := checkedPath(d.base, filepath.Join(d.base, filepath.FromSlash(relative)))
	before, err := os.Lstat(folder)
	if err != nil || !before.IsDir() {
		fail(403, "文件操作的目标目录不可用")
	}
	if !d.app.fileACL(d.user, []string{folder}, "writable")[folder] {
		fail(403, "当前飞牛用户无权写入此文件夹，请检查目录授权和文件权限")
	}
	parent, err := openGalleryRoot(folder)
	if err != nil {
		fail(403, "文件操作目录已变化，请刷新后重试")
	}
	after, err := parent.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		parent.Close()
		fail(409, "文件操作目录在权限检查期间已变化，请刷新后重试")
	}
	return parent, folder
}

func within(root, path string) bool {
	rel, e := filepath.Rel(root, path)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
func checkedPath(root, path string) string {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		fail(400, "请选择完整的文件夹路径")
	}
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	// The root itself and its ancestors must not redirect outside the authorized tree.
	for current := root; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			fail(404, "根文件夹不存在或无权读取")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			fail(403, "不支持链接文件或目录")
		}
		if filepath.Dir(current) == current {
			break
		}
	}
	if !within(root, path) {
		fail(403, "只能操作已配置根文件夹中的内容")
	}
	realRoot, e := filepath.EvalSymlinks(root)
	if e != nil {
		fail(404, "根文件夹不存在或无权读取")
	}
	realPath, e := filepath.EvalSymlinks(path)
	if e != nil {
		fail(404, "文件夹或图片不存在")
	}
	if !within(realRoot, realPath) {
		fail(403, "不能通过链接访问根文件夹以外的内容")
	}
	// Reject symlink components, including links that currently resolve inside the root.
	rel, _ := filepath.Rel(root, path)
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if isGalleryInternal(part) {
			fail(403, "系统暂存文件不可直接访问")
		}
	}
	current := root
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			current = filepath.Join(current, part)
			info, e := os.Lstat(current)
			if e != nil || info.Mode()&os.ModeSymlink != 0 {
				fail(403, "不支持链接文件或目录")
			}
		}
	}
	return path
}
func (a *App) galleryRoot(st State, u User) string {
	root := s(st.Settings, "galleryRoot")
	if root == "" {
		fail(409, "请先在设置与备份中配置客片根文件夹")
	}
	root = filepath.Clean(root)
	if a.DevUser == "" {
		allowed := false
		for _, r := range a.sharedRoots() {
			if within(r, root) {
				allowed = true
			}
		}
		if !allowed {
			fail(403, "根文件夹尚未授权或授权已撤销")
		}
	}
	root = checkedPath(root, root)
	if !a.acl(u, []string{root})[root] {
		fail(403, "当前飞牛用户无权读取根文件夹")
	}
	return root
}
func (a *App) validateGalleryRoot(root string, u User) {
	if root == "" {
		return
	}
	d := a.openGalleryDirectory(State{Settings: M{"galleryRoot": root}}, u, "", "")
	d.Close()
}

// An explicit empty selection stays empty; a missing files field means the full folder.
func gallerySelection(raw any) []any {
	values, ok := raw.([]any)
	if !ok || len(values) > 1000 {
		fail(400, "请选择最多 1000 张照片")
	}
	files := []any{}
	seen := map[string]bool{}
	for _, v := range values {
		name := txt(v, 2000, true)
		if strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") || galleryMIME(name) == "" {
			fail(400, "照片选择包含无效路径或格式")
		}
		if !seen[name] {
			files = append(files, name)
			seen[name] = true
		}
	}
	return files
}
func selectedGalleryPath(files []any, relative string, directory bool) bool {
	relative = filepath.ToSlash(filepath.Clean(relative))
	for _, v := range files {
		name, _ := v.(string)
		if name == relative || directory && strings.HasPrefix(name, relative+"/") {
			return true
		}
	}
	return false
}

// Internal staging and trash entries are never public.
func isGalleryInternal(name string) bool {
	// Imported folders may contain recovery entries left by the prior app.
	return strings.HasPrefix(name, ".lumotionflow-") || strings.HasPrefix(name, ".shootdesk-")
}
