package main

import (
	"database/sql"
	"time"
)

func (a *App) staffClaimInvite(st *State, tx *sql.Tx, cfg feishuAppConfig, rev, tenant, open, code, event string) bool {
	var id, status, claimed, revision string
	var expires int64
	err := tx.QueryRow("SELECT id,status,open_id,app_revision,expires FROM app_staff_invites WHERE code_hash=?", tokenHash(code)).Scan(&id, &status, &claimed, &revision, &expires)
	if err == sql.ErrNoRows {
		return false
	}
	must(err)
	if revision != rev || expires < time.Now().Unix() || (status != "issued" && !(status == "requested" && claimed == open)) {
		fail(409, "邀请已失效，请联系管理员重新生成")
	}
	_, err = tx.Exec("UPDATE app_staff_invites SET open_id=?,status='requested' WHERE id=?", open, id)
	must(err)
	card := staffCard("绑定申请已收到", "请等待管理员核对飞书身份后批准。无需登录摄影档期；批准前不会向此身份提供任何个人档期。")
	_, err = tx.Exec("INSERT OR IGNORE INTO app_staff_jobs(id,logical_key,member_id,generation,app_revision,body,updated_at) VALUES(?,?,?,?,?,?,?)", randomID(16), "invite:"+event, "guest:"+open, tenant, rev, jsonText(card), time.Now().Unix())
	must(err)
	return true
}

func (a *App) staffIdentityCommand(st *State, tx *sql.Tx, u User, raw M) (M, bool) {
	action := s(raw, "action")
	if action != "invite-code" && action != "approve-binding" && action != "reject-binding" {
		return nil, false
	}
	requireAdmin(u)
	cfg, rev := readFeishuAppConfigSnapshot(tx)
	if cfg.AppID == "" || cfg.TenantKey == "" {
		fail(400, "请先配置企业应用与 tenant_key")
	}
	if action == "invite-code" {
		id := txt(raw["memberId"], 64, true)
		m := item(st.Members, id)
		if !yes(m, "active") || s(m, "mergedInto") != "" {
			fail(400, "仅可邀请启用且未合并的人员")
		}
		var count int
		must(tx.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE member_id=?", id).Scan(&count))
		if count > 0 {
			fail(409, "该人员已绑定，请先核对并解除原绑定")
		}
		_, err := tx.Exec("DELETE FROM app_staff_invites WHERE member_id=? OR expires<?", id, time.Now().Unix())
		must(err)
		code := randomID(16)
		_, err = tx.Exec("INSERT INTO app_staff_invites(id,code_hash,member_id,app_revision,expires) VALUES(?,?,?,?,?)", randomID(16), tokenHash(code), id, rev, time.Now().Add(10*time.Minute).Unix())
		must(err)
		staffAudit(st, u, "邀请飞书独立绑定", id, "")
		return M{"code": code, "expiresIn": 600}, true
	}
	var member, open, revision, status string
	var expires int64
	must(tx.QueryRow("SELECT member_id,open_id,app_revision,status,expires FROM app_staff_invites WHERE id=?", s(raw, "id")).Scan(&member, &open, &revision, &status, &expires))
	if status != "requested" || expires < time.Now().Unix() || revision != rev || open == "" {
		fail(409, "绑定申请已失效，请刷新")
	}
	if action == "reject-binding" {
		_, err := tx.Exec("DELETE FROM app_staff_invites WHERE id=?", s(raw, "id"))
		must(err)
		staffAudit(st, u, "驳回飞书独立绑定", member, "")
		return M{}, true
	}
	if s(raw, "confirm") != "确认" {
		fail(400, "请核对飞书身份并输入确认")
	}
	m := item(st.Members, member)
	if !yes(m, "active") || s(m, "mergedInto") != "" {
		fail(403, "人员已停用或合并")
	}
	staffCreateBinding(tx, cfg.AppID, cfg.TenantKey, open, member, "member")
	staffAudit(st, u, "批准飞书独立绑定", member, "")
	a.staffMenu(tx, cfg, rev, staffMemberUser(*st, member), "binding-approved:"+s(raw, "id"))
	a.staffSync(st, State{}, tx)
	return M{}, true
}

func staffIdentityView(db *sql.DB, st State) []M {
	rows, err := db.Query("SELECT id,member_id,open_id,expires FROM app_staff_invites WHERE status='requested' AND expires>? ORDER BY expires LIMIT 100", time.Now().Unix())
	must(err)
	defer rows.Close()
	out := []M{}
	for rows.Next() {
		var id, member, open string
		var expires int64
		must(rows.Scan(&id, &member, &open, &expires))
		out = append(out, M{"id": id, "memberId": member, "name": memberName(st, member), "openId": open, "expires": expires})
	}
	must(rows.Err())
	return out
}
