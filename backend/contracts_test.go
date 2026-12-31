package main

import (
	"strings"
	"testing"
)

func completeContract() M {
	fields := M{}
	for _, key := range []string{"partyA", "partyB", "contactA", "contactB", "project", "location", "services", "delivery", "acceptance", "revisions", "rawFiles", "payment", "extras", "cancellation", "copyright"} {
		fields[key] = "约定内容"
	}
	fields["partyA"] = "甲方客户"
	fields["start"] = "2026-12-23T09:00"
	fields["end"] = "2026-12-23T12:00"
	return M{"title": "摄影合同", "kind": "photo", "body": "{{partyA}} 总价 {{totalAmount}} 元。{{advanceRule}} {{promotionRule}}", "fields": fields, "pricingKnown": true, "totalCents": 100000, "advanceCents": 20000, "advanceType": "deposit", "promotion": "no", "status": "draft"}
}

func TestContractsSnapshotsPrivacyAndBackup(t *testing.T) {
	f := newFixture(t)
	r := f.req("alice", "contracts", "POST", completeContract(), nil)
	f.status(r, 200)
	id := s(r.body, "id")
	f.status(f.req("bob", "contracts/"+id, "PATCH", completeContract(), nil), 403)
	view := f.req("bob", "state", "GET", nil, nil)
	f.status(view, 200)
	eq(t, len(arr(view.body["contracts"])), 0)
	export := f.req("alice", "contractExports", "POST", M{"contractId": id, "text": "伪造内容"}, nil)
	f.status(export, 200)
	eid := s(export.body, "id")
	text := s(find(f.snapshot().ContractExports, eid), "text")
	if !strings.Contains(text, "1000.00") || strings.Contains(text, "伪造内容") {
		t.Fatal("export must use server snapshot", text)
	}
	changed := completeContract()
	changed["totalCents"] = 200000
	f.status(f.req("alice", "contracts/"+id, "PATCH", changed, nil), 200)
	eq(t, s(find(f.snapshot().ContractExports, eid), "text"), text)
	f.status(f.req("alice", "contractExports/"+eid, "PATCH", M{"text": "修改"}, nil), 405)
	f.status(f.req("alice", "contracts/"+id, "DELETE", M{}, nil), 409)
	tpl := f.req("alice", "contractTemplates", "POST", completeContract(), nil)
	f.status(tpl, 200)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, len(restored.Contracts), 1)
	eq(t, len(restored.ContractTemplates), 1)
	eq(t, len(restored.ContractExports), 1)
	eq(t, s(restored.ContractExports[0], "text"), text)
	f.status(f.req("bob", "contractTemplates/"+s(tpl.body, "id"), "PATCH", completeContract(), nil), 403)
}

func TestContractsValidationAndManualSigning(t *testing.T) {
	f := newFixture(t)
	for _, modify := range []func(M){func(r M) { r["advanceCents"] = 20001 }, func(r M) { r["pricingKnown"] = false }, func(r M) { r["promotion"] = "yes" }, func(r M) { r["body"] = "{{missing}}" }} {
		body := completeContract()
		modify(body)
		created := f.req("alice", "contracts", "POST", body, nil)
		f.status(created, 200)
		f.status(f.req("alice", "contractExports", "POST", M{"contractId": created.body["id"]}, nil), 400)
	}
	r := f.req("alice", "contracts", "POST", completeContract(), nil)
	f.status(r, 200)
	id := s(r.body, "id")
	signed := completeContract()
	signed["status"] = "signed"
	f.status(f.req("alice", "contracts/"+id, "PATCH", signed, nil), 400)
	signed["signatureNote"] = "2026-12-23 双方线下签署，扫描件保存在合同目录"
	f.status(f.req("alice", "contracts/"+id, "PATCH", signed, nil), 200)
	f.status(f.req("alice", "contracts/"+id, "PATCH", completeContract(), nil), 409)
	f.status(f.req("alice", "contracts/"+id, "PATCH", M{"action": "void"}, nil), 200)
	f.status(f.req("alice", "contracts/"+id, "PATCH", completeContract(), nil), 409)
	f.status(f.req("alice", "contractExports", "POST", M{"contractId": id}, nil), 409)
	makeup := f.req("admin", "members", "POST", memberData("makeup", "makeup"), nil)
	f.status(makeup, 200)
	f.status(f.req("makeup", "contracts", "POST", completeContract(), nil), 403)
}

func TestOldContractSchemaRejected(t *testing.T) {
	dir := t.TempDir()
	store, err := openStore(dir)
	must(err)
	_, err = store.db.Exec("PRAGMA user_version=1")
	must(err)
	must(store.db.Close())
	reopened, err := openStore(dir)
	if err == nil {
		reopened.db.Close()
		t.Fatal("unsupported schema accepted")
	}
}
