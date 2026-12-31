//go:build !linux

package main

import (
	"os"
	"runtime"
)

// Local preview fallback. Production fnOS uses atomic RENAME_NOREPLACE.
func renameGalleryEntry(root *os.Root, oldName, newName string) error {
	info, e := root.Stat(oldName)
	if e != nil {
		return e
	}
	if info.IsDir() {
		e = root.Mkdir(newName, 0750)
	} else {
		var f *os.File
		f, e = root.OpenFile(newName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e == nil {
			e = f.Close()
		}
	}
	if e != nil {
		return e
	}
	if info.IsDir() && runtime.GOOS == "windows" {
		if e = root.Remove(newName); e != nil {
			return e
		}
	}
	if e = root.Rename(oldName, newName); e != nil {
		_ = root.Remove(newName)
	}
	return e
}
