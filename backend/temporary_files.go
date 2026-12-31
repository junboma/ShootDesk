package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Call once before listeners/workers start, when no live operation owns these
// files. Only known private scratch directories are visited, never NAS roots or
// .lumotionflow-* entries governed by the gallery recovery journal.
func cleanupPrivateScratch(data string) error {
	for directory, prefixes := range map[string][]string{
		"upload-staging": {"image-"},
		"gallery-cache":  {".media-source-", ".media-output-", ".gpu-image-", ".save-"},
	} {
		path := filepath.Join(data, directory)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("私有暂存目录无效: %s", directory)
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			// Avoid racing another still-running instance or a recent restart.
			// Current workers have a 15-minute deadline; retain a full day of grace.
			if time.Since(info.ModTime()) < 24*time.Hour {
				continue
			}
			for _, prefix := range prefixes {
				if strings.HasPrefix(entry.Name(), prefix) {
					if err := os.Remove(filepath.Join(path, entry.Name())); err != nil {
						return err
					}
					break
				}
			}
		}
	}
	return nil
}
