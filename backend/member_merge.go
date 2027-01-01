package main

import "database/sql"

// mergeMembers is deliberately explicit: every reference is rewritten in the
// same transaction, and any ambiguous collision aborts the whole operation.
func mergeMembers(st *State, tx *sql.Tx, u User, sourceID, targetID string) {
	requireAdmin(u)
	if sourceID == "" || targetID == "" || sourceID == targetID {
		fail(400, "请选择两位不同的同名人员")
	}
	source, target := find(st.Members, sourceID), find(st.Members, targetID)
	if source == nil || target == nil || personNameKey(s(source, "name")) != personNameKey(s(target, "name")) {
		fail(400, "只能合并姓名相同的人员")
	}
	for _, r := range st.StaffWorkflows {
		if s(r, "kind") == "request" && containsStrings([]string{"draft", "pending"}, s(r, "status")) && (s(r, "ownerId") == sourceID || s(r, "approverId") == sourceID || containsStrings(staffParticipants(obj(r["booking"])), sourceID)) {
			fail(409, "此人员存在未结束的预约申请，请先撤回或处理申请再合并")
		}
	}
	if s(source, "mergedInto") != "" || s(target, "mergedInto") != "" {
		fail(409, "所选档案已经合并，请刷新人员列表后重新核对")
	}
	var sourceAccount, targetAccount string
	err := tx.QueryRow("SELECT member_id FROM app_accounts WHERE member_id=?", sourceID).Scan(&sourceAccount)
	if err != nil && err != sql.ErrNoRows {
		must(err)
	}
	err = tx.QueryRow("SELECT member_id FROM app_accounts WHERE member_id=?", targetID).Scan(&targetAccount)
	if err != nil && err != sql.ErrNoRows {
		must(err)
	}
	if sourceAccount != "" && targetAccount != "" {
		fail(409, "两位人员都有登录账号，请先停用或确认保留哪一个账号")
	}
	if sourceAccount != "" {
		_, err = tx.Exec("UPDATE app_accounts SET member_id=? WHERE member_id=?", targetID, sourceID)
		must(err)
	}
	_, err = tx.Exec("UPDATE app_sessions SET member_id=? WHERE member_id=?", targetID, sourceID)
	must(err)
	// Work identities are unioned; a target schedule must be identical unless
	// one side has no meaningful schedule, otherwise the operator must resolve it.
	if jsonText(source["availability"]) != jsonText(target["availability"]) && source["availability"] != nil && target["availability"] != nil {
		fail(409, "两位人员的排班不同，请先统一排班后再合并")
	}
	target["businessAccess"] = memberCanRunBusiness(target) || memberCanRunBusiness(source)
	roles := memberWorkRoles(target)
	for _, r := range memberWorkRoles(source) {
		if !containsStrings(roles, r) {
			roles = append(roles, r)
		}
	}
	if len(roles) > 0 {
		work := make([]any, len(roles))
		for i, role := range roles {
			work[i] = role
		}
		target["workRoles"] = work
	}
	level := map[string]int{"member": 0, "photographer": 0, "makeup": 0, "assistant": 0, "coordinator": 1, "admin": 2}
	if level[s(source, "role")] > level[s(target, "role")] {
		target["role"] = source["role"]
	}
	if target["availability"] == nil || jsonText(target["availability"]) == jsonText(emptyState().Settings["availability"]) {
		target["availability"] = source["availability"]
	}
	for _, b := range st.Bookings {
		if confirmations := obj(b["confirmations"]); confirmations != nil {
			if confirmations[sourceID] != nil && confirmations[targetID] == nil {
				confirmations[targetID] = confirmations[sourceID]
			}
			delete(confirmations, sourceID)
		}
		if s(b, "photographerId") == sourceID {
			b["photographerId"] = targetID
		}
		if s(b, "makeupArtistId") == sourceID {
			b["makeupArtistId"] = targetID
		}
		ids := []any{}
		seen := map[string]bool{}
		for _, raw := range arr(b["assistantIds"]) {
			id := raw.(string)
			if id == sourceID {
				id = targetID
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		b["assistantIds"] = ids
	}
	for _, c := range st.Customers {
		if s(c, "ownerId") == sourceID {
			c["ownerId"] = targetID
		}
	}
	for _, r := range st.DailyIncome {
		if s(r, "ownerId") == sourceID {
			r["ownerId"] = targetID
		}
	}
	for _, r := range st.Contracts {
		if s(r, "ownerId") == sourceID {
			r["ownerId"] = targetID
		}
		if s(r, "exportedBy") == sourceID {
			r["exportedBy"] = targetID
		}
		if s(r, "signedBy") == sourceID {
			r["signedBy"] = targetID
		}
	}
	for _, r := range st.ContractExports {
		if s(r, "ownerId") == sourceID {
			r["ownerId"] = targetID
		}
		if s(r, "exportedBy") == sourceID {
			r["exportedBy"] = targetID
		}
	}
	for _, r := range st.Media {
		for _, k := range []string{"ownerId", "photographerId", "makeupArtistId"} {
			if s(r, k) == sourceID {
				r[k] = targetID
			}
		}
		ids := []any{}
		seen := map[string]bool{}
		for _, raw := range arr(r["assistantIds"]) {
			id := raw.(string)
			if id == sourceID {
				id = targetID
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		if r["assistantIds"] != nil {
			r["assistantIds"] = ids
		}
	}
	for _, r := range st.Payments {
		if s(r, "photographerId") == sourceID {
			r["photographerId"] = targetID
		}
	}
	for _, r := range st.Members {
		if s(r, "mergedInto") == sourceID {
			r["mergedInto"] = targetID
		}
		if s(r, "id") == sourceID {
			r["active"] = false
			r["mergedInto"] = targetID
		}
	}
	// Re-run all relationship and collision validation after rewriting IDs.
	// External identities cannot be reassigned merely because local dossiers
	// were merged; each retained account must prove its identity again.
	for _, id := range []string{sourceID, targetID} {
		staffRevokeBinding(tx, id, "人员合并后需重新绑定")
	}
	for _, b := range st.Bookings {
		ensureBooking(*st, b, u)
	}
	for _, r := range st.DailyIncome {
		for _, other := range st.DailyIncome {
			if s(r, "id") != s(other, "id") && s(r, "ownerId") == s(other, "ownerId") && s(r, "date") == s(other, "date") && s(r, "location") == s(other, "location") {
				fail(409, "合并后会产生重复的打野收入记录")
			}
		}
	}
}
