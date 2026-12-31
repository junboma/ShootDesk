package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStaffBindingProofPathsConsumeOutstandingProofs(t *testing.T) {
	for _, mode := range []string{"account", "member"} {
		t.Run(mode, func(t *testing.T) {
			f := staffFixture(t)
			id := f.ids["alice"]
			invite := f.req("admin", "staff", "POST", M{"action": "invite-code", "memberId": id}, nil)
			f.status(invite, 200)
			code := f.req("alice", "staff", "POST", M{"action": "binding-code"}, nil)
			f.status(code, 200)
			if mode == "account" {
				staffSend(t, f, "ou_proof", "message", "proof_account", M{"text": "绑定 " + s(obj(code.body["staff"]), "code")})
			} else {
				staffSend(t, f, "ou_proof", "message", "proof_member", M{"text": "绑定 " + s(obj(invite.body["staff"]), "code")})
				var request string
				must(f.store.db.QueryRow("SELECT id FROM app_staff_invites WHERE member_id=?", id).Scan(&request))
				f.status(f.req("admin", "staff", "POST", M{"action": "approve-binding", "id": request, "confirm": "确认"}, nil), 200)
			}
			var actual string
			must(f.store.db.QueryRow("SELECT auth_mode FROM app_staff_bindings WHERE member_id=?", id).Scan(&actual))
			eq(t, actual, mode)
			for _, table := range []string{"app_staff_codes", "app_staff_invites"} {
				var count int
				must(f.store.db.QueryRow("SELECT count(*) FROM "+table+" WHERE member_id=?", id).Scan(&count))
				eq(t, count, 0)
			}
		})
	}
}

func TestStaffBindingUnbindRevokesUnusedCodeAndExternalWork(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	externalBooking(t, f)
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		return 200, M{"code": 0, "data": M{"task": M{"guid": "task_binding_revoke"}}}, nil
	})
	externalSteps(f, 1)
	code := f.req("alice", "staff", "POST", M{"action": "binding-code"}, nil)
	f.status(code, 200)
	f.status(f.req("alice", "staff", "POST", M{"action": "unbind"}, nil), 200)
	for _, table := range []string{"app_staff_bindings", "app_staff_codes", "app_staff_actions"} {
		var count int
		must(f.store.db.QueryRow("SELECT count(*) FROM "+table+" WHERE member_id=?", f.ids["alice"]).Scan(&count))
		eq(t, count, 0)
	}
	var active bool
	var status, remote string
	must(f.store.db.QueryRow("SELECT json_extract(body,'$.active'),status,remote_id FROM app_staff_external").Scan(&active, &status, &remote))
	eq(t, active, false)
	eq(t, status, "pending")
	eq(t, remote, "task_binding_revoke")
	staffSend(t, f, "ou_replay", "message", "revoked_code", M{"text": "绑定 " + s(obj(code.body["staff"]), "code")})
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings").Scan(&count))
	eq(t, count, 0)
}

func TestStaffBindingAccountDisablePreservesIndependentWorkAndRoleChangeRevokesProof(t *testing.T) {
	af := newAccountFixture(t)
	af.setup()
	f := af.f
	f.status(af.request("PATCH", "settings", M{"feishuAppConfig": M{"appId": "cli_lifecycle", "appSecret": "local-lifecycle-secret", "tenantKey": "tenant_lifecycle"}}), 200)
	f.status(af.request("POST", "staff", M{"action": "enable-service", "enabled": true}), 200)
	id := f.ids["alice"]
	invite := af.request("POST", "staff", M{"action": "invite-code", "memberId": id})
	f.status(invite, 200)
	staffSend(t, f, "ou_independent", "message", "independent_claim", M{"text": "绑定 " + s(obj(invite.body["staff"]), "code")})
	var request string
	must(f.store.db.QueryRow("SELECT id FROM app_staff_invites WHERE member_id=?", id).Scan(&request))
	f.status(af.request("POST", "staff", M{"action": "approve-binding", "id": request, "confirm": "确认"}), 200)
	f.status(af.request("POST", "accounts/"+id, M{"username": "independent-login", "password": "Lifecycle-test-2026!", "enabled": false}), 200)
	staffSend(t, f, "ou_independent", "message", "after_account_disable", M{"text": "今日安排"})
	var failed, bindings, jobs int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE status='failed'").Scan(&failed))
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", id).Scan(&bindings))
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE member_id=? AND status='pending'", id).Scan(&jobs))
	eq(t, failed, 0)
	eq(t, bindings, 1)
	if jobs == 0 {
		t.Fatal("independent work cancelled by account change")
	}
	// Pending invitations are also proofs: permission changes must revoke them.
	bob := f.ids["bob"]
	pending := af.request("POST", "staff", M{"action": "invite-code", "memberId": bob})
	f.status(pending, 200)
	f.status(af.request("PATCH", "members/"+bob, M{"role": "assistant"}), 200)
	var invites int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_invites WHERE member_id=?", bob).Scan(&invites))
	eq(t, invites, 0)
	f.status(af.request("PATCH", "members/"+id, M{"role": "assistant"}), 200)
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", id).Scan(&bindings))
	eq(t, bindings, 0)
}

func TestStaffBindingRevokeRollsBackWithRejectedBusinessChange(t *testing.T) {
	af := newAccountFixture(t)
	af.setup()
	f := af.f
	f.status(af.request("PATCH", "settings", M{"feishuAppConfig": M{"appId": "cli_rollback", "appSecret": "local-rollback-secret", "tenantKey": "tenant_rollback"}}), 200)
	f.status(af.request("POST", "staff", M{"action": "enable-service", "enabled": true}), 200)
	id := s(obj(af.state()["user"]), "memberId")
	proof := af.request("POST", "staff", M{"action": "binding-code"})
	f.status(proof, 200)
	staffSend(t, f, "ou_admin_rollback", "message", "rollback_bind", M{"text": "绑定 " + s(obj(proof.body["staff"]), "code")})
	f.status(af.request("POST", "staff", M{"action": "binding-code"}), 200)
	f.status(af.request("PATCH", "members/"+id, M{"active": false}), 409)
	for _, table := range []string{"app_staff_bindings", "app_staff_codes"} {
		var count int
		must(f.store.db.QueryRow("SELECT count(*) FROM "+table+" WHERE member_id=?", id).Scan(&count))
		eq(t, count, 1)
	}
	var cancelled int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE member_id=? AND status='cancelled'", id).Scan(&cancelled))
	eq(t, cancelled, 0)
}

func TestStaffOutboundAdaptersHonorRateLimitAndQuotaPause(t *testing.T) {
	for _, adapter := range []string{"card", "external"} {
		for _, monthly := range []bool{false, true} {
			name := adapter + "/rate"
			if monthly {
				name = adapter + "/quota"
			}
			t.Run(name, func(t *testing.T) {
				f := staffFixture(t)
				staffBind(t, f, "alice", "ou_alice")
				if adapter == "external" {
					externalSettings(t, f, M{"tasks": true})
					externalBooking(t, f)
				}
				code := 99991400
				if monthly {
					code = 99991403
				}
				calls := 0
				f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
					payload := M{"code": 0, "tenant_access_token": "outbound-local-token", "expire": 7200}
					status := 200
					if !strings.Contains(r.URL.Path, "tenant_access_token") {
						calls++
						status = 429
						payload = M{"code": code}
					}
					header := http.Header{}
					header.Set("Content-Type", "application/json")
					header.Set("x-ogw-ratelimit-reset", "120")
					return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(jsonText(payload))), Request: r}, nil
				})}
				cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
				before := time.Now().Unix()
				if adapter == "card" {
					f.app.staffDeliver(context.Background(), cfg, rev)
				} else {
					externalSteps(f, 1)
				}
				table := "app_staff_jobs"
				if adapter == "external" {
					table = "app_staff_external"
				}
				var next int64
				var attempts int
				var message string
				must(f.store.db.QueryRow("SELECT next_at,attempts,error FROM "+table+" WHERE attempts>0 LIMIT 1").Scan(&next, &attempts, &message))
				if next < before+120 || next > time.Now().Unix()+120 {
					t.Fatalf("server delay lost: %d", next-before)
				}
				eq(t, attempts, 1)
				if monthly {
					if staffBudgetAvailable(f.store.db, cfg) {
						t.Fatal("monthly pause not persisted")
					}
					if !strings.Contains(message, "月度API额度不足") {
						t.Fatal("quota explanation lost")
					}
					// Expire the queue delay; persisted monthly pause must still block both adapters.
					_, err := f.store.db.Exec("UPDATE " + table + " SET next_at=0")
					must(err)
					f.app.staffDeliver(context.Background(), cfg, rev)
					externalSteps(f, 1)
				} else {
					if !staffBudgetAvailable(f.store.db, cfg) {
						t.Fatal("short limit mistaken for monthly exhaustion")
					}
					if adapter == "card" {
						f.app.staffDeliver(context.Background(), cfg, rev)
					} else {
						externalSteps(f, 1)
					}
				}
				eq(t, calls, 1)
			})
		}
	}
}

func TestStaffOutboundCardRejectsMissingBusinessCode(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		return 200, M{"data": M{"message_id": "om_untrusted_success"}}, nil
	})
	cfg, rev := readFeishuAppConfigSnapshot(f.store.db)
	f.app.staffDeliver(context.Background(), cfg, rev)
	var saved int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE message_id='om_untrusted_success' OR status='sent'").Scan(&saved))
	eq(t, saved, 0)
}
