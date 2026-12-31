package main

import "testing"

func signingPayload(r M) M {
	sig := func(name string) M {
		return M{"name": name, "date": "2026-12-23", "strokes": []any{[]any{[]any{0.1, 0.2}, []any{0.3, 0.5}, []any{0.5, 0.2}}}}
	}
	return M{"action": "sign", "expectedUpdatedAt": r["updatedAt"], "expectedText": contractText(r), "confirmed": true, "signatures": M{"partyA": sig("甲方"), "partyB": sig("乙方")}}
}

func TestContractHandwritingLocksSnapshotAndBackup(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "contracts", "POST", completeContract(), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	r := find(f.snapshot().Contracts, id)
	payload := signingPayload(r)
	f.status(f.req("bob", "contracts/"+id, "PATCH", payload, nil), 403)
	payload["expectedText"] = "不同正文"
	f.status(f.req("alice", "contracts/"+id, "PATCH", payload, nil), 409)
	payload = signingPayload(r)
	payload["confirmed"] = false
	f.status(f.req("alice", "contracts/"+id, "PATCH", payload, nil), 400)
	payload = signingPayload(r)
	obj(payload["signatures"])["partyA"] = nil
	f.status(f.req("alice", "contracts/"+id, "PATCH", payload, nil), 400)
	payload = signingPayload(r)
	obj(obj(payload["signatures"])["partyA"])["date"] = "2199-01-01"
	f.status(f.req("alice", "contracts/"+id, "PATCH", payload, nil), 400)
	result := f.req("alice", "contracts/"+id, "PATCH", signingPayload(r), nil)
	f.status(result, 200)
	saved := find(f.snapshot().Contracts, id)
	eq(t, s(saved, "status"), "signed")
	eq(t, s(saved, "signedText"), contractText(r))
	export := find(f.snapshot().ContractExports, s(result.body, "id"))
	eq(t, s(export, "text"), contractText(r))
	eq(t, len(obj(export["signatures"])), 2)
	f.status(f.req("alice", "contracts/"+id, "PATCH", completeContract(), nil), 409)
	f.status(f.req("alice", "contracts/"+id, "PATCH", signingPayload(saved), nil), 409)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, len(obj(restored.ContractExports[0]["signatures"])), 2)
	eq(t, len(obj(restored.Contracts[0]["signatures"])), 2)
	f.status(f.req("alice", "contracts/"+id, "PATCH", M{"action": "void"}, nil), 200)
	eq(t, len(obj(f.snapshot().ContractExports[0]["signatures"])), 2)
}

func TestContractSignatureRejectsBlankAndMalformed(t *testing.T) {
	for _, strokes := range []any{[]any{}, []any{[]any{[]any{0.2, 0.2}, []any{0.2, 0.2}}}, []any{[]any{[]any{-1, 0.2}, []any{0.5, 0.5}}}} {
		if catch(func() { contractSignatures(M{"partyA": M{"name": "甲方", "date": "2026-12-23", "strokes": strokes}}) }) == nil {
			t.Fatal("accepted invalid signature")
		}
	}
}
