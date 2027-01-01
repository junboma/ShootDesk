package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
)

func (a *App) staffView(st State, u User, q url.Values) M {
	if q.Get("kind") == "availability" {
		days, _ := strconv.Atoi(q.Get("days"))
		if days == 0 {
			days = 1
		}
		duration, _ := strconv.Atoi(q.Get("duration"))
		if duration == 0 {
			duration = 60
		}
		ids := []any{}
		for _, id := range q["memberId"] {
			ids = append(ids, id)
		}
		return M{"rows": staffQuery(st, u, "availability", M{"date": q.Get("date"), "days": float64(days), "duration": float64(duration), "memberIds": ids})}
	}
	requests, audit := []M{}, []M{}
	for i := len(st.StaffWorkflows) - 1; i >= 0; i-- {
		r := st.StaffWorkflows[i]
		if s(r, "kind") == "request" && (manages(u) || s(r, "ownerId") == memberID(u)) {
			requests = append(requests, r)
		}
		if s(r, "kind") == "audit" && manages(u) {
			audit = append(audit, r)
		}
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	offset = max(offset, 0)
	total := len(requests)
	offset = min(offset, total)
	requests = requests[offset:min(offset+30, total)]
	if len(audit) > 50 {
		audit = audit[:50]
	}
	boundMembers := map[string]bool{}
	boundModes := map[string]string{}
	boundRows, err := a.Store.db.Query("SELECT member_id,auth_mode FROM app_staff_bindings")
	must(err)
	for boundRows.Next() {
		var id, mode string
		must(boundRows.Scan(&id, &mode))
		boundMembers[id] = true
		boundModes[id] = mode
	}
	must(boundRows.Err())
	boundRows.Close()

	var account int
	must(a.Store.db.QueryRow("SELECT count(*) FROM app_accounts WHERE member_id=? AND enabled=1", memberID(u)).Scan(&account))
	out := M{"bound": boundMembers[memberID(u)], "accountEnabled": account > 0, "enabled": yes(st.Settings, "staffCollaborationEnabled"), "runtime": a.staffStatus(), "requests": requests, "total": total, "offset": offset, "audit": audit, "today": staffQuery(st, u, "today", M{}), "pending": staffQuery(st, u, "pending", M{})}
	out["bindingMode"] = boundModes[memberID(u)]
	missing := []M{}
	if manages(u) {
		for _, m := range st.Members {
			if !yes(m, "active") || s(m, "mergedInto") != "" {
				continue
			}
			if !boundMembers[s(m, "id")] {
				missing = append(missing, M{"id": m["id"], "name": m["name"]})
			}
		}
	}
	out["unbound"] = missing
	executions := []M{}
	executionIndex := staffExecutionIndex(st)
	for _, b := range st.Bookings {
		if !yes(b, "staffManaged") {
			continue
		}
		for _, id := range staffParticipants(b) {
			if manages(u) || id == memberID(u) {
				work := staffExecutionFrom(executionIndex, b, id)
				work["bookingId"] = s(b, "id")
				work["memberId"] = id
				executions = append(executions, work)
			}
		}
	}
	out["executions"] = executions
	if u.Role == "admin" {
		out["bindingRequests"] = staffIdentityView(a.Store.db, st)
		cfg, _ := readFeishuAppConfigSnapshot(a.Store.db)
		out["external"] = a.staffExternalView(cfg)
		bindings := []M{}
		ids := make([]string, 0, len(boundMembers))
		for id := range boundMembers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		byID := staffRecordsByID(st.Members)
		for _, id := range ids {
			label := "未设置"
			if m := byID[id]; m != nil {
				label = s(m, "name")
			}
			bindings = append(bindings, M{"id": id, "name": label, "mode": boundModes[id]})
		}

		out["bindings"] = bindings
		var skipped int
		must(a.Store.db.QueryRow("SELECT coalesce((SELECT skipped FROM app_notification_overflow WHERE id=1),0)").Scan(&skipped))
		out["skipped"] = skipped
	}
	if u.Role == "admin" {
		jobs := []M{}
		jobOffset, _ := strconv.Atoi(q.Get("jobOffset"))
		jobOffset = max(jobOffset, 0)
		jobStatus := q.Get("jobStatus")
		if jobStatus != "" && !containsStrings([]string{"pending", "sending", "sent", "failed", "cancelled"}, jobStatus) {
			fail(400, "通知筛选状态无效")
		}
		var total int
		must(a.Store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE (?='' OR status=?)", jobStatus, jobStatus).Scan(&total))
		jobOffset = min(jobOffset, total)
		rows, e := a.Store.db.Query("SELECT id,member_id,status,attempts,error,updated_at,body FROM app_staff_jobs WHERE (?='' OR status=?) ORDER BY updated_at DESC,id LIMIT 50 OFFSET ?", jobStatus, jobStatus, jobOffset)
		must(e)
		for rows.Next() {
			var id, member, status, message, body string
			var attempts int
			var updated int64
			must(rows.Scan(&id, &member, &status, &attempts, &message, &updated, &body))
			// Project only the display title; card actions and signatures stay server-side.
			var card struct {
				Header struct{ Title struct{ Content string } }
			}
			title := "协作通知"
			if json.Unmarshal([]byte(body), &card) == nil && card.Header.Title.Content != "" {
				title = card.Header.Title.Content
			}
			jobs = append(jobs, M{"id": id, "memberId": member, "title": title, "status": status, "attempts": attempts, "error": message, "updatedAt": updated})
		}
		must(rows.Err())
		rows.Close()
		out["jobs"] = jobs
		out["jobTotal"], out["jobOffset"], out["jobStatus"] = total, jobOffset, jobStatus
	}
	return out
}
func (a *App) staffWeb(st *State, tx *sql.Tx, u User, raw M) M {
	if out, handled := a.staffExternalCommand(st, tx, u, raw); handled {
		return out
	}
	if out, handled := a.staffIdentityCommand(st, tx, u, raw); handled {
		return out
	}
	action := s(raw, "action")
	out := M{}
	switch action {
	case "work-complete", "work-reopen":
		staffRecordExecution(st, u, item(st.Bookings, s(raw, "id")), s(raw, "round"), action == "work-complete", s(raw, "notes"))
	case "enable-service":
		requireAdmin(u)
		cfg, _ := readFeishuAppConfigSnapshot(tx)
		enabled, valid := raw["enabled"].(bool)
		if !valid {
			fail(400, "协作开关必须为布尔值")
		}
		if enabled && (cfg.AppID == "" || cfg.AppSecret == "" || cfg.TenantKey == "") {
			fail(400, "请先保存 App ID、App Secret 和企业 tenant_key")
		}
		st.Settings["staffCollaborationEnabled"] = yes(raw, "enabled")
		if !yes(raw, "enabled") {
			_, e := tx.Exec("UPDATE app_staff_jobs SET status='cancelled',error='正式协作已停用' WHERE status IN ('pending','sending','failed')")
			must(e)
		} else {
			a.staffSync(st, State{}, tx)
		}
		staffAudit(st, u, "切换正式协作", "", "")
	case "binding-code":
		for key, value := range staffIssueBindingCode(tx, memberID(u)) {
			out[key] = value
		}
	case "unbind":
		id := s(raw, "memberId")
		if id == "" {
			id = memberID(u)
		}
		if id != memberID(u) {
			requireAdmin(u)
		}
		staffRevokeBinding(tx, id, "已解除飞书绑定")
		staffAudit(st, u, "解绑飞书", id, "")
	case "request-draft", "request-submit", "request-withdraw", "request-approve", "request-deny", "request-resubmit", "request-transfer":
		out["id"] = staffRequest(st, u, raw, action[len("request-"):])
	case "activate":
		if !manages(u) {
			fail(403, "仅管理人员可为历史预约启用协作")
		}
		b := item(st.Bookings, s(raw, "id"))
		if s(raw, "version") != "" && s(raw, "version") != s(b, "updatedAt") {
			fail(409, "预约已变化")
		}
		b["responsibleId"] = s(raw, "responsibleId")
		staffEnableBooking(st, b, u)
		b["updatedAt"] = staffNow()
	case "accept", "reject":
		staffRespond(st, u, item(st.Bookings, s(raw, "id")), s(raw, "version"), action, s(raw, "reason"))
	case "restart-confirmation":
		if !manages(u) {
			fail(403, "仅管理人员可重新发起确认")
		}
		b := item(st.Bookings, s(raw, "id"))
		if !yes(b, "staffManaged") || s(b, "kind") != "shoot" || containsStrings([]string{"cancelled", "completed"}, s(b, "status")) {
			fail(409, "仅未结束的协作预约可重新发起确认")
		}
		if s(raw, "version") != s(b, "updatedAt") {
			fail(409, "预约已变化，请重新核对")
		}
		if s(raw, "confirm") != "确认" {
			fail(400, "请确认重新发起人员确认")
		}
		staffStartConfirmationRound(b, "")
		b["updatedAt"] = staffNow()
		staffAudit(st, u, "重新发起人员确认", s(b, "id"), "")
	case "reschedule", "cancel":
		staffChange(st, u, raw, action)
	case "specified":
		if !manages(u) {
			fail(403, "仅管理人员能设置客户指定")
		}
		b := item(st.Bookings, s(raw, "id"))
		if s(raw, "version") != s(b, "updatedAt") {
			fail(409, "预约已变化")
		}
		ids := unique(raw["memberIds"], 22, "客户指定人员")
		for _, v := range ids {
			if !containsStrings(staffParticipants(b), v.(string)) {
				fail(400, "客户指定人员须在当前执行人员中")
			}
		}
		b["specifiedMemberIds"] = ids
		b["staffVersion"] = randomID(16)
		b["updatedAt"] = staffNow()
		staffAudit(st, u, "设置客户指定人员", s(b, "id"), "")
	case "responsible":
		if !manages(u) {
			fail(403, "仅管理人员可变更负责人")
		}
		b := item(st.Bookings, s(raw, "id"))
		if s(raw, "version") != s(b, "updatedAt") {
			fail(409, "预约已变化")
		}
		b["responsibleId"] = textField(raw, "responsibleId", 64)
		if staffOwner(*st, b) == "" {
			fail(400, "请选择有效管理员或统筹")
		}
		b["updatedAt"] = staffNow()
		staffAudit(st, u, "更换预约负责人", s(b, "id"), "")
	case "retry-job":
		requireAdmin(u)
		cfg, rev := readFeishuAppConfigSnapshot(tx)
		_ = cfg
		r, e := tx.Exec("UPDATE app_staff_jobs SET status='pending',attempts=0,next_at=0,error='' WHERE id=? AND app_revision=? AND status='failed'", s(raw, "id"), rev)
		must(e)
		n, e := r.RowsAffected()
		must(e)
		if n != 1 {
			fail(409, "仅当前配置的失败通知可重试")
		}
	case "resend":
		if !manages(u) {
			fail(403, "仅管理人员可重发")
		}
		b := item(st.Bookings, s(raw, "id"))
		key := "booking:" + s(b, "id")
		_, err := tx.Exec("UPDATE app_staff_jobs SET body=json_set(body,'$._signature',?) WHERE substr(logical_key,-length(?))=?", "resend:"+randomID(16), key, key)
		must(err)
		b["updatedAt"] = staffNow()
		staffAudit(st, u, "重发任务通知", s(b, "id"), "")
	default:
		fail(400, "协作动作不存在")
	}
	return out
}

func staffBookingFields(b M) M {
	out := M{}
	if _, ok := b["responsibleId"]; ok {
		out["responsibleId"] = textField(b, "responsibleId", 64)
	}
	if _, ok := b["specifiedMemberIds"]; ok {
		out["specifiedMemberIds"] = unique(b["specifiedMemberIds"], 22, "客户指定人员")
	}
	return out
}
func restoreStaffBooking(fields, r M) {
	for _, key := range []string{"staffVersion", "staffRound", "cancellationReason"} {
		if r[key] != nil {
			fields[key] = textField(r, key, 1000)
		}
	}
	if r["staffManaged"] != nil {
		flag, ok := r["staffManaged"].(bool)
		if !ok {
			fail(400, "协作版本格式错误")
		}
		fields["staffManaged"] = flag
	}
	if r["staffDeclined"] != nil {
		fields["staffDeclined"] = unique(r["staffDeclined"], 1000, "拒单历史人员")
	}
}
