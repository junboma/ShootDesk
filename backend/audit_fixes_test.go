package main

import (
	"database/sql"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTransactionRevalidatesLoggedOutOrExpiredSession(t *testing.T) {
	for _, action := range []string{"logout", "expire"} {
		t.Run(action, func(t *testing.T) {
			f := newAccountFixture(t)
			f.setup()
			req := httptest.NewRequest("GET", f.f.server.URL+prefix+"/api/state", nil)
			for _, cookie := range f.client.Jar.Cookies(req.URL) {
				req.AddCookie(cookie)
			}
			u := f.f.app.accountUser(f.f.snapshot(), req)
			if action == "logout" {
				f.f.status(f.request("POST", "auth/logout", M{}), 200)
			} else {
				_, err := f.f.store.db.Exec("UPDATE app_sessions SET expires_at=? WHERE token_hash=?", time.Now().Unix()-1, u.SessionHash)
				must(err)
			}
			before := f.f.snapshot()
			_, err := f.f.store.changeTx(jsonText(before.Revision), func(st *State, tx *sql.Tx) {
				f.f.app.authorizedInTx(*st, u, tx)
				st.Settings["studioName"] = "不应写入"
			})
			if e, ok := err.(appError); !ok || e.Status != 401 {
				t.Fatalf("stale session write should fail with 401: %v", err)
			}
			eq(t, f.f.snapshot().Revision, before.Revision)
			eq(t, s(f.f.snapshot().Settings, "studioName"), s(before.Settings, "studioName"))
		})
	}
}

func TestContractCustomerReferenceAuthorization(t *testing.T) {
	f := newFixture(t)
	customer := f.req("bob", "customers", "POST", M{"name": "Bob客户", "phone": "13800000000"}, nil)
	f.status(customer, 200)
	body := completeContract()
	body["customerId"] = customer.body["id"]
	f.status(f.req("alice", "contracts", "POST", body, nil), 403)
	eq(t, len(f.snapshot().Contracts), 0)
	created := f.req("alice", "contracts", "POST", completeContract(), nil)
	f.status(created, 200)
	f.status(f.req("alice", "contracts/"+s(created.body, "id"), "PATCH", body, nil), 403)
	eq(t, s(f.snapshot().Contracts[0], "customerId"), "")
	f.status(f.req("admin", "contracts", "POST", body, nil), 200)
	// A snapshot remains editable after the original customer is removed.
	f.status(f.req("bob", "customers/"+s(customer.body, "id"), "DELETE", M{}, nil), 200)
	r := f.snapshot().Contracts[1]
	r["title"] = "保留历史快照"
	f.status(f.req("admin", "contracts/"+s(r, "id"), "PATCH", r, nil), 200)
}

func TestContractExpansionBoundAndBackupRoundTrip(t *testing.T) {
	f := newFixture(t)
	body := completeContract()
	obj(body["fields"])["long"] = strings.Repeat("像", 10000)
	body["body"] = strings.Repeat("{{long}}", 51)
	f.status(f.req("alice", "contracts", "POST", body, nil), 400)
	eq(t, len(f.snapshot().Contracts), 0)
	body["body"] = strings.Repeat("{{long}}", 50)
	created := f.req("alice", "contracts", "POST", body, nil)
	f.status(created, 200)
	f.status(f.req("alice", "contractExports", "POST", M{"contractId": created.body["id"]}, nil), 200)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, len([]rune(s(restored.ContractExports[0], "text"))), maxContractText)
}

func TestContractSchemaLossRefusesReinitialization(t *testing.T) {
	for _, version := range []string{fmt.Sprint(currentSchema)} {
		t.Run(version, func(t *testing.T) {
			dir := t.TempDir()
			store, err := openStore(dir)
			must(err)
			_, err = store.db.Exec("DROP TABLE contracts")
			must(err)
			_, err = store.db.Exec("PRAGMA user_version=" + version)
			must(err)
			must(store.db.Close())
			reopened, err := openStore(dir)
			if err == nil {
				reopened.db.Close()
				t.Fatal("missing contract table must not be recreated as an empty table")
			}
			if !strings.Contains(err.Error(), "缺少合同业务表") {
				t.Fatal(err)
			}
		})
	}
}
