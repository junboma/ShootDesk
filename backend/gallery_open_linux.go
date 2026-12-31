//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func openGalleryRoot(path string) (*os.Root, error) {
	if !filepath.IsAbs(path) {
		return nil, os.ErrPermission
	}
	anchor, err := os.OpenRoot("/")
	if err != nil {
		return nil, err
	}
	defer anchor.Close()
	return openGallerySubRoot(anchor, strings.TrimPrefix(filepath.Clean(path), "/"))
}

func openGallerySubRoot(root *os.Root, relative string) (*os.Root, error) {
	if relative == "" {
		relative = "."
	}
	dir, err := openGalleryEntry(root, relative)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	// /proc refers to our already-pinned descriptor, never a caller's link.
	return os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()))
}

// Each component is opened relative to its pinned parent. O_NOFOLLOW applies
// at every step, including links that resolve inside the authorized root.
func openGalleryEntry(root *os.Root, relative string) (*os.File, error) {
	if !filepath.IsLocal(relative) {
		return nil, os.ErrPermission
	}
	parent, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(filepath.Clean(relative), string(filepath.Separator))
	for i, part := range parts {
		flags := unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK
		if i < len(parts)-1 {
			// Traversing an ancestor needs search permission, not permission to
			// list that directory. fnOS can grant only the selected child.
			flags = unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW
		}
		fd, err := unix.Openat(int(parent.Fd()), part, flags, 0)
		parent.Close()
		if err != nil {
			return nil, err
		}
		parent = os.NewFile(uintptr(fd), part)
	}
	info, err := parent.Stat()
	if err != nil {
		parent.Close()
		return nil, err
	}
	if info.IsDir() {
		// NewFile alone does not mark a directory as Root-backed. ReadDir's
		// lazy DirEntry.Info could then stat its short display name relative to
		// the process cwd. Return a Go Root file so metadata stays descriptor-
		// relative and is materialized before a directory handle is closed.
		directory, err := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", parent.Fd()))
		parent.Close()
		if err != nil {
			return nil, err
		}
		defer directory.Close()
		return directory.Open(".")
	}
	return parent, nil
}

// The worker receives the exact already-checked object, not a pathname reopened
// after authorization. Opening our own descriptor gives an independent offset.
func duplicateGalleryFile(source *os.File) (*os.File, error) {
	return os.Open(fmt.Sprintf("/proc/self/fd/%d", source.Fd()))
}
