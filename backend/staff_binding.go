package main

import (
	"database/sql"
	"time"
)

// Binding validity and lifecycle belong here. Callers authenticate the source;
// all mutations below participate in their existing business transaction.
func staffBoundUser(st State, tx *sql.Tx, app, tenant, open string) (User, string) {
	var id, generation, username string
	var version int
	err := tx.QueryRow(`SELECT b.member_id,b.generation,coalesce(a.username,''),coalesce(a.version,0) FROM app_staff_bindings b LEFT JOIN app_accounts a ON a.member_id=b.member_id WHERE b.app_id=? AND b.tenant=? AND b.open_id=? AND (b.auth_mode='member' OR a.enabled=1)`, app, tenant, open).Scan(&id, &generation, &username, &version)
	if err == sql.ErrNoRows {
		fail(403, "尚未完成有效绑定，请联系管理员邀请或登录系统绑定")
	}
	must(err)
	u := accountIdentity(st, id, username, "", version)
	if s(find(st.Members, id), "mergedInto") != "" {
		fail(403, "人员档案已合并，请重新绑定")
	}
	u.ActionSource = "feishu"
	return u, generation
}
func staffBinding(tx *sql.Tx, cfg feishuAppConfig, id string) (string, string) {
	var open, generation string
	err := tx.QueryRow(`SELECT b.open_id,b.generation FROM app_staff_bindings b LEFT JOIN app_accounts a ON a.member_id=b.member_id JOIN members m ON m.id=b.member_id WHERE b.member_id=? AND b.app_id=? AND b.tenant=? AND (b.auth_mode='member' OR a.enabled=1) AND json_extract(m.payload,'$.active')=1 AND coalesce(json_extract(m.payload,'$.mergedInto'),'')=''`, id, cfg.AppID, cfg.TenantKey).Scan(&open, &generation)
	if err == sql.ErrNoRows {
		return "", ""
	}
	must(err)
	return open, generation
}

func staffIssueBindingCode(tx *sql.Tx, id string) M {
	var enabled int
	err := tx.QueryRow("SELECT enabled FROM app_accounts WHERE member_id=?", id).Scan(&enabled)
	if err == sql.ErrNoRows || enabled != 1 {
		fail(403, "请先为本人开通并启用业务登录账号")
	}
	must(err)
	staffLimit(tx, "code:"+id, 5)
	_, err = tx.Exec("DELETE FROM app_staff_codes WHERE member_id=? OR expires<?", id, time.Now().Unix())
	must(err)
	code := randomID(16)
	_, err = tx.Exec("INSERT INTO app_staff_codes VALUES(?,?,?)", tokenHash(code), id, time.Now().Add(10*time.Minute).Unix())
	must(err)
	return M{"code": code, "expiresIn": 600}
}

func staffBindAccount(st State, tx *sql.Tx, cfg feishuAppConfig, tenant, open, code string) User {
	var id string
	err := tx.QueryRow("SELECT member_id FROM app_staff_codes WHERE hash=? AND expires>?", tokenHash(code), time.Now().Unix()).Scan(&id)
	if err == sql.ErrNoRows {
		fail(403, "绑定码无效或已过期，请在网页重新生成")
	}
	must(err)
	var username string
	var version int
	must(tx.QueryRow("SELECT username,version FROM app_accounts WHERE member_id=? AND enabled=1", id).Scan(&username, &version))
	u := accountIdentity(st, id, username, "", version)
	staffCreateBinding(tx, cfg.AppID, tenant, open, id, "account")

	return u
}

// Both proof paths consume outstanding codes/invites on successful binding.
// Conflict checks live here so neither path can silently replace an identity.
func staffCreateBinding(tx *sql.Tx, app, tenant, open, id, mode string) {
	var count int
	must(tx.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=? OR (app_id=? AND tenant=? AND open_id=?)", id, app, tenant, open).Scan(&count))
	if count > 0 {
		fail(409, "人员或飞书身份已有绑定，请先核对并解除原绑定")
	}
	_, err := tx.Exec("INSERT INTO app_staff_bindings(member_id,app_id,tenant,open_id,generation,auth_mode) VALUES(?,?,?,?,?,?)", id, app, tenant, open, randomID(16), mode)
	must(err)
	for _, table := range []string{"app_staff_codes", "app_staff_invites"} {
		_, err = tx.Exec("DELETE FROM "+table+" WHERE member_id=?", id)
		must(err)
	}
}

func staffRevokeBinding(tx *sql.Tx, id, reason string) {
	for _, table := range []string{"app_staff_bindings", "app_staff_codes", "app_staff_invites"} {
		_, err := tx.Exec("DELETE FROM "+table+" WHERE member_id=?", id)
		must(err)
	}
	staffCancelBoundWork(tx, id, reason)
}

// Login account changes revoke only account proof. An independently approved
// member binding and its pending invitation must not depend on account state.
func staffAccountBindingChanged(tx *sql.Tx, id string) {
	_, err := tx.Exec("DELETE FROM app_staff_bindings WHERE member_id=? AND auth_mode='account'", id)
	must(err)
	_, err = tx.Exec("DELETE FROM app_staff_codes WHERE member_id=?", id)
	must(err)
	var independent int
	must(tx.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=? AND auth_mode='member'", id).Scan(&independent))
	if independent == 0 {
		staffCancelBoundWork(tx, id, "账号已调整，请重新绑定")
	}
}

func staffCancelBoundWork(tx *sql.Tx, id, reason string) {
	_, err := tx.Exec("DELETE FROM app_staff_actions WHERE member_id=?", id)
	must(err)
	_, err = tx.Exec("UPDATE app_staff_jobs SET status='cancelled',error=? WHERE member_id=?", reason, id)
	must(err)
	staffExternalRetireMember(tx, id)
}
