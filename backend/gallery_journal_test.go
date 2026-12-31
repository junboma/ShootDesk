package main

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGalleryOperationsRollbackWhenCommitFails(t *testing.T) {
	for _, action := range []string{"mkdir", "upload", "rename", "delete"} {
		t.Run(action, func(t *testing.T) {
			f := newFixture(t)
			root := t.TempDir()
			f.app.DevUser = "admin"
			_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) { st.Settings["galleryRoot"] = root })
			if err != nil {
				t.Fatal(err)
			}
			original := filepath.Join(root, "original.png")
			must(os.WriteFile(original, []byte("original-content"), 0640))
			b := M{"action": action, "name": "original.png", "newName": "renamed.png", "confirm": "original.png"}
			if action == "mkdir" || action == "upload" {
				b["name"] = "new.png"
			}
			if action == "upload" {
				b["data"] = base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)))
			}
			before := f.snapshot()
			_, err = f.store.changeTx(fmt.Sprint(before.Revision), func(st *State, tx *sql.Tx) {
				f.app.galleryWrite(st, User{Role: "admin"}, b)
				// Deferred FK fails at Commit, after the filesystem mutation succeeded.
				_, e := tx.Exec("INSERT INTO booking_staff VALUES('missing-booking','missing-member')")
				must(e)
			})
			if err == nil {
				t.Fatal("expected commit failure")
			}
			data, e := os.ReadFile(original)
			if e != nil || string(data) != "original-content" {
				t.Fatalf("original not restored: %q %v", data, e)
			}
			entries, e := os.ReadDir(root)
			if e != nil || len(entries) != 1 {
				t.Fatalf("rollback left files: %v %v", entries, e)
			}
			if _, e = os.Stat(f.store.galleryJournal()); !os.IsNotExist(e) {
				t.Fatalf("journal not cleaned: %v", e)
			}
			eq(t, f.snapshot().Revision, before.Revision)
		})
	}
}

func TestGalleryJournalRecoversAfterRestart(t *testing.T) {
	for _, kind := range []string{"create", "rename", "delete"} {
		for _, committed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/committed=%v", kind, committed), func(t *testing.T) {
				dir, root := t.TempDir(), t.TempDir()
				store, err := openStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				source, target := "old.png", "new.png"
				if kind == "create" {
					source = ".lumotionflow-stage"
				}
				if kind == "delete" {
					target = ".lumotionflow-trash"
				}
				must(os.WriteFile(filepath.Join(root, source), []byte("photo"), 0640))
				store.fileRevision = 1
				op := store.prepareGalleryOperation(root, source, target, kind)
				must(os.Rename(filepath.Join(root, source), filepath.Join(root, target)))
				if committed {
					_, err = store.db.Exec("INSERT INTO app_file_commits VALUES(?)", op.ID)
					if err != nil {
						t.Fatal(err)
					}
				}
				store.db.Close()
				store, err = openStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer store.db.Close()
				entries, e := os.ReadDir(root)
				if e != nil {
					t.Fatal(e)
				}
				expected := ""
				if committed && kind != "delete" {
					expected = target
				}
				if !committed && kind != "create" {
					expected = source
				}
				if expected == "" {
					if len(entries) != 0 {
						t.Fatal(entries)
					}
				} else {
					if len(entries) != 1 || entries[0].Name() != expected {
						t.Fatal(entries)
					}
				}
				if err = store.recoverGalleryOperation(); err != nil {
					t.Fatal("recovery is not idempotent", err)
				}
			})
		}
	}
}

func TestGalleryRecoveryDoesNotOverwriteExternalChanges(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	root := t.TempDir()
	must(os.WriteFile(filepath.Join(root, "old.png"), []byte("photo"), 0640))
	store.fileRevision = 1
	store.prepareGalleryOperation(root, "old.png", "new.png", "rename")
	must(os.Rename(filepath.Join(root, "old.png"), filepath.Join(root, "new.png")))
	must(os.WriteFile(filepath.Join(root, "new.png"), []byte("external-modification-longer"), 0640))
	if store.recoverGalleryOperation() == nil {
		t.Fatal("modified file should require manual recovery")
	}
	data, err := os.ReadFile(filepath.Join(root, "new.png"))
	if err != nil || string(data) != "external-modification-longer" {
		t.Fatal("external content overwritten")
	}
}

func TestGalleryCommittedDirectoryLifecycle(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	f.app.DevUser = "admin"
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) { st.Settings["galleryRoot"] = root })
	must(err)
	for _, body := range []M{
		{"action": "mkdir", "name": "first"},
		{"action": "rename", "name": "first", "newName": "second"},
		{"action": "delete", "name": "second", "confirm": "second"},
	} {
		_, err = f.store.changeTx(fmt.Sprint(f.snapshot().Revision), func(st *State, _ *sql.Tx) { f.app.galleryWrite(st, User{Role: "admin"}, body) })
		if err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(f.store.galleryJournal()); !os.IsNotExist(err) {
			t.Fatal("journal retained after successful commit", err)
		}
	}
	entries, err := os.ReadDir(root)
	must(err)
	eq(t, len(entries), 0)
}

func TestUnrecoverableGalleryDoesNotDisableBusiness(t *testing.T) {
	for _, mode := range []string{"offline", "external-change"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			f.app.DevUser = "admin"
			base := t.TempDir()
			root := filepath.Join(base, "photos")
			must(os.Mkdir(root, 0750))
			_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) { st.Settings["galleryRoot"] = root })
			must(err)
			must(os.WriteFile(filepath.Join(root, "old.png"), []byte("original"), 0640))
			f.store.fileRevision = 1
			f.store.prepareGalleryOperation(root, "old.png", "new.png", "rename")
			must(os.Rename(filepath.Join(root, "old.png"), filepath.Join(root, "new.png")))
			if mode == "offline" {
				must(os.Rename(root, filepath.Join(base, "offline")))
			} else {
				must(os.WriteFile(filepath.Join(root, "new.png"), []byte("external-modification-longer"), 0640))
			}
			dir := f.store.dir
			must(f.store.db.Close())
			reopened, err := openStore(dir)
			if err != nil {
				t.Fatal("gallery issue must not stop startup", err)
			}
			t.Cleanup(func() { reopened.db.Close() })
			f.store = reopened
			f.app.Store = reopened
			state := f.req("admin", "state", "GET", nil, nil)
			f.status(state, 200)
			if !yes(obj(state.body["galleryRecovery"]), "blocked") {
				t.Fatal("missing admin recovery warning")
			}
			if f.req("alice", "state", "GET", nil, nil).body["galleryRecovery"] != nil {
				t.Fatal("internal recovery state leaked")
			}
			f.status(f.req("alice", "bookings", "POST", f.booking("alice", nil), nil), 200)
			f.status(f.req("admin", "customers", "POST", M{"name": "正常客户", "wechat": "test-customer"}, nil), 200)
			f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "杭州"}, nil), 200)
			f.status(f.req("admin", "gallery-files", "POST", M{"action": "mkdir", "name": "blocked"}, nil), 409)
			f.status(f.req("admin", "settings", "PATCH", M{"galleryRoot": base}, nil), 409)
			f.status(f.req("alice", "gallery-recovery/retry", "POST", M{}, nil), 403)
			r := f.req("admin", "gallery-recovery/retry", "POST", M{}, nil)
			f.status(r, 200)
			if !yes(r.body, "blocked") {
				t.Fatal("unsafe recovery accepted")
			}
			if _, err = os.Stat(f.store.galleryJournal()); err != nil {
				t.Fatal("recovery journal lost", err)
			}
			if mode == "offline" {
				must(os.Rename(filepath.Join(base, "offline"), root))
				f.status(f.req("admin", "settings", "PATCH", M{"amapCity": "上海"}, nil), 200)
				if !yes(f.store.galleryRecoveryStatus(false), "blocked") {
					t.Fatal("ordinary save retried a blocked filesystem")
				}
				r = f.req("admin", "gallery-recovery/retry", "POST", M{}, nil)
				f.status(r, 200)
				if yes(r.body, "blocked") {
					t.Fatal("restored mount did not recover")
				}
				f.status(f.req("admin", "gallery-files", "POST", M{"action": "mkdir", "name": "allowed"}, nil), 200)
				data, err := os.ReadFile(filepath.Join(root, "old.png"))
				must(err)
				eq(t, string(data), "original")
			} else {
				data, err := os.ReadFile(filepath.Join(root, "new.png"))
				must(err)
				eq(t, string(data), "external-modification-longer")
			}
		})
	}
}
