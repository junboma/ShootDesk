package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func jsonUnmarshal(raw string, out any) error { return json.Unmarshal([]byte(raw), out) }
func staffNumber(v any) any {
	if text, ok := v.(string); ok {
		n, e := strconv.Atoi(text)
		if e != nil {
			fail(400, "请填写有效整数")
		}
		return float64(n)
	}
	return v
}

func staffPlain(text string) M { return M{"tag": "plain_text", "content": text} }
func staffDiv(text string) M   { return M{"tag": "div", "text": staffPlain(text)} }
func staffCard(title, content string) M {
	return M{"config": M{"wide_screen_mode": true, "update_multi": true}, "header": M{"template": "blue", "title": staffPlain(title)}, "elements": []any{staffDiv(content)}}
}
func staffElements(card M, els ...any) { card["elements"] = append(arr(card["elements"]), els...) }
func staffInput(name, label, value string, required bool) M {
	return M{"tag": "input", "name": name, "label": staffPlain(label), "placeholder": staffPlain(label), "default_value": value, "required": required, "max_length": 500}
}
func staffSelect(name, label string, options []any, multiple bool) M {
	tag := "select_static"
	if multiple {
		tag = "multi_select_static"
	}
	return M{"tag": tag, "name": name, "placeholder": staffPlain(label), "options": options}
}
func staffOption(value, label string) M { return M{"value": value, "text": staffPlain(label)} }

type staffCardBuilder struct {
	tx              *sql.Tx
	cfg             feishuAppConfig
	rev             string
	u               User
	job, generation string
}

func (builder staffCardBuilder) button(label string, cmd M, submit bool) M {
	token := randomID(24)
	_, err := builder.tx.Exec("INSERT INTO app_staff_actions VALUES(?,?,?,?,?,?,?)", token, memberID(builder.u), builder.generation, builder.rev, jsonText(cmd), builder.job, time.Now().Add(30*24*time.Hour).Unix())
	must(err)
	b := M{"tag": "button", "text": staffPlain(label), "type": "primary", "value": M{"staff_action": token}}
	if submit {
		b["text"] = M{"tag": "lark_md", "content": label}
		b["action_type"] = "form_submit"
		b["name"] = "submit_" + token[:8]
	}
	return b
}
func (builder staffCardBuilder) form(name string, fields []any, label string, cmd M) M {
	fields = append(fields, builder.button(label, cmd, true))
	return M{"tag": "form", "name": name, "elements": fields}
}

func (a *App) staffQueue(tx *sql.Tx, cfg feishuAppConfig, rev string, u User, key, signature string, card M, build func(staffCardBuilder, M)) {
	open, generation := staffBinding(tx, cfg, memberID(u))
	if open == "" {
		return
	}
	logical := rev + ":" + generation + ":" + key
	var id, body, status string
	err := tx.QueryRow("SELECT id,body,status FROM app_staff_jobs WHERE logical_key=?", logical).Scan(&id, &body, &status)
	if err != nil && err != sql.ErrNoRows {
		must(err)
	}
	if err == nil {
		var previous M
		_ = jsonUnmarshal(body, &previous)
		if s(previous, "_signature") == signature && status != "cancelled" {
			return
		}
	}
	if id == "" {
		id = randomID(16)
	}
	var count int
	must(tx.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE status IN ('pending','sending')").Scan(&count))
	if count >= 5000 && !containsStrings([]string{"pending", "sending"}, status) {
		staffOverflow(tx)
		return
	}
	_, err = tx.Exec("DELETE FROM app_staff_actions WHERE job_id=? OR expires<?", id, time.Now().Unix())
	must(err)
	_, err = tx.Exec("DELETE FROM app_staff_action_receipts WHERE expires<?", time.Now().Unix())
	must(err)
	if build != nil {
		build(staffCardBuilder{tx: tx, cfg: cfg, rev: rev, u: u, job: id, generation: generation}, card)
	}
	card["_signature"] = signature
	if len(jsonText(card)) > 28000 {
		fail(400, "卡片内容过长，请缩小查询范围或在网页处理")
	}
	_, err = tx.Exec(`INSERT INTO app_staff_jobs(id,logical_key,member_id,generation,app_revision,body,updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(logical_key) DO UPDATE SET body=excluded.body,status='pending',attempts=0,next_at=0,error='',updated_at=excluded.updated_at`, id, logical, memberID(u), generation, rev, jsonText(card), time.Now().Unix())
	must(err)
}
func staffOverflow(tx *sql.Tx) {
	_, e := tx.Exec("INSERT INTO app_notification_overflow(id,skipped,last_at) VALUES(1,1,?) ON CONFLICT(id) DO UPDATE SET skipped=skipped+1,last_at=excluded.last_at", time.Now().Unix())
	must(e)
}
func staffMemberUser(st State, id string) User {
	m := find(st.Members, id)
	return User{MemberID: id, Role: s(m, "role"), Name: s(m, "name"), WorkRoles: memberWorkRoles(m), BusinessAccess: memberBusinessPermission(m)}
}
func staffSummary(b M) string {
	return "工作：" + s(b, "title") + "\n时间：" + formatNotificationTime(s(b, "start")) + " 至 " + formatNotificationTime(s(b, "end")) + "（北京时间）\n地点：" + notificationLocation(b)
}

func (a *App) staffSync(st *State, old State, tx *sql.Tx) {
	seeding := old.Bookings == nil && old.StaffWorkflows == nil
	if !yes(st.Settings, "staffCollaborationEnabled") {
		return
	}
	cfg, rev := readFeishuAppConfigSnapshot(tx)
	if cfg.TenantKey == "" {
		return
	}
	a.staffExternalPlan(st, old, tx)
	previousBookings := staffRecordsByID(old.Bookings)
	currentBookings := staffRecordsByID(st.Bookings)
	previousWorkflows := staffRecordsByID(old.StaffWorkflows)
	executionIndex := staffExecutionIndex(*st)
	executionChanged := map[string]bool{}
	for _, r := range st.StaffWorkflows {
		if previousWorkflows[s(r, "id")] == nil && containsStrings([]string{"完成岗位任务", "恢复岗位任务"}, s(r, "action")) {
			executionChanged[s(r, "recordId")] = true
		}
	}
	for _, b := range st.Bookings {
		if !yes(b, "staffManaged") {
			continue
		}
		if seeding && containsStrings([]string{"completed", "cancelled"}, s(b, "status")) {
			continue
		}
		previous := previousBookings[s(b, "id")]
		if previous != nil && !executionChanged[s(b, "id")] && jsonText(b) == jsonText(previous) && staffOwner(*st, b) == staffOwner(old, previous) {
			continue
		}
		recipients := staffParticipants(b)
		if previous != nil {
			for _, id := range staffParticipants(previous) {
				if !containsStrings(recipients, id) {
					recipients = append(recipients, id)
				}
			}
		}
		for _, id := range recipients {
			m := find(st.Members, id)
			if m == nil || !yes(m, "active") {
				continue
			}
			u := staffMemberUser(*st, id)
			state := "待你确认"
			active := containsStrings(awaiting(b), id)
			if !containsStrings(staffParticipants(b), id) {
				state = "你已不再参与此任务"
			} else if s(b, "status") == "cancelled" {
				state = "预约已取消"
			} else if s(b, "status") == "completed" {
				state = "拍摄已完成"
			} else if s(confirmationState(b), id) != "" {
				state = "你已确认接单"
			}
			roleText := staffRoleText(b, id)
			if roleText == "" {
				roleText = staffRoleText(previous, id)
			}
			content := staffSummary(b) + "\n你的岗位：" + roleText + "\n工作要求：" + s(b, "crewNotes") + "\n状态：" + state
			work := staffExecutionFrom(executionIndex, b, id)
			if yes(work, "done") {
				content += "\n岗位执行：已完成"
			} else {
				content += "\n岗位执行：未完成"
			}
			if s(work, "notes") != "" {
				content += "\n执行回填：" + s(work, "notes")
			}
			if at := s(confirmationState(b), id); at != "" && containsStrings(staffParticipants(b), id) {
				content += "\n确认人：" + memberName(*st, id) + "\n确认时间：" + staffFormatMoment(at) + "（北京时间）"
			}
			if s(b, "cancellationReason") != "" {
				content += "\n取消原因：" + s(b, "cancellationReason")
			}
			card := staffCard("拍摄档期 · "+state, content)
			signature := jsonText(M{"version": b["staffVersion"], "state": state, "content": content})
			a.staffQueue(tx, cfg, rev, u, "booking:"+s(b, "id"), signature, card, func(builder staffCardBuilder, card M) {
				if cfg.DetailBaseURL != "" {
					staffElements(card, M{"tag": "action", "actions": []any{M{"tag": "button", "text": staffPlain("查看预约详情"), "url": cfg.DetailBaseURL + prefix + "/#booking=" + s(b, "id")}}})
				}
				if active {
					staffElements(card, M{"tag": "action", "actions": []any{builder.button("确认接单", M{"action": "accept", "id": b["id"], "version": b["staffVersion"]}, false), builder.button("无法接单", M{"action": "reject-form", "id": b["id"], "version": b["staffVersion"]}, false)}})
				}
				if containsStrings([]string{"confirmed", "completed"}, s(b, "status")) && containsStrings(staffParticipants(b), id) {
					staffElements(card, M{"tag": "action", "actions": []any{builder.button("回填岗位任务", M{"action": "work-complete-form", "id": b["id"], "round": b["staffRound"]}, false)}})
				}
				if owns(u, b) && s(b, "status") != "cancelled" && s(b, "status") != "completed" {
					staffElements(card, M{"tag": "action", "actions": []any{builder.button("改期", M{"action": "reschedule-form", "id": b["id"], "version": b["updatedAt"]}, false), builder.button("取消预约", M{"action": "cancel-form", "id": b["id"], "version": b["updatedAt"]}, false)}})
				}
			})
		}
		if owner := staffOwner(*st, b); owner != "" {
			progress := []string{}
			for _, id := range staffParticipants(b) {
				label := "待确认"
				if s(confirmationState(b), id) != "" {
					label = "已接单"
				}
				progress = append(progress, memberName(*st, id)+"："+label)
			}
			a.staffQueue(tx, cfg, rev, staffMemberUser(*st, owner), "summary:"+s(b, "id"), s(b, "staffVersion")+":"+s(b, "updatedAt"), staffCard("人员确认进度", staffSummary(b)+"\n"+strings.Join(progress, "\n")+"\n预约状态："+staffStatusName(s(b, "status"))+"\n"+s(b, "cancellationReason")), nil)
		} else {
			for _, m := range st.Members {
				if yes(m, "active") && s(m, "role") == "admin" {
					a.staffQueue(tx, cfg, rev, staffMemberUser(*st, s(m, "id")), "orphan:"+s(b, "id"), s(b, "updatedAt"), staffCard("预约负责人已失效", staffSummary(b)+"\n请在网页协作中心选择有效负责人接管。\n"+s(b, "cancellationReason")), nil)
				}
			}
		}
	}
	// Deleted bookings get an inert replacement card, never a reconstructed task.
	for _, b := range old.Bookings {
		if yes(b, "staffManaged") && currentBookings[s(b, "id")] == nil {
			for _, id := range staffParticipants(b) {
				a.staffQueue(tx, cfg, rev, staffMemberUser(*st, id), "booking:"+s(b, "id"), "deleted", staffCard("任务已失效", "预约已删除，旧任务不能继续操作。"), nil)
			}
		}
	}
	for _, r := range st.StaffWorkflows {
		if !seeding && s(r, "kind") == "audit" && previousWorkflows[s(r, "id")] == nil && containsStrings([]string{"确认接单", "自动改派", "自动取消预约"}, s(r, "action")) {
			if b := currentBookings[s(r, "recordId")]; b != nil {
				if owner := staffOwner(*st, b); owner != "" {
					a.staffQueue(tx, cfg, rev, staffMemberUser(*st, owner), "feedback:"+s(r, "id"), s(r, "id"), staffCard("人员反馈 · "+s(r, "action"), staffSummary(b)+"\n操作人："+s(r, "actorName")+"\n"+s(r, "reason")+"\n当前状态："+staffStatusName(s(b, "status"))), nil)
				}
			}
		}
		if s(r, "kind") != "request" {
			continue
		}
		if seeding && !containsStrings([]string{"draft", "pending"}, s(r, "status")) {
			continue
		}
		previous := previousWorkflows[s(r, "id")]
		if previous != nil && jsonText(previous) == jsonText(r) {
			continue
		}
		a.staffRequestCard(st, tx, cfg, rev, r, s(r, "ownerId"))
		if s(r, "approverId") != s(r, "ownerId") {
			a.staffRequestCard(st, tx, cfg, rev, r, s(r, "approverId"))
		}
	}
}
func staffStatusName(status string) string {
	if label := map[string]string{"pending": "待人员确认", "confirmed": "已确认", "completed": "已拍摄", "cancelled": "已取消", "draft": "草稿", "approved": "已通过", "rejected": "已驳回", "withdrawn": "已撤回"}[status]; label != "" {
		return label
	}
	return status
}
func (a *App) staffRequestCard(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, r M, id string) {
	u := staffMemberUser(*st, id)
	content := staffSummary(obj(r["booking"])) + "\n申请人：" + memberName(*st, s(r, "ownerId")) + "\n审批人：" + memberName(*st, s(r, "approverId")) + "\n申请状态：" + staffStatusName(s(r, "status")) + "\n原因：" + s(r, "reason")
	if s(r, "processedBy") != "" {
		content += "\n处理人：" + memberName(*st, s(r, "processedBy")) + "\n处理时间：" + staffFormatMoment(s(r, "processedAt")) + "（北京时间）"
	}
	a.staffQueue(tx, cfg, rev, u, "request:"+s(r, "id"), s(r, "version"), staffCard("预约申请", content), func(builder staffCardBuilder, card M) {
		if s(r, "status") == "approved" && s(r, "bookingId") != "" && cfg.DetailBaseURL != "" {
			staffElements(card, M{"tag": "action", "actions": []any{M{"tag": "button", "text": staffPlain("查看正式预约"), "url": cfg.DetailBaseURL + prefix + "/#booking=" + s(r, "bookingId")}}})
		}
		cmd := M{"id": r["id"], "version": r["version"]}
		buttons := []any{}
		if s(r, "status") == "draft" && id == s(r, "ownerId") {
			buttons = append(buttons, builder.button("确认摘要并提交审批", merge(cmd, M{"action": "request-submit"}), false))
		}
		if s(r, "status") == "pending" && id == s(r, "approverId") && (manages(u) || owns(u, obj(r["booking"]))) {
			buttons = append(buttons, builder.button("确认预约", merge(cmd, M{"action": "request-approve"}), false), builder.button("驳回", merge(cmd, M{"action": "deny-form"}), false))
		}
		if s(r, "status") == "pending" && id == s(r, "ownerId") {
			buttons = append(buttons, builder.button("撤回申请", merge(cmd, M{"action": "request-withdraw"}), false))
		}
		if containsStrings([]string{"rejected", "withdrawn"}, s(r, "status")) && id == s(r, "ownerId") {
			buttons = append(buttons, builder.button("调整后重新申请", merge(cmd, M{"action": "request-edit"}), false))
		}
		if len(buttons) > 0 {
			staffElements(card, M{"tag": "action", "actions": buttons})
		}
	})
}
func (a *App) staffMenu(tx *sql.Tx, cfg feishuAppConfig, rev string, u User, event string) {
	a.staffQueue(tx, cfg, rev, u, "menu:"+event, event, staffCard("拍摄档期 · 工作助手", "已绑定："+u.Name+"\n可直接发送：今日安排、我的任务、我的待确认、同步任务、查档期、新建预约、待审批。\n我的任务可分页查看近七天至未来三十天的安排并回填岗位完成。"), func(builder staffCardBuilder, card M) {
		buttons := []any{}
		for _, item := range [][2]string{{"今日安排", "today"}, {"我的任务", "work-page"}, {"我的待确认", "pending"}, {"同步任务", "sync-tasks"}, {"查档期", "query-form"}, {"新建预约", "create-form"}, {"待审批", "request-list"}, {"管理预约", "manage-list"}} {
			buttons = append(buttons, builder.button(item[0], M{"action": item[1]}, false))
		}
		for i := 0; i < len(buttons); i += 3 {
			staffElements(card, M{"tag": "action", "actions": buttons[i:min(i+3, len(buttons))]})
		}
	})
}
func staffOptions(st State, u User, kind string) []any {
	out := []any{}
	if kind == "customers" {
		access := newBusinessAccess(st, u)
		for _, m := range st.Customers {
			if access.customer(m) {
				out = append(out, staffOption(s(m, "id"), s(m, "name")))
			}
		}
		return out
	}
	for _, m := range st.Members {
		if !yes(m, "active") || s(m, "mergedInto") != "" {
			continue
		}
		id := s(m, "id")
		valid := false
		switch kind {
		case "manager":
			valid = containsStrings([]string{"admin", "coordinator"}, s(m, "role")) || (id == memberID(u) && canRunBusiness(u))
		case "all":
			valid = manages(u) || id == memberID(u)
		default:
			valid = (kind == "photographer" && memberCanRunBusiness(m) && (manages(u) || id == memberID(u))) || kind == "assistant" || (kind != "photographer" && memberWorks(m, kind))
		}
		if valid {
			out = append(out, staffOption(id, s(m, "name")))
		}
	}
	return out
}
func (a *App) staffCreateForm(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, event string, previous M) {
	if !canRunBusiness(u) {
		fail(403, "当前岗位不能新建预约")
	}
	b := obj(previous["booking"])
	fields := []any{staffInput("title", "工作主题", s(b, "title"), true), staffInput("start", "开始时间（北京时间 YYYY-MM-DDTHH:mm）", s(b, "start"), true), staffInput("end", "结束时间（北京时间 YYYY-MM-DDTHH:mm）", s(b, "end"), true), staffSelect("photographerId", "选择业务主导人", staffOptions(*st, u, "photographer"), false), staffSelect("makeupArtistId", "化妆师（可选）", staffOptions(*st, u, "makeup"), false), staffSelect("assistantIds", "协作人员（可多选）", staffOptions(*st, u, "assistant"), true), staffSelect("customerId", "选择已有客户（可选）", staffOptions(*st, u, "customers"), false), staffSelect("responsibleId", "负责人", staffOptions(*st, u, "manager"), false), staffSelect("approverId", "审批人", staffOptions(*st, u, "manager"), false), staffInput("location", "工作地点", s(b, "location"), false), staffInput("crewNotes", "协作工作要求", s(b, "crewNotes"), false), staffSelect("specifiedMemberIds", "客户指定人员（须在上面执行人员中）", staffOptions(*st, u, "all"), true)}
	// Feishu static selects have finite option budgets. Never silently truncate;
	// require the equivalent web form rather than leaking or dropping choices.
	for i, f := range fields {
		if len(arr(obj(f)["options"])) > 30 || (obj(f)["options"] != nil && len(jsonText(f)) > 3000) {
			name := s(obj(f), "name")
			fields[i] = staffInput(name+"Query", "搜索"+staffChoiceLabel(name)+"（姓名关键词，下一步分页选择）", "", name == "photographerId" || name == "responsibleId" || name == "approverId")
		}
	}
	a.staffQueue(tx, cfg, rev, u, "create:"+event, event, staffCard("新建预约申请", "填写安排后预览摘要，再提交审批。申请不正式占档；审批时重新校验。所有时间按北京时间填写。"), func(builder staffCardBuilder, card M) {
		staffElements(card, builder.form("booking_application", fields, "预览申请摘要", M{"action": "create-draft", "previousRequestId": s(previous, "id")}))
	})
}
func (a *App) staffQueryForm(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, event string) {
	fields := []any{staffInput("date", "开始日期 YYYY-MM-DD", time.Now().UTC().Add(8*time.Hour).Format("2006-01-02"), true), staffInput("days", "查询天数（1—31）", "1", true), staffInput("duration", "所需分钟（5—1440）", "60", true), staffSelect("memberIds", "查询人员（多选，取共同空档）", staffOptions(*st, u, "all"), true)}
	if len(arr(obj(fields[3])["options"])) > 30 || len(jsonText(fields[3])) > 3000 {
		fields[3] = staffInput("memberIdsQuery", "查询人员姓名关键词（下一步分页选择）", "", true)
	}
	a.staffQueue(tx, cfg, rev, u, "query-form:"+event, event, staffCard("查询档期", "按真实排班扣除占用，不展示他人的客户信息。"), func(builder staffCardBuilder, card M) {
		staffElements(card, builder.form("availability", fields, "查询可约时段", M{"action": "availability"}))
	})
}
func (a *App) staffQueryCard(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, kind string, raw M, event string) {
	if kind == "pending" {
		_, err := tx.Exec("UPDATE app_staff_jobs SET body=json_set(body,'$._signature',?) WHERE member_id=? AND logical_key LIKE '%booking:%'", "reissue:"+event, memberID(u))
		must(err)
		a.staffSync(st, State{}, tx)
	}
	rows := staffQuery(*st, u, kind, raw)
	workOffset, workNext := 0, 0
	if kind == "work" {
		workOffset = int(integer(def(raw, "offset", 0), 0, 30000, "页码"))
		workOffset = min(workOffset, len(rows))
		end := min(workOffset+8, len(rows))
		if end < len(rows) {
			workNext = end
		}
		rows = rows[workOffset:end]
	}
	if len(rows) == 0 {
		a.staffQueue(tx, cfg, rev, u, "query:"+event, event, staffCard("查询结果", "没有符合条件的安排或连续可约时段。最终以提交时校验为准。"), nil)
		return
	}
	for page := 0; page*8 < len(rows); page++ {
		end := min((page+1)*8, len(rows))
		lines := []string{}
		for _, r := range rows[page*8 : end] {
			if kind == "availability" {
				lines = append(lines, s(r, "date")+" "+s(r, "start")+"—"+s(r, "end"))
			} else {
				lines = append(lines, staffSummary(r)+"\n状态："+staffStatusName(s(r, "status")))
			}
		}
		a.staffQueue(tx, cfg, rev, u, fmt.Sprintf("query:%s:%d", event, page), event, staffCard(fmt.Sprintf("查询结果 %d/%d", page+1, (len(rows)+7)/8), strings.Join(lines, "\n\n")+"\n查询时间："+staffNow()+"\n最终以提交时校验为准。"), func(builder staffCardBuilder, card M) {
			if kind == "availability" {
				return
			}
			for index, r := range rows[page*8 : end] {
				b := find(st.Bookings, s(r, "id"))
				if b != nil && yes(b, "staffManaged") && containsStrings(staffParticipants(b), memberID(u)) && containsStrings([]string{"confirmed", "completed"}, s(b, "status")) {
					staffElements(card, M{"tag": "action", "actions": []any{builder.button(fmt.Sprintf("回填本页第%d项岗位", index+1), M{"action": "work-complete-form", "id": b["id"], "round": b["staffRound"]}, false)}})
				}
			}
			if kind == "work" {
				buttons := []any{}
				if workOffset > 0 {
					buttons = append(buttons, builder.button("上一页", M{"action": "work-page", "offset": max(0, workOffset-8)}, false))
				}
				if workNext > 0 {
					buttons = append(buttons, builder.button("下一页", M{"action": "work-page", "offset": workNext}, false))
				}
				if len(buttons) > 0 {
					staffElements(card, M{"tag": "action", "actions": buttons})
				}
			}
		})
	}
}
func (a *App) staffRequestList(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, event string, pages ...int) {
	rows := []M{}
	for _, r := range st.StaffWorkflows {
		if s(r, "kind") == "request" && (s(r, "ownerId") == memberID(u) || manages(u)) && s(r, "status") == "pending" {
			rows = append(rows, r)
		}
	}
	offset := 0
	if len(pages) > 0 {
		offset = max(pages[0], 0)
	}
	offset = min(offset, len(rows))
	end := min(offset+8, len(rows))
	options := []any{}
	for _, r := range rows[offset:end] {
		b := obj(r["booking"])
		options = append(options, staffOption(s(r, "id"), s(b, "start")+" · "+s(b, "title")))
	}
	a.staffQueue(tx, cfg, rev, u, "request-list:"+event, event, staffCard("待审批申请", fmt.Sprintf("共 %d 项，当前 %d—%d。选择后核对审批详情。", len(rows), min(offset+1, len(rows)), end)), func(builder staffCardBuilder, card M) {
		if len(options) > 0 {
			staffElements(card, builder.form("request_select", []any{staffSelect("requestId", "选择申请", options, false)}, "查看申请", M{"action": "request-show"}))
		}
		buttons := []any{}
		if offset > 0 {
			buttons = append(buttons, builder.button("上一页", M{"action": "request-list", "offset": max(0, offset-8)}, false))
		}
		if end < len(rows) {
			buttons = append(buttons, builder.button("下一页", M{"action": "request-list", "offset": end}, false))
		}
		if len(buttons) > 0 {
			staffElements(card, M{"tag": "action", "actions": buttons})
		}
	})
}

func (a *App) staffCommand(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, cmd, form M, event string) {
	action := s(cmd, "action")
	switch action {
	case "work-page":
		a.staffQueryCard(st, tx, cfg, rev, u, "work", M{"offset": staffNumber(def(cmd, "offset", 0))}, event)
	case "sync-tasks":
		staffRequestExternalCheck(tx, u)
		a.staffQueue(tx, cfg, rev, u, "manual-check:"+event, event, staffCard("已安排任务核对", "将按预算核对本人前后七天的关联任务。岗位回填也可从“我的任务”直接完成。"), nil)
	case "work-complete-form":
		b := item(st.Bookings, s(cmd, "id"))
		if s(b, "staffRound") != s(cmd, "round") || !containsStrings(staffParticipants(b), memberID(u)) || !containsStrings([]string{"confirmed", "completed"}, s(b, "status")) {
			fail(409, "任务已变化，请获取最新卡片")
		}
		a.staffQueue(tx, cfg, rev, u, "execution:"+event, event, staffCard("回填本人岗位任务", staffSummary(b)+"\n仅更新你的岗位执行状态，不代表整场拍摄完成。"), func(builder staffCardBuilder, card M) {
			staffElements(card, builder.form("work_complete", []any{staffInput("notes", "完成说明／异常备注（可选）", s(staffExecution(*st, b, memberID(u)), "notes"), false)}, "确认岗位已完成", merge(cmd, M{"action": "work-complete"})))
		})
	case "work-complete":
		staffRecordExecution(st, u, item(st.Bookings, s(cmd, "id")), s(cmd, "round"), true, s(form, "notes"))
	case "today", "pending":
		a.staffQueryCard(st, tx, cfg, rev, u, action, M{}, event)
	case "availability":
		raw := clone(form)
		raw["days"] = staffNumber(form["days"])
		raw["duration"] = staffNumber(form["duration"])
		if s(raw, "memberIdsQuery") != "" {
			raw["_staffQuery"] = true
			a.staffResolveDraft(st, tx, cfg, rev, u, raw, event, s(cmd, "operationId"), "")
		} else {
			a.staffQueryCard(st, tx, cfg, rev, u, "availability", raw, event)
		}
	case "query-form":
		a.staffQueryForm(st, tx, cfg, rev, u, event)
	case "create-form":
		a.staffCreateForm(st, tx, cfg, rev, u, event, nil)
	case "create-draft":
		delete(form, "_staffQuery")
		a.staffResolveDraft(st, tx, cfg, rev, u, form, event, "feishu:"+tokenHash(s(cmd, "operationId")), s(cmd, "previousRequestId"))
	case "candidate-page", "candidate-choose":
		draft := clone(obj(cmd["draftForm"]))
		name := s(cmd, "field")
		kind, multiple := staffChoiceKind(name)
		if kind == "" {
			fail(400, "候选字段无效")
		}
		if multiple {
			values := arr(draft[name])
			for _, v := range arr(form["selection"]) {
				if !contains(values, v.(string)) {
					values = append(values, v)
				}
			}
			draft[name] = values
		} else if s(form, "selection") != "" {
			draft[name] = s(form, "selection")
		}
		if action == "candidate-page" {
			a.staffCandidatePage(st, tx, cfg, rev, u, draft, event, s(cmd, "draftRequestId"), s(cmd, "previousRequestId"), name, int(integer(cmd["offset"], 0, 100000, "页码")))
		} else {
			delete(draft, name+"Query")
			a.staffResolveDraft(st, tx, cfg, rev, u, draft, event, s(cmd, "draftRequestId"), s(cmd, "previousRequestId"))
		}
	case "request-submit", "request-approve", "request-withdraw":
		staffRequest(st, u, cmd, strings.TrimPrefix(action, "request-"))
	case "request-edit":
		r := item(st.StaffWorkflows, s(cmd, "id"))
		if s(r, "ownerId") != memberID(u) {
			fail(403, "无权修改申请")
		}
		a.staffCreateForm(st, tx, cfg, rev, u, event, r)
	case "request-list":
		a.staffRequestList(st, tx, cfg, rev, u, event, int(integer(def(cmd, "offset", 0), 0, 100000, "页码")))
	case "request-show":
		r := item(st.StaffWorkflows, s(form, "requestId"))
		if s(r, "kind") != "request" || (!manages(u) && s(r, "ownerId") != memberID(u)) {
			fail(403, "无权查看此申请")
		}
		a.staffRequestCard(st, tx, cfg, rev, r, memberID(u))
	case "manage-list":
		if !canRunBusiness(u) {
			fail(403, "当前账号无独立业务权限")
		}
		rows := []M{}
		for _, b := range st.Bookings {
			if owns(u, b) && s(b, "kind") == "shoot" && !containsStrings([]string{"cancelled", "completed"}, s(b, "status")) {
				rows = append(rows, b)
			}
		}
		offset := int(integer(def(cmd, "offset", 0), 0, 30000, "页码"))
		offset = min(offset, len(rows))
		end := min(offset+8, len(rows))
		options := []any{}
		for _, b := range rows[offset:end] {
			options = append(options, staffOption(s(b, "id"), s(b, "start")+" · "+s(b, "title")))
		}
		a.staffQueue(tx, cfg, rev, u, "manage-page:"+event, event, staffCard("预约管理", fmt.Sprintf("共 %d 项，当前 %d—%d。选择后查看安排和操作。", len(rows), min(offset+1, len(rows)), end)), func(builder staffCardBuilder, card M) {
			if len(options) > 0 {
				staffElements(card, builder.form("manage_select", []any{staffSelect("bookingId", "选择预约", options, false)}, "查看预约", M{"action": "manage-detail"}))
			}
			buttons := []any{}
			if offset > 0 {
				buttons = append(buttons, builder.button("上一页", M{"action": "manage-list", "offset": max(0, offset-8)}, false))
			}
			if end < len(rows) {
				buttons = append(buttons, builder.button("下一页", M{"action": "manage-list", "offset": end}, false))
			}
			if len(buttons) > 0 {
				staffElements(card, M{"tag": "action", "actions": buttons})
			}
		})
	case "manage-detail":
		b := item(st.Bookings, s(form, "bookingId"))
		if !owns(u, b) {
			fail(403, "只能管理本人主导的业务")
		}
		if containsStrings([]string{"cancelled", "completed"}, s(b, "status")) {
			fail(409, "预约已结束")
		}
		a.staffQueue(tx, cfg, rev, u, "manage:"+s(b, "id"), s(b, "updatedAt"), staffCard("预约管理", staffSummary(b)), func(builder staffCardBuilder, card M) {
			staffElements(card, M{"tag": "action", "actions": []any{builder.button("改期", M{"action": "reschedule-form", "id": b["id"], "version": b["updatedAt"]}, false), builder.button("取消预约", M{"action": "cancel-form", "id": b["id"], "version": b["updatedAt"]}, false)}})
		})

	case "accept":
		staffRespond(st, u, item(st.Bookings, s(cmd, "id")), s(cmd, "version"), "accept", "")
	case "reject-form":
		b := item(st.Bookings, s(cmd, "id"))
		if s(b, "staffVersion") != s(cmd, "version") || !containsStrings(awaiting(b), memberID(u)) {
			fail(409, "当前人员任务已变化")
		}
		a.staffQueue(tx, cfg, rev, u, "reject:"+event, event, staffCard("无法接单", staffSummary(b)+"\n普通指派将自动寻找替补，无替补自动取消；客户指定人员拒单将直接取消整单。均不自动退款。"), func(builder staffCardBuilder, card M) {
			staffElements(card, builder.form("decline", []any{staffInput("reason", "无法接单原因", "", true)}, "确认无法接单", merge(cmd, M{"action": "reject"})))
		})
	case "reject":
		staffRespond(st, u, item(st.Bookings, s(cmd, "id")), s(cmd, "version"), "reject", s(form, "reason"))
	case "deny-form":
		a.staffQueue(tx, cfg, rev, u, "deny:"+event, event, staffCard("驳回申请", "请填写原因。"), func(builder staffCardBuilder, card M) {
			staffElements(card, builder.form("deny", []any{staffInput("reason", "驳回原因", "", true)}, "确认驳回", merge(cmd, M{"action": "deny"})))
		})
	case "deny":
		staffRequest(st, u, merge(cmd, M{"reason": form["reason"]}), "deny")
	case "reschedule-form", "cancel-form":
		b := item(st.Bookings, s(cmd, "id"))
		if !owns(u, b) {
			fail(403, "只能管理本人主导的业务")
		}
		// Opening a form is read-only. Load the current arrangement here so a
		// coworker's confirmation cannot strand otherwise valid task buttons.
		if containsStrings([]string{"cancelled", "completed"}, s(b, "status")) {
			fail(409, "预约已结束")
		}
		fields := []any{}
		if action == "reschedule-form" {
			fields = append(fields, staffInput("start", "新开始时间 YYYY-MM-DDTHH:mm", s(b, "start"), true), staffInput("end", "新结束时间 YYYY-MM-DDTHH:mm", s(b, "end"), true), staffInput("location", "新地点", s(b, "location"), false))
		} else {
			fields = append(fields, staffInput("reason", "取消原因", "", true))
		}
		content := staffSummary(b)
		if action == "cancel-form" {
			content += fmt.Sprintf("\n已登记净收款：¥%.2f；取消不会退款。", float64(bookingNet(*st, s(b, "id")))/100)
		}
		cmd = merge(cmd, M{"action": strings.TrimSuffix(action, "-form") + "-preview", "oldSummary": staffSummary(b), "version": b["updatedAt"]})
		a.staffQueue(tx, cfg, rev, u, "change:"+event, event, staffCard("核对原安排", content), func(builder staffCardBuilder, card M) {
			staffElements(card, builder.form("change", fields, "预览操作摘要", cmd))
		})
	case "reschedule-preview", "cancel-preview":
		b := item(st.Bookings, s(cmd, "id"))
		if !owns(u, b) {
			fail(403, "只能管理本人主导的业务")
		}
		if s(b, "updatedAt") != s(cmd, "version") {
			fail(409, "预约已变化")
		}
		payload := merge(cmd, form)
		payload["action"] = strings.TrimSuffix(action, "-preview") + "-commit"
		content := "原安排：\n" + s(cmd, "oldSummary") + "\n"
		if action == "reschedule-preview" {
			content += "新安排：\n" + formatNotificationTime(s(form, "start")) + " 至 " + formatNotificationTime(s(form, "end")) + "\n地点：" + s(form, "location")
		} else {
			content += "取消原因：" + s(form, "reason") + "\n不自动退款。"
		}
		a.staffQueue(tx, cfg, rev, u, "change-preview:"+event, event, staffCard("请再次核对", content), func(builder staffCardBuilder, card M) {
			staffElements(card, builder.form("confirm_change", []any{staffInput("confirm", "输入“确认”执行", "", true)}, "确认执行", payload))
		})
	case "reschedule-commit", "cancel-commit":
		staffChange(st, u, merge(cmd, M{"confirm": form["confirm"]}), strings.TrimSuffix(action, "-commit"))
	default:
		fail(400, "卡片动作不支持，请发送菜单")
	}
}
