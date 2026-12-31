package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFreshStoreDoesNotImportOtherFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "studio.json")
	raw := []byte("not a Lumotion Flow database")
	must(os.WriteFile(file, raw, 0600))
	store, err := openStore(dir)
	must(err)
	st, err := store.snapshot()
	must(err)
	eq(t, len(st.Bookings), 0)
	eq(t, st.Application, "lumotionflow")
	_, err = store.change(fmt.Sprint(st.Revision), func(st *State) { st.Settings["amapCity"] = "北京" })
	must(err)
	must(store.db.Close())
	store, err = openStore(dir)
	must(err)
	defer store.db.Close()
	st, err = store.snapshot()
	must(err)
	eq(t, s(st.Settings, "amapCity"), "北京")
	after, err := os.ReadFile(file)
	must(err)
	if !bytes.Equal(raw, after) {
		t.Fatal("unrelated file modified")
	}
	var appID int
	must(store.db.QueryRow("PRAGMA application_id").Scan(&appID))
	eq(t, appID, databaseApplicationID)
}

func TestCorruptDatabaseAndNewerVersionNeverReset(t *testing.T) {
	t.Run("corrupt", func(t *testing.T) {
		dir := t.TempDir()
		raw := []byte("not a sqlite database")
		file := filepath.Join(dir, "studio.db")
		os.WriteFile(file, raw, 0600)
		store, e := openStore(dir)
		if e == nil {
			store.db.Close()
			t.Fatal("corrupt database accepted")
		}
		after, _ := os.ReadFile(file)
		if !bytes.Equal(after, raw) {
			t.Fatal("corrupt database modified")
		}
	})
	t.Run("newer", func(t *testing.T) {
		dir := t.TempDir()
		store, e := openStore(dir)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = store.db.Exec("PRAGMA user_version=999"); e != nil {
			t.Fatal(e)
		}
		store.db.Close()
		store, e = openStore(dir)
		if e == nil {
			store.db.Close()
			t.Fatal("newer database accepted")
		}
	})
}
func TestRecordOrderSurvivesDeleteAndRestart(t *testing.T) {
	f := newFixture(t)
	ids := []string{}
	for _, name := range []string{"one", "two", "three"} {
		r := f.req("alice", "customers", "POST", M{"name": name, "phone": "1"}, nil)
		f.status(r, 200)
		ids = append(ids, s(r.body, "id"))
	}
	f.status(f.req("alice", "customers/"+ids[0], "DELETE", M{}, nil), 200)
	other, e := openStore(f.store.dir)
	if e != nil {
		t.Fatal(e)
	}
	defer other.db.Close()
	st, e := other.snapshot()
	if e != nil {
		t.Fatal(e)
	}
	eq(t, s(st.Customers[0], "name"), "two")
	eq(t, s(st.Customers[1], "name"), "three")
}
func TestFailedRestoreKeepsPreviousStateAndBackup(t *testing.T) {
	f := newFixture(t)
	c := f.req("alice", "customers", "POST", M{"name": "恢复前客户", "phone": "1", "avatar": tinyPNG}, nil)
	f.status(c, 200)
	before := f.snapshot()
	empty := clone[any](emptyState())
	f.status(f.req("admin", "restore", "POST", M{"backup": empty, "confirm": "恢复备份"}, nil), 200)
	raw, e := os.ReadFile(filepath.Join(f.store.dir, "studio.pre-restore.json"))
	if e != nil {
		t.Fatal(e)
	}
	var backup M
	if e = json.Unmarshal(raw, &backup); e != nil {
		t.Fatal(e)
	}
	eq(t, validateBackup(backup), before)
	if len(obj(backup["imageFiles"])) != 1 {
		t.Fatal("missing prior image bytes")
	}
	f.status(f.req("admin", "restore", "POST", M{"backup": backup, "confirm": "恢复备份"}, nil), 200)
	eq(t, len(f.snapshot().Customers), 1)
}
func TestAppSubprocess(t *testing.T) {
	if os.Getenv("LUMOTIONFLOW_TEST_PROCESS") != "1" {
		return
	}
	var args []string
	if e := json.Unmarshal([]byte(os.Getenv("LUMOTIONFLOW_TEST_ARGS")), &args); e != nil {
		os.Exit(2)
	}
	flag.CommandLine = flag.NewFlagSet("lumotionflow", flag.ContinueOnError)
	os.Args = append([]string{"lumotionflow"}, args...)
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	os.Exit(0)
}
func TestStartupPortConflictsAndProductionRequiresSocket(t *testing.T) {
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	taken := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	www, e := filepath.Abs("../package/app/www")
	if e != nil {
		t.Fatal(e)
	}
	for _, which := range []string{"private", "production"} {
		t.Run(which, func(t *testing.T) {
			dir := t.TempDir()
			ready := filepath.Join(dir, "ready")
			os.WriteFile(ready, []byte("stale"), 0600)
			args := []string{"--data", dir, "--www", www, "--ready", ready}
			if which != "production" {
				args = append(args, "--dev", "--port", taken)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAppSubprocess$")
			cmd.Env = append(os.Environ(), "LUMOTIONFLOW_TEST_PROCESS=1", "LUMOTIONFLOW_TEST_ARGS="+jsonText(args))
			out, e := cmd.CombinedOutput()
			if e == nil {
				t.Fatal("startup unexpectedly succeeded")
			}
			if ctx.Err() != nil {
				t.Fatal("child failed to exit", string(out))
			}
			if _, e = os.Stat(ready); !os.IsNotExist(e) {
				t.Fatal("stale readiness", e)
			}
			if which == "production" && !strings.Contains(string(out), "Unix Socket") {
				t.Fatal(string(out))
			}
		})
	}
}
