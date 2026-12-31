//go:build !linux

package main

import (
	"os"
	"path/filepath"
	"strings"
)

func openGalleryRoot(path string) (*os.Root, error) {
	checkedPath(path, path)
	return os.OpenRoot(path)
}

func openGallerySubRoot(root *os.Root, relative string) (*os.Root, error) {
	f, err := openGalleryEntry(root, relative)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return root.OpenRoot(relative)
}

// Local development only. Production Linux uses component-wise O_NOFOLLOW.
func openGalleryEntry(root *os.Root, relative string) (*os.File, error) {
	if !filepath.IsLocal(relative) {
		return nil, os.ErrPermission
	}
	current := "."
	for _, part := range strings.Split(filepath.Clean(relative), string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, os.ErrPermission
		}
	}
	return root.Open(relative)
}

// Local development fallback; verify identity before transferring a new handle.
func duplicateGalleryFile(source *os.File) (*os.File, error) {
	file, err := os.Open(source.Name())
	if err != nil {
		return nil, err
	}
	before, e1 := source.Stat()
	after, e2 := file.Stat()
	if e1 != nil || e2 != nil || !os.SameFile(before, after) {
		file.Close()
		return nil, os.ErrPermission
	}
	return file, nil
}
