package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestorePreservesIncompleteCurrentAttachments(t *testing.T) {
	for _, damage := range []string{"missing", "corrupt", "shared-corrupt"} {
		t.Run(damage, func(t *testing.T) {
			f := newFixture(t)
			old := f.req("admin", "backup", "GET", nil, nil)
			f.status(old, 200)
			f.status(f.req("alice", "customers", "POST", M{"name": "customer", "phone": "1", "avatar": tinyPNG}, nil), 200)
			ref := obj(f.snapshot().Customers[0]["avatar"])
			available, err := base64.StdEncoding.DecodeString(strings.SplitN(tinyPNG, ",", 2)[1])
			must(err)
			cover := "data:image/png;base64," + base64.StdEncoding.EncodeToString(append(available, 0))
			f.status(f.req("admin", "packages", "POST", packageData(M{"cover": cover}), nil), 200)
			if damage == "shared-corrupt" {
				old = f.req("admin", "backup", "GET", nil, nil)
				f.status(old, 200)
			}
			previous := filepath.Join(f.store.dir, "studio.pre-restore.json")
			must(os.WriteFile(previous, []byte("previous complete snapshot"), 0600))
			if damage == "missing" {
				must(os.Remove(f.app.Images.filename(s(ref, "id"))))
			} else {
				// Keep the length and format header intact to exercise the hash.
				corrupt := append([]byte{}, available...)
				corrupt[len(corrupt)-1] ^= 1
				must(os.WriteFile(f.app.Images.filename(s(ref, "id")), corrupt, 0600))
			}
			badExport := f.req("admin", "backup", "GET", nil, nil)
			if badExport.code == 200 || badExport.headers.Get("Content-Disposition") != "" {
				t.Fatal("damaged export advertised as a backup", badExport)
			}
			r := f.req("admin", "restore", "POST", M{"backup": old.body, "confirm": "恢复备份"}, nil)
			f.status(r, 200)
			if !strings.Contains(s(r.body, "warning"), "不完整") {
				t.Fatal("missing incomplete recovery warning", r.body)
			}
			prior, err := os.ReadFile(previous)
			must(err)
			eq(t, string(prior), "previous complete snapshot")
			paths, err := filepath.Glob(filepath.Join(f.store.dir, "studio.pre-restore.incomplete-*.json"))
			must(err)
			eq(t, len(paths), 1)
			raw, err := os.ReadFile(paths[0])
			must(err)
			var snapshot M
			must(json.Unmarshal(raw, &snapshot))
			eq(t, len(arr(snapshot["customers"])), 1)
			eq(t, len(arr(snapshot["missingOrDamagedImageIds"])), 1)
			eq(t, len(obj(snapshot["imageFiles"])), 1)
			expectError(t, 400, func() { validateBackup(snapshot) })
			if damage == "shared-corrupt" {
				eq(t, validStoredImage(ref, f.app.Images.read(ref)), true)
			} else {
				eq(t, len(f.snapshot().Customers), 0)
			}
		})
	}
}

func TestRestoreRejectsInvalidTargetAndSnapshotIOFailure(t *testing.T) {
	for _, fault := range []string{"target", "snapshot", "current-io"} {
		t.Run(fault, func(t *testing.T) {
			f := newFixture(t)
			f.status(f.req("alice", "customers", "POST", M{"name": "customer", "phone": "1", "avatar": tinyPNG}, nil), 200)
			backup := f.req("admin", "backup", "GET", nil, nil)
			f.status(backup, 200)
			before := f.snapshot()
			switch fault {
			case "target":
				backup.body["imageFiles"] = M{}
				must(os.Remove(f.app.Images.filename(s(obj(before.Customers[0]["avatar"]), "id"))))
			case "snapshot":
				must(os.Mkdir(filepath.Join(f.store.dir, "studio.pre-restore.json"), 0700))
			case "current-io":
				path := f.app.Images.filename(s(obj(before.Customers[0]["avatar"]), "id"))
				must(os.Remove(path))
				must(os.Mkdir(path, 0700))
			}
			r := f.req("admin", "restore", "POST", M{"backup": backup.body, "confirm": "恢复备份"}, nil)
			if r.code == 200 {
				t.Fatal("restore ignored a fatal validation or IO error")
			}
			eq(t, f.snapshot(), before)
			paths, err := filepath.Glob(filepath.Join(f.store.dir, "studio.pre-restore.incomplete-*.json"))
			must(err)
			eq(t, len(paths), 0)
		})
	}
}

func TestBackupExportExactRestoreEnvelopeBoundary(t *testing.T) {
	// Non-ASCII and HTML-sensitive characters exercise Encoder's actual wire
	// escaping, as well as the extra byte written for its trailing newline.
	backup := M{"padding": "<中文>&"}
	base := recoverableBackupJSON(backup)
	var request bytes.Buffer
	must(json.NewEncoder(&request).Encode(M{"backup": json.RawMessage(base), "confirm": "恢复备份"}))
	envelope := len(jsonText(M{"backup": M{}, "confirm": "恢复备份"})) - 2
	eq(t, request.Len(), len(base)+envelope)
	backup["padding"] = strings.Repeat("x", int(maxRestoreBytes)-envelope-len("{\"padding\":\"\"}\n"))
	data := recoverableBackupJSON(backup)
	eq(t, int64(len(data)+envelope), maxRestoreBytes)
	backup["padding"] = s(backup, "padding") + "x"
	expectError(t, 413, func() { recoverableBackupJSON(backup) })
}

func TestBackupHTTPRejectsOversizedExportBeforeAttachment(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		// Stored text contributes exactly as attachments do to the exported JSON.
		st.Settings["largeBackupRegression"] = strings.Repeat("x", int(maxRestoreBytes))
	})
	must(err)
	r := f.req("admin", "backup", "GET", nil, nil)
	f.status(r, 413)
	eq(t, r.headers.Get("Content-Disposition"), "")
	if len(r.raw) > 1024 || !json.Valid(r.raw) || !strings.Contains(s(r.body, "error"), "100 MiB") {
		t.Fatal("oversized backup produced a partial success response")
	}
}

func TestBackupSharedImageReferencesCheckMetadata(t *testing.T) {
	images := Images{dir: t.TempDir()}
	data := make([]byte, 2*1024*1024)
	copy(data, []byte{137, 80, 78, 71, 13, 10, 26, 10})
	ref := images.put("data:image/png;base64," + base64.StdEncoding.EncodeToString(data))
	st := emptyState()
	for i := 0; i < 1000; i++ {
		st.Packages = append(st.Packages, M{"cover": ref})
	}
	backup := images.backup(st)
	eq(t, len(obj(backup["imageFiles"])), 1)
	eq(t, len(checkedBackupImages(st, backup["imageFiles"])), 1)
	for _, changed := range []M{merge(ref, M{"size": n(ref, "size") - 1}), merge(ref, M{"mime": "image/jpeg"})} {
		st.Packages[len(st.Packages)-1] = M{"cover": changed}
		expectError(t, 400, func() { checkedBackupImages(st, backup["imageFiles"]) })
		expectError(t, 409, func() { images.backup(st) })
	}
}

func TestBackupRejectsAttachmentSizeLowerBoundBeforeReading(t *testing.T) {
	st := emptyState()
	for i := 0; i < 38; i++ {
		st.Packages = append(st.Packages, M{"cover": M{"id": fmt.Sprintf("%064x", i), "mime": "image/png", "size": int64(2 * 1024 * 1024)}})
	}
	// There are no files: a read before the size check would instead return 404.
	images := Images{dir: t.TempDir()}
	expectError(t, 413, func() { images.backup(st) })
}

func TestRestorePreservesOversizedCurrentSnapshotAsDiagnostic(t *testing.T) {
	f := newFixture(t)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	previous := filepath.Join(f.store.dir, "studio.pre-restore.json")
	must(os.WriteFile(previous, []byte("previous complete snapshot"), 0600))
	_, err := f.store.change(fmt.Sprint(f.snapshot().Revision), func(st *State) {
		st.Settings["largeBackupRegression"] = strings.Repeat("x", int(maxRestoreBytes))
	})
	must(err)
	r := f.req("admin", "restore", "POST", M{"backup": backup.body, "confirm": "恢复备份"}, nil)
	f.status(r, 200)
	if !strings.Contains(s(r.body, "warning"), "超限诊断快照") {
		t.Fatal("missing oversized snapshot warning", r.body)
	}
	prior, err := os.ReadFile(previous)
	must(err)
	eq(t, string(prior), "previous complete snapshot")
	paths, err := filepath.Glob(filepath.Join(f.store.dir, "studio.pre-restore.oversized-*.json"))
	must(err)
	eq(t, len(paths), 1)
	raw, err := os.ReadFile(paths[0])
	must(err)
	if !json.Valid(raw) || !bytes.Contains(raw, []byte(`"application":"lumotionflow-oversized-recovery-diagnostic"`)) || !bytes.Contains(raw, []byte(`"largeBackupRegression":`)) {
		t.Fatal("oversized snapshot lost its diagnostic marker or prior state")
	}
	if f.snapshot().Settings["largeBackupRegression"] != nil {
		t.Fatal("target backup was not restored")
	}
	// The application's explicit marker must fail normal import before its
	// large content could be confused with a complete, importable backup.
	expectError(t, 400, func() { validateBackup(M{"application": "lumotionflow-oversized-recovery-diagnostic"}) })
}
