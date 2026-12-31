package main

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func staffExternalUUID() string {
	x := []byte(randomID(16))
	x[12] = '4'
	x[16] = 'a'
	return string(x[:8]) + "-" + string(x[8:12]) + "-" + string(x[12:16]) + "-" + string(x[16:20]) + "-" + string(x[20:])
}
func staffExternalRetireMember(tx *sql.Tx, id string) {
	_, err := tx.Exec("UPDATE app_staff_external SET body=json_set(body,'$.active',json('false')),status=CASE WHEN status='uncertain' THEN status ELSE 'pending' END,attempts=0,next_at=0 WHERE member_id=? AND kind IN ('task','calendar') AND json_extract(body,'$.active')=1", id)
	must(err)
}
func staffExecutionIndex(st State) map[string]M {
	out := map[string]M{}
	for _, r := range st.StaffWorkflows {
		if s(r, "kind") == "audit" && containsStrings([]string{"完成岗位任务", "恢复岗位任务"}, s(r, "action")) {
			out[s(r, "recordId")+":"+s(r, "round")+":"+s(r, "ownerId")] = M{"done": s(r, "action") == "完成岗位任务", "notes": s(r, "reason"), "at": s(r, "createdAt"), "source": s(r, "source")}
		}
	}
	return out
}
func staffExecutionFrom(index map[string]M, b M, id string) M {
	if r := index[s(b, "id")+":"+s(b, "staffRound")+":"+id]; r != nil {
		return merge(r, M{})
	}
	return M{"done": false}
}
func staffExecution(st State, b M, id string) M {
	for i := len(st.StaffWorkflows) - 1; i >= 0; i-- {
		r := st.StaffWorkflows[i]
		if s(r, "kind") == "audit" && s(r, "recordId") == s(b, "id") && s(r, "ownerId") == id && s(r, "round") == s(b, "staffRound") && containsStrings([]string{"完成岗位任务", "恢复岗位任务"}, s(r, "action")) {
			return M{"done": s(r, "action") == "完成岗位任务", "notes": s(r, "reason"), "at": s(r, "createdAt"), "source": s(r, "source")}
		}
	}
	return M{"done": false}
}
func staffRecordExecution(st *State, u User, b M, round string, done bool, notes string) {
	if !yes(b, "staffManaged") || s(b, "staffRound") != round || !containsStrings(staffParticipants(b), memberID(u)) || !containsStrings([]string{"confirmed", "completed"}, s(b, "status")) {
		fail(409, "岗位任务安排已变化，请重新核对")
	}
	state := staffExecution(*st, b, memberID(u))
	notes = txt(notes, 1000, false)
	if yes(state, "done") == done && s(state, "notes") == notes {
		return
	}
	action := "恢复岗位任务"
	if done {
		action = "完成岗位任务"
	}
	staffAudit(st, u, action, s(b, "id"), notes)
}
func staffExternalMillis(text string) string {
	t, err := time.ParseInLocation("2006-01-02T15:04", text, time.FixedZone("Asia/Shanghai", 8*3600))
	must(err)
	return fmt.Sprint(t.UnixMilli())
}
func staffExternalUpsert(tx *sql.Tx, cfg feishuAppConfig, kind, booking, member, generation string, body M, canCreate bool) {
	var id, old, status string
	err := tx.QueryRow("SELECT id,body,status FROM app_staff_external WHERE app_id=? AND tenant=? AND kind=? AND booking_id=? AND member_id=? AND generation=?", cfg.AppID, cfg.TenantKey, kind, booking, member, generation).Scan(&id, &old, &status)
	if err == sql.ErrNoRows {
		if !canCreate {
			return
		}
		_, err = tx.Exec("INSERT INTO app_staff_external(id,app_id,tenant,kind,booking_id,member_id,generation,body,create_token) VALUES(?,?,?,?,?,?,?,?,?)", randomID(16), cfg.AppID, cfg.TenantKey, kind, booking, member, generation, jsonText(body), staffExternalUUID())
		must(err)
		return
	}
	must(err)
	if old == jsonText(body) {
		return
	}
	if status == "cancelled" && yes(body, "active") && !canCreate {
		return
	}
	if status == "cancelled" && yes(body, "active") && kind != "bitable" {
		_, err = tx.Exec("UPDATE app_staff_external SET remote_id='',attendee_id='',synced_body='',create_body='',create_token=? WHERE id=?", staffExternalUUID(), id)
		must(err)
	}
	_, err = tx.Exec("UPDATE app_staff_external SET body=?,status=CASE WHEN status='uncertain' THEN status ELSE 'pending' END,attempts=0,next_at=0,error=CASE WHEN status='uncertain' THEN error ELSE '' END WHERE id=?", jsonText(body), id)
	must(err)
}
func (a *App) staffExternalPlan(st *State, old State, tx *sql.Tx) {
	options := readStaffExternalConfig(tx)
	if !options.Tasks && !options.Calendar && !options.Bitable {
		return
	}
	cfg, _ := readFeishuAppConfigSnapshot(tx)
	if cfg.AppID == "" || cfg.TenantKey == "" {
		return
	}
	previous := staffRecordsByID(old.Bookings)
	current := staffRecordsByID(st.Bookings)
	previousMembers := staffRecordsByID(old.Members)
	changedMembers := map[string]bool{}
	for _, m := range st.Members {
		if jsonText(previousMembers[s(m, "id")]) != jsonText(m) {
			changedMembers[s(m, "id")] = true
		}
	}
	touched := map[string]bool{}
	for _, b := range st.Bookings {
		if jsonText(previous[s(b, "id")]) != jsonText(b) {
			touched[s(b, "id")] = true
		}
		for _, id := range staffParticipants(b) {
			if changedMembers[id] {
				touched[s(b, "id")] = true
			}
		}
	}
	for id := range previous {
		if current[id] == nil {
			touched[id] = true
		}
	}
	priorHistory := staffRecordsByID(old.StaffWorkflows)
	executions := staffExecutionIndex(*st)
	for _, r := range st.StaffWorkflows {
		if priorHistory[s(r, "id")] == nil && containsStrings([]string{"完成岗位任务", "恢复岗位任务"}, s(r, "action")) {
			touched[s(r, "recordId")] = true
		}
	}
	for id := range touched {
		b := current[id]
		expected := map[string]bool{}
		if b != nil && yes(b, "staffManaged") && s(b, "status") != "cancelled" {
			canCreate := s(b, "status") == "confirmed" && s(b, "end") >= staffToday()+"T00:00"
			for _, member := range staffParticipants(b) {
				open, generation := staffBinding(tx, cfg, member)
				if open == "" {
					continue
				}
				work := staffExecutionFrom(executions, b, member)
				title := s(b, "title") + " · " + staffRoleText(b, member)
				if s(b, "status") == "pending" {
					title = "[待重新确认] " + title
				}
				body := M{"active": true, "round": s(b, "staffRound"), "title": title, "description": staffSummary(b) + "\n你的岗位：" + staffRoleText(b, member) + "\n工作要求：" + s(b, "crewNotes") + "\n系统预约编号：" + id + "\n系统人员编号：" + member + "\n", "start": staffExternalMillis(s(b, "start")), "end": staffExternalMillis(s(b, "end")), "bookingStatus": s(b, "status"), "openId": open, "bindingGeneration": generation, "done": yes(work, "done"), "notes": s(work, "notes")}
				if options.Tasks {
					staffExternalUpsert(tx, cfg, "task", id, member, generation, body, canCreate)
					expected["task:"+member+":"+generation] = true
				}
				if options.Calendar {
					calendarBody := clone(body)
					calendarBody["calendarId"] = options.CalendarID
					delete(calendarBody, "done")
					delete(calendarBody, "notes")
					g := generation + ":" + options.CalendarID
					staffExternalUpsert(tx, cfg, "calendar", id, member, g, calendarBody, canCreate)
					expected["calendar:"+member+":"+g] = true
				}
			}
		}
		if b != nil && yes(b, "staffManaged") && options.Bitable {
			names := []string{}
			progress := []string{}
			for _, member := range staffParticipants(b) {
				names = append(names, memberName(*st, member))
				label := "未完成"
				if yes(staffExecutionFrom(executions, b, member), "done") {
					label = "已完成"
				}
				progress = append(progress, memberName(*st, member)+"："+label)
			}
			body := M{"active": true, "bookingStatus": s(b, "status"), "baseToken": options.BaseToken, "tableId": options.TableID, "fields": M{"预约编号": id, "拍摄主题": s(b, "title"), "开始时间": s(b, "start"), "结束时间": s(b, "end"), "地点": notificationLocation(b), "人员": strings.Join(names, "、"), "状态": staffStatusName(s(b, "status")), "执行进度": strings.Join(progress, "；")}}
			generation := options.BaseToken + ":" + options.TableID
			staffExternalUpsert(tx, cfg, "bitable", id, "", generation, body, s(b, "status") == "confirmed" && s(b, "end") >= staffToday()+"T00:00")
			expected["bitable::"+generation] = true
		}
		rows, err := tx.Query("SELECT id,kind,member_id,generation,body FROM app_staff_external WHERE app_id=? AND tenant=? AND booking_id=?", cfg.AppID, cfg.TenantKey, id)
		must(err)
		retired := []M{}
		for rows.Next() {
			var key, kind, member, generation, raw string
			must(rows.Scan(&key, &kind, &member, &generation, &raw))
			if expected[kind+":"+member+":"+generation] || !(kind == "task" && options.Tasks || kind == "calendar" && options.Calendar || kind == "bitable" && options.Bitable) {
				continue
			}
			body := M{}
			must(jsonUnmarshal(raw, &body))
			if !yes(body, "active") {
				continue
			}
			body["active"] = false
			retired = append(retired, M{"id": key, "body": jsonText(body)})
		}
		must(rows.Err())
		rows.Close()
		for _, r := range retired {
			_, err = tx.Exec("UPDATE app_staff_external SET body=?,status=CASE WHEN status='uncertain' THEN status ELSE 'pending' END,attempts=0,next_at=0 WHERE id=?", r["body"], r["id"])
			must(err)
		}
	}
}

func staffToday() string {
	return time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01-02")
}
