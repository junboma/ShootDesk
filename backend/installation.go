package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Both lists are injected by fnOS, never accepted from an HTTP request. Shares
// are system-created; accessible paths were selected in system authorization.
// User ACL and filesystem confinement are still checked on every operation.
func systemDirectoryPaths(key string) []string {
	paths := []string{}
	seen := map[string]bool{}
	for _, path := range filepath.SplitList(os.Getenv(key)) {
		if filepath.IsAbs(path) && !strings.ContainsAny(path, "\r\n\x00") {
			clean := filepath.Clean(path)
			if clean != string(filepath.Separator) && !seen[clean] {
				paths = append(paths, clean)
				seen[clean] = true
			}
		}
	}
	return paths
}
func installationShares() []string { return systemDirectoryPaths("TRIM_DATA_SHARE_PATHS") }
func installationAuthorizedPaths() []string {
	return systemDirectoryPaths("TRIM_DATA_ACCESSIBLE_PATHS")
}
func installationGalleryRoot() string {
	// Folder configuration is managed inside the application, not the installer.
	for _, paths := range [][]string{installationAuthorizedPaths(), installationShares()} {
		if len(paths) > 0 {
			return paths[0]
		}
	}
	return ""
}

func systemGalleryRoots() []string {
	roots := []string{}
	seen := map[string]bool{}
	for _, paths := range [][]string{installationAuthorizedPaths(), installationShares()} {
		for _, path := range paths {
			if !seen[path] {
				roots = append(roots, path)
				seen[path] = true
			}
		}
	}
	return roots
}

func (store *Store) applyInstallationGallery(root string) error {
	// Keep the previous root until an outstanding operation has been recovered.
	if yes(store.galleryRecoveryStatus(false), "blocked") {
		return nil
	}
	if root == "" {
		return nil
	}
	if !filepath.IsAbs(root) || filepath.Clean(root) == string(filepath.Separator) || len(root) > 2000 || strings.ContainsAny(root, "\r\n\x00") {
		return fmt.Errorf("客片根文件夹必须是有效的完整目录路径")
	}
	root = filepath.Clean(root)
	st, err := store.snapshot()
	if err != nil {
		return err
	}
	// A directory selected in the application remains selected on restart.
	if s(st.Settings, "galleryRoot") != "" {
		return nil
	}
	_, err = store.change(fmt.Sprint(st.Revision), func(next *State) { next.Settings["galleryRoot"] = root })
	return err
}
