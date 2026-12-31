package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRetiredSharingNeverReadsPrivateStateOrImages(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.db.Exec("UPDATE studio_meta SET settings='[]'")
	must(err)
	for _, path := range []string{"", "/s/" + strings.Repeat("a", 48), "/studio-catalog/s/" + strings.Repeat("a", 48) + "/cover/private"} {
		for _, method := range []string{"GET", "POST"} {
			r := httptest.NewRecorder()
			f.app.public().ServeHTTP(r, httptest.NewRequest(method, "/"+strings.TrimPrefix(path, "/"), nil))
			eq(t, r.Code, 410)
			if strings.Contains(r.Body.String(), "private") {
				t.Fatal("retired handler exposed request content")
			}
		}
	}
}

func TestLegacySharingUpgradeRevokesAndRemovesDomainOnlyOnce(t *testing.T) {
	f := newFixture(t)
	p := f.req("admin", "packages", "POST", packageData(M{"cover": tinyPNG}), nil)
	f.status(p, 200)
	st := f.snapshot()
	_, err := f.store.change(fmt.Sprint(st.Revision), func(st *State) {
		st.Settings["publicBaseUrl"] = "https://old.example.test"
		st.Shares = append(st.Shares, M{"id": "legacy-share", "title": "旧套餐", "ownerId": f.ids["alice"], "token": strings.Repeat("a", 48), "revoked": false, "packageIds": []any{s(p.body, "id")}, "expiresAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
	})
	must(err)
	before := f.snapshot()
	dir := f.store.dir
	f.store.db.Close()
	store, err := openStore(dir)
	must(err)
	after, err := store.snapshot()
	must(err)
	eq(t, after.Revision, before.Revision+1)
	eq(t, yes(after.Shares[0], "revoked"), true)
	eq(t, len(after.Packages), 1)
	if _, exists := after.Settings["publicBaseUrl"]; exists {
		t.Fatal("retired address retained")
	}
	store.db.Close()
	store, err = openStore(dir)
	must(err)
	defer store.db.Close()
	loaded, err := store.snapshot()
	must(err)
	eq(t, loaded.Revision, after.Revision)
	fresh := validateBackup(clone[any](loaded))
	eq(t, len(fresh.Shares), 1)
	eq(t, yes(fresh.Shares[0], "revoked"), true)
}
