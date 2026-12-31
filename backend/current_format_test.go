package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyCurrentBusinessBackupsAreAccepted(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "customers", "POST", M{"name": "当前客户", "phone": "13800000000", "avatar": tinyPNG}, nil), 200)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	eq(t, s(backup.body, "application"), "lumotionflow")
	eq(t, n(backup.body, "schema"), int64(currentSchema))
	f.status(f.req("admin", "restore", "POST", M{"backup": backup.body, "confirm": "恢复备份"}, nil), 200)
	after := f.req("admin", "backup", "GET", nil, nil)
	f.status(after, 200)
	eq(t, after.body["customers"], backup.body["customers"])
	eq(t, after.body["imageFiles"], backup.body["imageFiles"])
	before := f.snapshot()
	noHistory := clone(backup.body)
	delete(noHistory, "staffWorkflows")
	for _, invalid := range []M{
		merge(backup.body, M{"application": "shootdesk"}),
		merge(backup.body, M{"schema": 4}),
		merge(backup.body, M{"imageFiles": M{}}),
		noHistory,
	} {
		response := f.req("admin", "restore", "POST", M{"backup": invalid, "confirm": "恢复备份"}, nil)
		f.status(response, 400)
		eq(t, f.snapshot(), before)
	}
	if _, exists := backup.body["shares"]; exists {
		t.Fatal("retired sharing collection exported")
	}
}

func TestRetiredDatabaseIdentityIsRejectedWithoutUpgrade(t *testing.T) {
	for _, prior := range []struct{ version, identity int }{{4, 0x5344534b}, {4, databaseApplicationID}, {currentSchema, 0x5344534b}} {
		t.Run(fmt.Sprintf("%d-%x", prior.version, prior.identity), func(t *testing.T) {
			dir := t.TempDir()
			store, err := openStore(dir)
			must(err)
			_, err = store.db.Exec(fmt.Sprintf("PRAGMA user_version=%d; PRAGMA application_id=%d", prior.version, prior.identity))
			must(err)
			must(store.db.Close())
			file := filepath.Join(dir, "studio.db")
			before, err := os.ReadFile(file)
			must(err)
			reopened, err := openStore(dir)
			if err == nil {
				reopened.db.Close()
				t.Fatal("retired identity accepted")
			}
			after, err := os.ReadFile(file)
			must(err)
			if !bytes.Equal(before, after) {
				t.Fatal("rejected database was changed")
			}
		})
	}
}
