package main

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

func staffNow() string               { return time.Now().UTC().Format(time.RFC3339Nano) }
func staffParticipants(b M) []string { return bookingParticipants(b) }
func confirmationParticipants(b M) []string {
	if yes(b, "staffManaged") {
		return staffParticipants(b)
	}
	out := []string{}
	for _, id := range []string{s(b, "photographerId"), s(b, "makeupArtistId")} {
		if id != "" && !containsStrings(out, id) {
			out = append(out, id)
		}
	}
	return out
}
func staffAudit(st *State, u User, action, id, reason string) {
	if len(st.StaffWorkflows) >= 100000 {
		fail(409, "协作历史已达容量，请先归档")
	}
	source := u.ActionSource
	if source == "" {
		source = "web"
	}
	record := find(st.Bookings, id)
	st.StaffWorkflows = append(st.StaffWorkflows, M{"id": randomID(16), "kind": "audit", "source": source, "taskVersion": s(record, "staffVersion"), "round": s(record, "staffRound"), "personnel": staffParticipants(record), "businessStatus": s(record, "status"), "ownerId": memberID(u), "actorName": u.Name, "action": action, "recordId": id, "reason": reason, "createdAt": staffNow()})
}
func staffAssignmentChanged(a, b M) bool {
	for _, k := range []string{"start", "end", "location", "locationPoint", "crewNotes"} {
		if jsonText(a[k]) != jsonText(b[k]) {
			return true
		}
	}
	return false
}

func staffTaskRoles(b M, id string) []string {
	roles := []string{}
	if id == "" {
		return roles
	}
	if s(b, "photographerId") == id {
		roles = append(roles, "photographer")
	}
	if s(b, "makeupArtistId") == id {
		roles = append(roles, "makeup")
	}
	if contains(b["assistantIds"], id) {
		roles = append(roles, "assistant")
	}
	return roles
}
func staffRoleText(b M, id string) string {
	labels := []string{}
	for _, role := range staffTaskRoles(b, id) {
		labels = append(labels, map[string]string{"photographer": "业务主导人", "makeup": "化妆协作", "assistant": "协作人员"}[role])
	}
	return strings.Join(labels, "、")
}
func staffFormatMoment(value string) string {
	stamp, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return "未记录"
	}
	return stamp.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01-02 15:04:05")
}
func staffOwner(st State, b M) string {
	id := s(b, "responsibleId")
	m := find(st.Members, id)
	if m != nil && yes(m, "active") && (s(m, "role") == "admin" || s(m, "role") == "coordinator" || (id == s(b, "photographerId") && memberCanRunBusiness(m))) {
		return id
	}
	return ""
}
func staffStartConfirmationRound(b M, autoConfirmMember string) {
	b["staffManaged"] = true
	b["staffVersion"] = randomID(16)
	b["staffRound"] = randomID(16)
	b["staffDeclined"] = []any{}
	b["confirmations"] = M{}
	if containsStrings(staffParticipants(b), autoConfirmMember) {
		obj(b["confirmations"])[autoConfirmMember] = staffNow()
	}
	staffSummarize(b)
}
func staffEnableBooking(st *State, b M, u User) {
	if s(b, "kind") != "shoot" || s(b, "status") == "completed" || s(b, "status") == "cancelled" {
		fail(409, "仅未结束的拍摄预约可启用人员协作")
	}
	if !owns(u, b) {
		fail(403, "无权启用此预约")
	}
	if staffOwner(*st, b) == "" {
		if owns(u, b) {
			b["responsibleId"] = b["photographerId"]
		} else {
			fail(400, "请选择有效的管理人员作为负责人")
		}
	}
	staffStartConfirmationRound(b, memberID(u))
	staffAudit(st, u, "启用人员确认", s(b, "id"), "")
}
func staffSummarize(b M) {
	if s(b, "status") == "cancelled" || s(b, "status") == "completed" {
		return
	}
	b["status"] = "confirmed"
	for _, id := range confirmationParticipants(b) {
		if s(obj(b["confirmations"]), id) == "" {
			b["status"] = "pending"
		}
	}
}

// Integrate new bookings and web edits without silently activating old data.
func staffReconcileBookings(st *State, old State, u User) {
	previousBookings := staffRecordsByID(old.Bookings)
	for _, b := range st.Bookings {
		prev := previousBookings[s(b, "id")]
		if prev == nil && s(b, "kind") == "shoot" && s(b, "status") != "completed" && s(b, "status") != "cancelled" {
			if staffServiceEnabledTx(nil, st.Settings) {
				staffEnableBooking(st, b, u)
			}
			continue
		}
		if !yes(b, "staffManaged") || prev == nil {
			continue
		}
		if jsonText(b) == jsonText(prev) {
			continue
		}
		if staffOwner(*st, b) == "" {
			fail(400, "协作预约须指定有效主导人或管理人员作为负责人")
		}
		for _, v := range arr(b["specifiedMemberIds"]) {
			if !containsStrings(staffParticipants(b), v.(string)) {
				fail(400, "客户指定人员必须在本次执行人员中")
			}
		}
		if staffAssignmentChanged(b, prev) || (s(prev, "status") == "cancelled" && s(b, "status") != "cancelled") {
			staffStartConfirmationRound(b, "")
		} else if jsonText(staffParticipants(b)) != jsonText(staffParticipants(prev)) || (s(b, "status") != s(prev, "status") && containsStrings([]string{"cancelled", "completed"}, s(b, "status"))) {
			b["staffVersion"] = randomID(16)
		}
		if jsonText(b) != jsonText(prev) {
			staffAudit(st, u, "更新人员安排", s(b, "id"), "")
		}
	}
}
func staffServiceEnabledTx(tx *sql.Tx, settings M) bool {
	return yes(settings, "staffCollaborationEnabled")
}

func staffRespond(st *State, u User, b M, version, action, reason string) {
	previous := clone(b)
	if !yes(b, "staffManaged") || version != s(b, "staffVersion") {
		fail(409, "任务已变化，请打开最新任务卡")
	}
	if s(b, "status") != "pending" || !containsStrings(confirmationParticipants(b), memberID(u)) {
		fail(403, "只能处理分配给本人的待确认任务")
	}
	confirmations := confirmationState(b)
	if s(confirmations, memberID(u)) != "" {
		fail(409, "此任务已处理，请查看最新状态")
	}
	if action == "accept" {
		confirmations[memberID(u)] = staffNow()
		b["confirmations"] = confirmations
		staffSummarize(b)
		staffAudit(st, u, "确认接单", s(b, "id"), "")
	} else if action == "reject" {
		reason = txt(reason, 500, true)
		declined := arr(b["staffDeclined"])
		declined = append(declined, memberID(u))
		b["staffDeclined"] = declined
		staffAudit(st, u, "无法接单", s(b, "id"), reason)
		roles := staffTaskRoles(b, memberID(u))
		replacement := ""
		if !contains(b["specifiedMemberIds"], memberID(u)) {
			replacement = staffReplacement(st, b, memberID(u), roles)
		}
		if replacement == "" {
			b["status"] = "cancelled"
			b["cancellationReason"] = "无可用替补人员：" + reason
			if contains(b["specifiedMemberIds"], memberID(u)) {
				b["cancellationReason"] = "客户指定人员无法接单：" + reason
			}
			refreshClientConfirmation(b, previous)
			staffAudit(st, u, "自动取消预约", s(b, "id"), s(b, "cancellationReason"))
		} else {
			if s(b, "photographerId") == memberID(u) {
				b["photographerId"] = replacement
				if s(b, "responsibleId") == memberID(u) {
					b["responsibleId"] = replacement
				}
			}
			if s(b, "makeupArtistId") == memberID(u) {
				b["makeupArtistId"] = replacement
			}
			ids := []any{}
			for _, v := range arr(b["assistantIds"]) {
				if v == memberID(u) {
					v = replacement
				}
				ids = append(ids, v)
			}
			b["assistantIds"] = ids
			delete(confirmations, memberID(u))
			delete(confirmations, replacement)
			b["confirmations"] = confirmations
			// Money amounts and records are preserved; their reporting owner follows
			// this explicitly authorized reassignment together with the appointment.
			for _, p := range st.Payments {
				if s(p, "bookingId") == s(b, "id") {
					if s(p, "photographerId") != s(b, "photographerId") {
						p["reassignedFromPhotographerId"] = p["photographerId"]
					}
					p["photographerId"] = b["photographerId"]
				}
			}
			b["status"] = "pending"
			staffSummarize(b)
			refreshClientConfirmation(b, previous)
			staffAudit(st, u, "自动改派", s(b, "id"), "替补："+memberName(*st, replacement)+"；原因："+reason)
		}
	} else {
		fail(400, "不支持的接单动作")
	}
	if action == "reject" {
		b["staffVersion"] = randomID(16)
	}
	b["updatedAt"] = staffNow()
}

func staffRecordsByID(rows []M) map[string]M {
	out := make(map[string]M, len(rows))
	for _, row := range rows {
		out[s(row, "id")] = row
	}
	return out
}

func staffReplacement(st *State, b M, declining string, roles []string) string {
	type candidate struct {
		id    string
		count int
	}
	candidates := []candidate{}
	day := s(b, "start")[:10]
	schedule := newPersonnelSchedule(*st)
	for _, m := range st.Members {
		id := s(m, "id")
		if id == declining || contains(b["staffDeclined"], id) || containsStrings(staffParticipants(b), id) {
			continue
		}
		eligible := true
		for _, role := range roles {
			if role == "photographer" {
				if !memberCanRunBusiness(m) {
					eligible = false
				}
			} else if role != "assistant" && !memberWorks(m, role) {
				eligible = false
			}
		}
		for _, role := range memberWorkRoles(find(st.Members, declining)) {
			if !memberWorks(m, role) {
				eligible = false
			}
		}
		if !eligible || !schedule.fits(b, m) {
			continue
		}
		count := schedule.dailyLoad(id, day, s(b, "id"))
		candidates = append(candidates, candidate{id, count})
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].count != candidates[j].count {
			return candidates[i].count < candidates[j].count
		}
		return candidates[i].id < candidates[j].id
	})
	key := "rotation_" + day + "_" + strings.Join(roles, "_")
	cursor := find(st.StaffWorkflows, key)
	if cursor == nil {
		cursor = M{"id": key, "kind": "rotation"}
		st.StaffWorkflows = append(st.StaffWorkflows, cursor)
	}
	chosen := candidates[0].id
	for _, c := range candidates {
		if c.count == candidates[0].count && c.id > s(cursor, "lastId") {
			chosen = c.id
			break
		}
	}
	cursor["lastId"] = chosen
	cursor["updatedAt"] = staffNow()
	return chosen
}

func staffDraftInput(st State, u User, raw M) M {
	if !canRunBusiness(u) {
		fail(403, "当前岗位不能提交预约申请")
	}
	b := bookingInput(merge(raw, M{"kind": "shoot", "status": "pending", "pricing": M{"mode": "none"}}))
	if !manages(u) && s(b, "photographerId") != memberID(u) {
		fail(403, "只能申请本人负责的拍摄")
	}
	ensureBooking(st, b, u)
	responsible := textField(raw, "responsibleId", 64)
	if responsible == "" {
		responsible = s(b, "photographerId")
	}
	b["responsibleId"] = responsible
	if staffOwner(st, b) == "" {
		fail(400, "请选择有效的主导人或管理人员作为负责人")
	}
	b["specifiedMemberIds"] = unique(raw["specifiedMemberIds"], 22, "客户指定人员")
	for _, v := range arr(b["specifiedMemberIds"]) {
		if !containsStrings(staffParticipants(b), v.(string)) {
			fail(400, "客户指定人员必须在执行人员中")
		}
	}
	return b
}
func staffRequest(st *State, u User, raw M, action string) string {
	now := staffNow()
	if action == "draft" {
		b := staffDraftInput(*st, u, obj(raw["booking"]))
		requestID := textField(raw, "requestId", 100)
		previousID := textField(raw, "previousRequestId", 64)
		if previousID != "" {
			previous := find(st.StaffWorkflows, previousID)
			if previous == nil || s(previous, "ownerId") != memberID(u) || !containsStrings([]string{"rejected", "withdrawn"}, s(previous, "status")) {
				fail(403, "只能从本人已驳回或已撤回的申请建立新版本")
			}
		}
		if requestID != "" {
			for _, existing := range st.StaffWorkflows {
				if s(existing, "kind") == "request" && s(existing, "ownerId") == memberID(u) && s(existing, "requestId") == requestID {
					if jsonText(existing["booking"]) != jsonText(b) {
						fail(409, "此提交编号已使用，请重新打开表单")
					}
					return s(existing, "id")
				}
			}
		}
		approver := s(raw, "approverId")
		if approver == "" {
			approver = s(b, "responsibleId")
		}
		m := find(st.Members, approver)
		if m == nil || !yes(m, "active") || !(s(m, "role") == "admin" || s(m, "role") == "coordinator" || (approver == memberID(u) && owns(u, b))) {
			fail(400, "请选择有效的审批人")
		}
		if len(st.StaffWorkflows) > 80000 {
			fail(409, "协作历史已达容量，请归档后重试")
		}
		r := M{"id": randomID(16), "kind": "request", "requestId": requestID, "ownerId": memberID(u), "approverId": approver, "booking": b, "status": "draft", "version": randomID(16), "createdAt": now, "updatedAt": now}
		r["previousRequestId"] = previousID
		st.StaffWorkflows = append(st.StaffWorkflows, r)
		return s(r, "id")
	}
	r := find(st.StaffWorkflows, s(raw, "id"))
	if r == nil || s(r, "kind") != "request" {
		fail(404, "申请不存在")
	}
	if !manages(u) && s(r, "ownerId") != memberID(u) {
		fail(403, "无权处理此申请")
	}
	if s(r, "version") != s(raw, "version") {
		fail(409, "申请版本已变化")
	}
	switch action {
	case "submit":
		if s(r, "ownerId") != memberID(u) || s(r, "status") != "draft" {
			fail(409, "只能提交自己的草稿")
		}
		_ = staffDraftInput(*st, u, obj(r["booking"]))
		r["status"] = "pending"
	case "withdraw":
		if s(r, "ownerId") != memberID(u) || s(r, "status") != "pending" {
			fail(409, "只能撤回自己的待审批申请")
		}
		r["status"] = "withdrawn"
	case "approve", "deny":
		if !(manages(u) || owns(u, obj(r["booking"]))) || s(r, "approverId") != memberID(u) {
			fail(403, "只能由指定的管理员或统筹审批")
		}
		if s(r, "status") != "pending" {
			fail(409, "申请已处理")
		}
		if action == "deny" {
			r["reason"] = txt(raw["reason"], 500, true)
			r["status"] = "rejected"
		} else {
			b := staffDraftInput(*st, u, obj(r["booking"]))
			b["id"] = randomID(16)
			b["createdAt"] = now
			b["updatedAt"] = now
			if len(st.Bookings) >= 30000 {
				fail(409, "预约数量已达上限")
			}
			// Creator auto-confirms only their own task, not the approver's task.
			creator := u
			if owner := find(st.Members, s(r, "ownerId")); owner != nil {
				creator = User{MemberID: s(owner, "id"), Role: s(owner, "role"), Name: s(owner, "name"), WorkRoles: memberWorkRoles(owner), BusinessAccess: memberBusinessPermission(owner)}
			}
			staffEnableBooking(st, b, creator)
			ensureBooking(*st, b, u)
			st.Bookings = append(st.Bookings, b)
			r["bookingId"] = b["id"]
			r["status"] = "approved"
		}
		r["processedBy"] = memberID(u)
		r["processedAt"] = now
	case "resubmit":
		if s(r, "ownerId") != memberID(u) || !(s(r, "status") == "rejected" || s(r, "status") == "withdrawn") {
			fail(409, "仅被驳回或撤回的申请可重新建立草稿")
		}
		return staffRequest(st, u, M{"booking": def(raw, "booking", r["booking"]), "approverId": def(raw, "approverId", r["approverId"]), "previousRequestId": r["id"]}, "draft")
	case "transfer":
		requireAdmin(u)
		if s(r, "status") != "pending" {
			fail(409, "仅待审批申请可转交")
		}
		id := txt(raw["approverId"], 64, true)
		m := find(st.Members, id)
		if m == nil || !yes(m, "active") || !containsStrings([]string{"admin", "coordinator"}, s(m, "role")) {
			fail(400, "审批人无效")
		}
		r["approverId"] = id
	default:
		fail(400, "申请动作无效")
	}
	r["version"] = randomID(16)
	r["updatedAt"] = now
	labels := map[string]string{"submit": "提交申请", "withdraw": "撤回申请", "approve": "通过预约审批", "deny": "驳回预约申请", "transfer": "转交审批"}
	staffAudit(st, u, labels[action], s(r, "id"), s(r, "reason"))
	return s(r, "id")
}

func staffChange(st *State, u User, raw M, action string) {
	b := item(st.Bookings, s(raw, "id"))
	if !owns(u, b) {
		fail(403, "只能管理本人主导的业务")
	}
	previous := clone(b)
	if action == "cancel" && s(b, "status") == "cancelled" && s(raw, "confirm") == "确认" {
		return
	}
	if s(b, "updatedAt") != s(raw, "version") {
		fail(409, "预约已变化，请重新核对")
	}
	if s(b, "kind") != "shoot" || s(b, "status") == "completed" || s(b, "status") == "cancelled" {
		fail(409, "此预约不能从协作入口改期或取消")
	}
	if s(raw, "confirm") != "确认" {
		fail(400, "请核对摘要后输入确认")
	}
	if action == "cancel" {
		reason := txt(raw["reason"], 500, true)
		b["status"] = "cancelled"
		b["cancellationReason"] = reason
		refreshClientConfirmation(b, previous)
		staffAudit(st, u, "取消预约", s(b, "id"), reason)
	} else if action == "reschedule" {
		next := merge(b, M{"start": timestamp(raw["start"]), "end": timestamp(raw["end"]), "location": textField(raw, "location", 200)})
		checked := bookingInput(next)
		next = merge(next, checked)
		if s(next, "location") != s(b, "location") {
			next["locationPoint"] = nil
		}
		ensureBooking(*st, next, u)
		refreshClientConfirmation(next, b)
		if yes(next, "staffManaged") {
			staffStartConfirmationRound(next, "")
		} else {
			applyConfirmation(next, b, User{}, staffNow())
		}
		for k, v := range next {
			b[k] = v
		}
		staffAudit(st, u, "改期预约", s(b, "id"), "原："+staffSummary(previous))
	} else {
		fail(400, "变更动作无效")
	}
	b["staffVersion"] = randomID(16)
	b["updatedAt"] = staffNow()
}

func staffQuery(st State, u User, kind string, raw M) []M {
	out := []M{}
	day := s(raw, "date")
	if day == "" {
		day = time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	}
	day = dateInput(day)
	if kind == "today" || kind == "pending" || kind == "work" {
		rangeStart, _ := time.Parse("2006-01-02", day)
		from, to := rangeStart.AddDate(0, 0, -7).Format("2006-01-02"), rangeStart.AddDate(0, 0, 31).Format("2006-01-02")
		for _, b := range st.Bookings {
			if !containsStrings(staffParticipants(b), memberID(u)) || s(b, "status") == "cancelled" {
				continue
			}
			if kind == "pending" && !containsStrings(awaiting(b), memberID(u)) {
				continue
			}
			if kind == "today" && !(s(b, "start") < day+"T24:00" && s(b, "end") > day+"T00:00") {
				continue
			}
			if kind == "work" && (s(b, "kind") != "shoot" || s(b, "end") < from+"T00:00" || s(b, "start") >= to+"T00:00") {
				continue
			}
			out = append(out, M{"id": b["id"], "title": b["title"], "start": b["start"], "end": b["end"], "location": b["location"], "status": b["status"]})
		}
		if kind == "work" {
			sort.Slice(out, func(i, j int) bool {
				return s(out[i], "start") < s(out[j], "start") || (s(out[i], "start") == s(out[j], "start") && s(out[i], "id") < s(out[j], "id"))
			})
		}
		return out
	}
	ids := unique(raw["memberIds"], 22, "查询人员")
	if len(ids) == 0 {
		ids = []any{memberID(u)}
	}
	if !manages(u) {
		if len(ids) != 1 || ids[0] != memberID(u) {
			fail(403, "只能查询本人的档期")
		}
	}
	days := int(integer(def(raw, "days", 1), 1, 31, "查询天数"))
	duration := int(integer(def(raw, "duration", 60), 5, 1440, "拍摄分钟数"))
	if !manages(u) && !canRunBusiness(u) {
		return staffQuery(st, u, "today", M{"date": day})
	}
	start, _ := time.Parse("2006-01-02", day)
	schedule := newPersonnelSchedule(st)
	for d := 0; d < days; d++ {
		date := start.AddDate(0, 0, d).Format("2006-01-02")
		available := schedule.freeMinutes(ids, date)
		for i := 0; i < 1440; {
			if !available[i] {
				i++
				continue
			}
			j := i
			for j < 1440 && available[j] {
				j++
			}
			if j-i >= duration {
				out = append(out, M{"date": date, "start": staffTime(i), "end": staffTime(j)})
			}
			i = j
		}
	}
	return out
}
func staffMinute(v string) int { var h, m int; fmt.Sscanf(v, "%d:%d", &h, &m); return h*60 + m }
func staffTime(v int) string   { return fmt.Sprintf("%02d:%02d", v/60, v%60) }
