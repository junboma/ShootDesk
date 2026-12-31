package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallationAuthorizationSelectedBeforeDefaultShare(t *testing.T) {
	t.Setenv("wizard_gallery_root", "")
	selected, other, share := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", selected+string(os.PathListSeparator)+other+string(os.PathListSeparator)+selected)
	t.Setenv("TRIM_DATA_SHARE_PATHS", share)
	eq(t, installationGalleryRoot(), selected)
	eq(t, systemGalleryRoots(), []string{selected, other, share})
	f := newFixture(t)
	must(f.store.applyInstallationGallery(installationGalleryRoot()))
	eq(t, s(f.snapshot().Settings, "galleryRoot"), selected)
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	eq(t, installationGalleryRoot(), share)
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	eq(t, installationGalleryRoot(), "")
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "relative"+string(os.PathListSeparator)+string(filepath.Separator))
	eq(t, installationGalleryRoot(), "")
}

func TestLegacyWizardRootIsIgnoredAndSavedSelectionPreserved(t *testing.T) {
	selected, share := t.TempDir(), t.TempDir()
	t.Setenv("wizard_gallery_root", "../invalid-old-value")
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", share)
	eq(t, installationGalleryRoot(), share)
	f := newFixture(t)
	must(f.store.applyInstallationGallery(installationGalleryRoot()))
	current := f.snapshot()
	_, err := f.store.change(fmt.Sprint(current.Revision), func(next *State) { next.Settings["galleryRoot"] = selected })
	must(err)
	must(f.store.applyInstallationGallery(installationGalleryRoot()))
	eq(t, s(f.snapshot().Settings, "galleryRoot"), selected)
}

func TestWizardGalleryRootDoesNotGrantAccess(t *testing.T) {
	a, st, u, selected := galleryFixture(t)
	share := t.TempDir()
	a.DevUser = ""
	t.Setenv("wizard_gallery_root", selected)
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", share)
	granted := false
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			if granted {
				return M{"paths": []any{selected}}
			}
			return M{"paths": []any{}}
		}
		rows := []any{}
		for _, path := range arr(data["path"]) {
			rows = append(rows, M{"path": path, "readable": true})
		}
		return rows
	}
	eq(t, installationGalleryRoot(), share)
	eq(t, systemGalleryRoots(), []string{share})
	if err := catch(func() { a.galleryRoot(*st, u) }); err == nil {
		t.Fatal("typing a wizard root must not authorize the directory")
	}
	granted = true
	eq(t, a.galleryRoot(*st, u), selected)
}

func TestSystemAuthorizedDirectoryStillRequiresUserACL(t *testing.T) {
	a, st, user, root := galleryFixture(t)
	a.DevUser = ""
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", root)
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	readable := true
	granted := true
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			if granted {
				return M{"paths": []any{root}}
			}
			return M{"paths": []any{}}
		}
		rows := []any{}
		for _, path := range arr(data["path"]) {
			rows = append(rows, M{"path": path, "readable": readable, "writable": false, "deletable": false})
		}
		return rows
	}
	eq(t, a.sharedRoots(), []string{root})
	eq(t, a.galleryRoot(*st, user), root)
	readable = false
	if err := catch(func() { a.galleryRoot(*st, user) }); err == nil {
		t.Fatal("system authorization bypassed user ACL")
	}
	readable = true
	granted = false
	if err := catch(func() { a.galleryRoot(*st, user) }); err == nil {
		t.Fatal("removed system authorization still permitted")
	}
}

func TestInstallationGalleryPreservesApplicationChoices(t *testing.T) {
	f := newFixture(t)
	root, chosen := t.TempDir(), t.TempDir()
	if err := f.store.applyInstallationGallery(root); err != nil {
		t.Fatal(err)
	}
	eq(t, f.snapshot().Settings["galleryRoot"], root)
	current := f.snapshot()
	_, err := f.store.change(fmt.Sprint(current.Revision), func(st *State) { st.Settings["galleryRoot"] = chosen })
	must(err)
	if err = f.store.applyInstallationGallery(root); err != nil {
		t.Fatal(err)
	}
	if err = f.store.applyInstallationGallery(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	eq(t, f.snapshot().Settings["galleryRoot"], chosen)
}

func TestInstallationGalleryUpgradeKeepsExistingRoot(t *testing.T) {
	f := newFixture(t)
	existing := t.TempDir()
	current := f.snapshot()
	if _, err := f.store.change(fmt.Sprint(current.Revision), func(st *State) { st.Settings["galleryRoot"] = existing }); err != nil {
		t.Fatal(err)
	}
	if err := f.store.applyInstallationGallery(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	eq(t, f.snapshot().Settings["galleryRoot"], existing)
	if err := f.store.applyInstallationGallery("../relative"); err == nil {
		t.Fatal("relative root accepted")
	}
	if err := f.store.applyInstallationGallery(string(filepath.Separator)); err == nil {
		t.Fatal("filesystem root accepted")
	}
	eq(t, f.snapshot().Settings["galleryRoot"], existing)
}

func TestSystemShareStillRequiresUserACL(t *testing.T) {
	a, st, user, root := galleryFixture(t)
	a.DevUser = ""
	t.Setenv("TRIM_DATA_SHARE_PATHS", root)
	a.FileAPI = func(method string, data M) any {
		if method == "trim.file.getSharedAccessibleFolders" {
			return M{"paths": []any{}}
		}
		rows := []any{}
		for _, path := range arr(data["path"]) {
			rows = append(rows, M{"path": path, "readable": false, "writable": false})
		}
		return rows
	}
	eq(t, a.sharedRoots(), []string{root})
	if got := galleryStatus(a, st, user, M{"action": "mkdir", "name": "denied"}); got != 403 {
		t.Fatalf("status %d, want 403", got)
	}
}
