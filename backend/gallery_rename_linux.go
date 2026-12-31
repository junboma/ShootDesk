//go:build linux

package main

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

// Rename atomically without replacing any destination, using a confined directory handle.
func renameGalleryEntry(root *os.Root, oldName, newName string) error {
	dir, e := openGalleryEntry(root, filepath.Dir(oldName))
	if e != nil {
		return e
	}
	defer dir.Close()
	// Both names are immediate children of the same already-open directory.
	return unix.Renameat2(int(dir.Fd()), filepath.Base(oldName), int(dir.Fd()), filepath.Base(newName), unix.RENAME_NOREPLACE)
}
