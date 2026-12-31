package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type staffExternalJob struct {
	id, kind, booking, member, generation, raw, remote, token, createBody, synced, attendee, lease, revision string
	body                                                                                                     M
	cfg                                                                                                      feishuAppConfig
	poll                                                                                                     bool
	attempts                                                                                                 int
}

// Completed tasks are checked at most daily for two days. Unfinished tasks
// use the configured cadence only until one day after the assignment ends.
// Explicit user requests can cover the separately bounded seven-day window.
const staffExternalPollFilter = `app_id=? AND tenant=? AND kind='task' AND status IN ('synced','poll-failed') AND remote_id<>'' AND json_extract(body,'$.active')=1 AND json_extract(body,'$.bookingStatus') IN ('confirmed','completed') AND (check_requested=1 OR (cast(json_extract(body,'$.start') AS INTEGER)<=? AND ((coalesce(json_extract(body,'$.done'),0)=0 AND polled_at<? AND cast(json_extract(body,'$.end') AS INTEGER)>=?) OR (json_extract(body,'$.done')=1 AND polled_at<? AND cast(json_extract(body,'$.end') AS INTEGER)>=?)))) AND next_at<=?`

func staffExternalPollArgs(cfg feishuAppConfig, options staffExternalConfig) []any {
	now := time.Now()
	return []any{cfg.AppID, cfg.TenantKey, now.UnixMilli(), now.Unix() - int64(max(options.PollMinutes, 60))*60, now.Add(-24 * time.Hour).UnixMilli(), now.Add(-24 * time.Hour).Unix(), now.Add(-48 * time.Hour).UnixMilli(), now.Unix()}
}

func (a *App) staffExternalClaim() (job *staffExternalJob, err error) {
	defer func() {
		if r := recover(); r != nil {
			job = nil
			if e, ok := r.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("无法领取飞书同步")
			}
		}
	}()
	// Do not take SQLite's write reservation on an idle/disabled worker. All
	// configuration, identity and lease checks are repeated under the reservation.
	preflight := readStaffExternalConfig(a.Store.db)
	if preflight.MonthlyBudget <= 0 || (!preflight.Tasks && !preflight.Calendar && !preflight.Bitable) {
		return nil, nil
	}
	preConfig, _ := readFeishuAppConfigSnapshot(a.Store.db)
	var preSettings string
	must(a.Store.db.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&preSettings))
	preValues := M{}
	must(jsonUnmarshal(preSettings, &preValues))
	if !yes(preValues, "staffCollaborationEnabled") || !staffBudgetAvailable(a.Store.db, preConfig) {
		return nil, nil
	}
	nowBefore := time.Now().Unix()
	var due bool
	must(a.Store.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM app_staff_external WHERE app_id=? AND tenant=? AND ((status='pending' AND next_at<=? AND lease_until<=? AND ((kind='task' AND ?) OR (kind='calendar' AND ?) OR (kind='bitable' AND ?))) OR (status='sending' AND lease_until<?)))`, preConfig.AppID, preConfig.TenantKey, nowBefore, nowBefore, preflight.Tasks, preflight.Calendar, preflight.Bitable, nowBefore).Scan(&due))
	if !due && preflight.Tasks {
		must(a.Store.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM app_staff_external WHERE `+staffExternalPollFilter+`)`, staffExternalPollArgs(preConfig, preflight)...).Scan(&due))
	}
	if !due {
		return nil, nil
	}
	a.Store.writes.Lock()
	defer a.Store.writes.Unlock()
	tx, e := a.Store.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	_, e = tx.Exec("UPDATE studio_meta SET revision=revision WHERE id=1")
	must(e)
	var settings string
	must(tx.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&settings))
	values := M{}
	must(jsonUnmarshal(settings, &values))
	if !yes(values, "staffCollaborationEnabled") {
		return nil, nil
	}
	options := readStaffExternalConfig(tx)
	if options.MonthlyBudget <= 0 || (!options.Tasks && !options.Calendar && !options.Bitable) {
		return nil, nil
	}
	cfg, revision := readFeishuAppConfigSnapshot(tx)
	if cfg.AppID == "" || cfg.AppSecret == "" || cfg.TenantKey == "" {
		return nil, nil
	}
	if !staffBudgetAvailable(tx, cfg) {
		return nil, nil
	}
	now := time.Now().Unix()
	_, e = tx.Exec("UPDATE app_staff_external SET status=CASE WHEN remote_id='' THEN 'uncertain' ELSE 'pending' END,lease='',lease_until=0,error='上次进程中断；未取得资源编号的创建请先核对，禁止盲目重建' WHERE status='sending' AND lease_until<?", now)
	must(e)
	j := &staffExternalJob{cfg: cfg, revision: revision}
	query := `SELECT id,kind,booking_id,member_id,generation,body,remote_id,create_token,create_body,synced_body,attendee_id,attempts FROM app_staff_external WHERE app_id=? AND tenant=? AND status='pending' AND next_at<=? AND lease_until<=? AND ((kind='task' AND ?) OR (kind='calendar' AND ?) OR (kind='bitable' AND ?)) ORDER BY rowid LIMIT 1`
	e = tx.QueryRow(query, cfg.AppID, cfg.TenantKey, now, now, options.Tasks, options.Calendar, options.Bitable).Scan(&j.id, &j.kind, &j.booking, &j.member, &j.generation, &j.raw, &j.remote, &j.token, &j.createBody, &j.synced, &j.attendee, &j.attempts)
	if e == sql.ErrNoRows && options.Tasks {
		e = tx.QueryRow(`SELECT id,kind,booking_id,member_id,generation,body,remote_id,create_token,create_body,synced_body,attendee_id,attempts FROM app_staff_external WHERE `+staffExternalPollFilter+` ORDER BY polled_at,id LIMIT 1`, staffExternalPollArgs(cfg, options)...).Scan(&j.id, &j.kind, &j.booking, &j.member, &j.generation, &j.raw, &j.remote, &j.token, &j.createBody, &j.synced, &j.attendee, &j.attempts)
		j.poll = e == nil
	}
	if e == sql.ErrNoRows {
		must(tx.Commit())
		return nil, nil
	}
	must(e)
	j.body = M{}
	must(jsonUnmarshal(j.raw, &j.body))
	if j.member != "" && yes(j.body, "active") {
		open, generation := staffBinding(tx, cfg, j.member)
		if open != s(j.body, "openId") || generation != s(j.body, "bindingGeneration") {
			j.body["active"] = false
			j.raw = jsonText(j.body)
			j.poll = false
			_, e = tx.Exec("UPDATE app_staff_external SET body=? WHERE id=?", j.raw, j.id)
			must(e)
		}
	}
	if j.remote == "" && yes(j.body, "active") && s(j.body, "bookingStatus") != "confirmed" {
		_, e = tx.Exec("UPDATE app_staff_external SET status='waiting-confirmation' WHERE id=?", j.id)
		must(e)
		must(tx.Commit())
		return nil, nil
	}
	j.lease = randomID(16)
	j.attempts++
	_, e = tx.Exec("UPDATE app_staff_external SET status='sending',lease=?,lease_until=?,attempts=?,polled_at=CASE WHEN ? THEN ? ELSE polled_at END,check_requested=CASE WHEN ? THEN 0 ELSE check_requested END WHERE id=?", j.lease, now+60, j.attempts, j.poll, now, j.poll, j.id)
	must(e)
	if j.remote == "" && j.createBody == "" {
		j.createBody = j.raw
		_, e = tx.Exec("UPDATE app_staff_external SET create_body=? WHERE id=?", j.createBody, j.id)
		must(e)
	}
	must(tx.Commit())
	return j, nil
}
func staffSegment(id string) string { return url.PathEscape(id) }

func (a *App) staffExternalExecute(ctx context.Context, j *staffExternalJob) (remote, attendee string, completed *bool, err error) {
	remote, attendee = j.remote, j.attendee
	b := j.body
	if j.poll {
		var data M
		data, err = a.staffExternalAPI(ctx, j.cfg, "GET", "/task/v2/tasks/"+staffSegment(remote)+"?user_id_type=open_id", nil)
		if err == nil {
			task := obj(data["task"])
			stamp, validStamp := task["completed_at"].(string)
			if s(task, "guid") != remote || !validStamp || !match(`^[0-9]+$`, stamp) {
				return remote, attendee, nil, fmt.Errorf("任务详情缺少可核对的编号或完成状态")
			}
			if !staffExternalAssignee(task, s(j.body, "openId")) {
				return remote, attendee, nil, fmt.Errorf("飞书任务负责人已变化，未回填岗位状态")
			}
			v := stamp != "0"
			completed = &v
		}
		return
	}
	if !yes(b, "active") {
		if remote == "" {
			return
		}
		if j.kind == "task" {
			_, err = a.staffExternalAPI(ctx, j.cfg, "DELETE", "/task/v2/tasks/"+staffSegment(remote), nil)
		}
		if j.kind == "calendar" {
			_, err = a.staffExternalAPI(ctx, j.cfg, "DELETE", "/calendar/v4/calendars/"+staffSegment(s(b, "calendarId"))+"/events/"+staffSegment(remote), nil)
		}
		if j.kind == "bitable" {
			_, err = a.staffExternalAPI(ctx, j.cfg, "PUT", "/bitable/v1/apps/"+staffSegment(s(b, "baseToken"))+"/tables/"+staffSegment(s(b, "tableId"))+"/records/"+staffSegment(remote), M{"fields": M{"状态": "已取消或不再参与同步"}})
		}
		return
	}
	if remote == "" {
		b = M{}
		must(jsonUnmarshal(j.createBody, &b))
	}
	switch j.kind {
	case "task":
		body := M{"summary": s(b, "title"), "description": staffTaskDescription(s(b, "description")), "start": M{"timestamp": s(b, "start"), "is_all_day": false}, "due": M{"timestamp": s(b, "end"), "is_all_day": false}}
		if remote == "" {
			if yes(b, "done") {
				body["completed_at"] = fmt.Sprint(time.Now().UnixMilli())
			}
			body["members"] = []any{M{"id": s(b, "openId"), "type": "user", "role": "assignee"}}
			body["client_token"] = j.token
			data, e := a.staffExternalAPI(ctx, j.cfg, "POST", "/task/v2/tasks?user_id_type=open_id", body)
			err = e
			if e == nil {
				remote = s(obj(data["task"]), "guid")
				if remote == "" {
					err = staffOutboundError{uncertain: true}
				}
			}
		} else {
			delete(body, "description")
			fields := []string{"summary", "start", "due"}
			previous := M{}
			if j.synced != "" {
				must(jsonUnmarshal(j.synced, &previous))
			}
			if s(previous, "description") != s(b, "description") {
				data, e := a.staffExternalAPI(ctx, j.cfg, "GET", "/task/v2/tasks/"+staffSegment(remote)+"?user_id_type=open_id", nil)
				if e != nil {
					return remote, attendee, nil, e
				}
				task := obj(data["task"])
				if s(task, "guid") != remote || !staffExternalAssignee(task, s(b, "openId")) {
					return remote, attendee, nil, fmt.Errorf("任务负责人或编号变化，未覆盖内容")
				}
				merged, ok := staffMergeTaskDescription(s(task, "description"), s(b, "description"))
				if !ok {
					return remote, attendee, nil, fmt.Errorf("任务系统信息标记被改动或描述超限，请核对；个人备注未被覆盖")
				}
				body["description"] = merged
				fields = append(fields, "description")
			}
			if s(previous, "round") != s(b, "round") || yes(previous, "done") != yes(b, "done") {
				body["completed_at"] = "0"
				if yes(b, "done") {
					body["completed_at"] = fmt.Sprint(time.Now().UnixMilli())
				}
				fields = append(fields, "completed_at")
			}
			_, err = a.staffExternalAPI(ctx, j.cfg, "PATCH", "/task/v2/tasks/"+staffSegment(remote)+"?user_id_type=open_id", M{"task": body, "update_fields": fields})
		}
	case "calendar":
		path := "/calendar/v4/calendars/" + staffSegment(s(b, "calendarId")) + "/events"
		start, e := strconv.ParseInt(s(b, "start"), 10, 64)
		if e != nil {
			return remote, attendee, nil, fmt.Errorf("日程开始时间无效")
		}
		end, e := strconv.ParseInt(s(b, "end"), 10, 64)
		if e != nil {
			return remote, attendee, nil, fmt.Errorf("日程结束时间无效")
		}
		body := M{"summary": s(b, "title"), "description": s(b, "description"), "start_time": M{"timestamp": fmt.Sprint(start / 1000), "timezone": "Asia/Shanghai"}, "end_time": M{"timestamp": fmt.Sprint(end / 1000), "timezone": "Asia/Shanghai"}}
		if remote == "" {
			body["visibility"] = "private"
			body["vchat"] = M{"vc_type": "no_meeting"}
			data, e := a.staffExternalAPI(ctx, j.cfg, "POST", path+"?idempotency_key="+url.QueryEscape(j.token), body)
			err = e
			if e == nil {
				remote = s(obj(data["event"]), "event_id")
				if remote == "" {
					err = staffOutboundError{uncertain: true}
				}
			}
		} else {
			_, err = a.staffExternalAPI(ctx, j.cfg, "PATCH", path+"/"+staffSegment(remote), body)
		}
		// Persist the event ID before the separate invitation request. A crash
		// here must never cause the calendar event to be recreated.
	case "bitable":
		path := "/bitable/v1/apps/" + staffSegment(s(b, "baseToken")) + "/tables/" + staffSegment(s(b, "tableId")) + "/records"
		if remote == "" {
			data, e := a.staffExternalAPI(ctx, j.cfg, "POST", path+"?client_token="+url.QueryEscape(j.token), M{"fields": b["fields"]})
			err = e
			if e == nil {
				remote = s(obj(data["record"]), "record_id")
				if remote == "" {
					err = staffOutboundError{uncertain: true}
				}
			}
		} else {
			_, err = a.staffExternalAPI(ctx, j.cfg, "PUT", path+"/"+staffSegment(remote), M{"fields": b["fields"]})
		}
	}
	return
}

func (a *App) staffExternalFinish(j *staffExternalJob, remote, attendee string, completed *bool, failure error) {
	if completed != nil && failure == nil {
		_, err := a.Store.changeTxMode("", true, func(st *State, tx *sql.Tx) {
			var raw, lease, status string
			must(tx.QueryRow("SELECT body,lease,status FROM app_staff_external WHERE id=?", j.id).Scan(&raw, &lease, &status))
			if raw != j.raw || lease != j.lease || status != "sending" || !yes(st.Settings, "staffCollaborationEnabled") {
				return
			}
			cfg, rev := readFeishuAppConfigSnapshot(tx)
			if rev != j.revision {
				return
			}
			open, generation := staffBinding(tx, cfg, j.member)
			b := find(st.Bookings, j.booking)
			if open != s(j.body, "openId") || generation != s(j.body, "bindingGeneration") || b == nil || s(b, "staffRound") != s(j.body, "round") || !containsStrings([]string{"confirmed", "completed"}, s(b, "status")) {
				return
			}
			old := clone(*st)
			u := staffMemberUser(*st, j.member)
			u.ActionSource = "feishu-task"
			u.Name = "飞书任务状态同步"
			state := staffExecution(*st, b, j.member)
			staffRecordExecution(st, u, b, s(b, "staffRound"), *completed, s(state, "notes"))
			a.staffSync(st, old, tx)
			_, e := tx.Exec("UPDATE app_staff_external SET status='synced',synced_body=body,attempts=0,error='' WHERE id=? AND lease=?", j.id, j.lease)
			must(e)
		})
		if err != nil {
			failure = fmt.Errorf("任务状态回填失败，请稍后核对")
		}
	}
	status, message, next := "synced", "", int64(0)
	if failure != nil {
		status = "pending"
		message, next = staffOutboundRetry(failure, j.attempts, 9)
		var e staffOutboundError
		if errors.As(failure, &e) {
			if e.uncertain && j.remote == "" {
				status = "uncertain"
				message = "创建结果不确定，禁止自动重复创建。请在飞书核对后关联资源编号。"
			}
		}
		if j.poll {
			status = "poll-failed"
		}
		if j.attempts >= 5 && !staffIsAPIDeferred(failure) && (status == "pending" || status == "poll-failed") {
			status = "failed"
		}
	} else if !yes(j.body, "active") {
		status = "cancelled"
	} else if j.remote == "" && j.createBody != j.raw {
		status = "pending"
	} else if j.kind == "calendar" && (attendee == "" || (j.attendee == "" && j.remote != "" && j.synced != j.raw)) {
		status = "pending"
	}
	// Keep learned IDs even if the body was superseded. Never revive a reset row.
	_, _ = a.Store.db.Exec(`UPDATE app_staff_external SET remote_id=CASE WHEN remote_id='' THEN ? ELSE remote_id END,attendee_id=CASE WHEN ?<>'' THEN ? ELSE attendee_id END,status=CASE WHEN status='sending' AND body=? THEN ? ELSE status END,synced_body=CASE WHEN remote_id='' AND ?<>'' THEN create_body WHEN status='sending' AND body=? AND ?='synced' THEN body ELSE synced_body END,error=CASE WHEN status='sending' AND body=? THEN ? ELSE error END,next_at=CASE WHEN status='sending' AND body=? THEN ? ELSE next_at END,attempts=CASE WHEN ? AND body=? THEN max(attempts-1,0) WHEN ?='synced' AND body=? THEN 0 ELSE attempts END,lease='',lease_until=0 WHERE id=? AND lease=?`, remote, attendee, attendee, j.raw, status, remote, j.raw, status, j.raw, message, j.raw, next, staffIsAPIDeferred(failure), j.raw, status, j.raw, j.id, j.lease)
}
func (a *App) staffExternalStep(ctx context.Context) {
	j, err := a.staffExternalClaim()
	if err != nil || j == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if j.remote != "" && j.synced == "" {
		if err := a.staffExternalVerify(ctx, j); err != nil {
			a.staffExternalFinish(j, j.remote, j.attendee, nil, err)
			return
		}
	}
	if j.kind == "calendar" && j.remote != "" && j.attendee == "" && yes(j.body, "active") {
		existing, e := a.staffFindCalendarAttendee(ctx, j)
		if e != nil {
			a.staffExternalFinish(j, j.remote, "", nil, e)
			return
		}
		if existing != "" {
			a.staffExternalFinish(j, j.remote, existing, nil, nil)
			return
		}
		data, e := a.staffExternalAPI(ctx, j.cfg, "POST", "/calendar/v4/calendars/"+staffSegment(s(j.body, "calendarId"))+"/events/"+staffSegment(j.remote)+"/attendees?user_id_type=open_id", M{"attendees": []any{M{"type": "user", "user_id": s(j.body, "openId"), "is_optional": false}}, "need_notification": true})
		id := ""
		if e == nil {
			for _, v := range arr(data["attendees"]) {
				m := obj(v)
				if s(m, "type") == "user" && s(m, "user_id") == s(j.body, "openId") {
					id = s(m, "attendee_id")
				}
			}
			if id == "" {
				e = fmt.Errorf("日程已创建，但未取得目标人员邀请回执")
			}
		}
		a.staffExternalFinish(j, j.remote, id, nil, e)
		return
	}
	remote, attendee, done, e := a.staffExternalExecute(ctx, j)
	a.staffExternalFinish(j, remote, attendee, done, e)
}

const staffTaskStart = "【拍摄档期系统信息开始】"
const staffTaskEnd = "【拍摄档期系统信息结束】"

func staffTaskDescription(system string) string {
	return staffTaskStart + "\n" + system + "\n" + staffTaskEnd + "\n\n个人备注（可在飞书填写）：\n"
}
func staffMergeTaskDescription(current, system string) (string, bool) {
	if strings.Count(current, staffTaskStart) != 1 || strings.Count(current, staffTaskEnd) != 1 {
		return "", false
	}
	start, end := strings.Index(current, staffTaskStart), strings.Index(current, staffTaskEnd)
	if end < start {
		return "", false
	}
	out := current[:start] + staffTaskStart + "\n" + system + "\n" + current[end:]
	return out, len([]rune(out)) <= 3000
}
func (a *App) staffFindCalendarAttendee(ctx context.Context, j *staffExternalJob) (string, error) {
	page := ""
	seen := map[string]bool{}
	for i := 0; i < 40; i++ {
		path := "/calendar/v4/calendars/" + staffSegment(s(j.body, "calendarId")) + "/events/" + staffSegment(j.remote) + "/attendees?user_id_type=open_id&page_size=100"
		if page != "" {
			path += "&page_token=" + url.QueryEscape(page)
		}
		data, err := a.staffExternalAPI(ctx, j.cfg, "GET", path, nil)
		if err != nil {
			return "", err
		}
		items, ok := data["items"].([]any)
		if !ok {
			return "", fmt.Errorf("无法核对日程参与人列表，未重复发送邀请")
		}
		for _, v := range items {
			m := obj(v)
			if s(m, "type") == "user" && s(m, "user_id") == s(j.body, "openId") && s(m, "rsvp_status") != "removed" {
				if id := s(m, "attendee_id"); id != "" {
					return id, nil
				}
			}
		}
		if !yes(data, "has_more") {
			return "", nil
		}
		page = s(data, "page_token")
		if page == "" || seen[page] {
			return "", fmt.Errorf("日程参与人分页无效")
		}
		seen[page] = true
	}
	return "", fmt.Errorf("日程参与人过多，请人工核对")
}

func staffExternalAssignee(task M, open string) bool {
	count := 0
	for _, v := range arr(task["members"]) {
		m := obj(v)
		if s(m, "role") == "assignee" {
			if s(m, "type") != "user" || s(m, "id") != open {
				return false
			}
			count++
		}
	}
	return count == 1
}
func (a *App) staffExternalVerify(ctx context.Context, j *staffExternalJob) error {
	path := ""
	switch j.kind {
	case "task":
		path = "/task/v2/tasks/" + staffSegment(j.remote) + "?user_id_type=open_id"
	case "calendar":
		path = "/calendar/v4/calendars/" + staffSegment(s(j.body, "calendarId")) + "/events/" + staffSegment(j.remote)
	case "bitable":
		path = "/bitable/v1/apps/" + staffSegment(s(j.body, "baseToken")) + "/tables/" + staffSegment(s(j.body, "tableId")) + "/records/" + staffSegment(j.remote)
	}
	data, err := a.staffExternalAPI(ctx, j.cfg, "GET", path, nil)
	if err != nil {
		return err
	}
	valid := false
	if j.kind == "bitable" {
		valid = s(obj(obj(data["record"])["fields"]), "预约编号") == j.booking
	} else {
		key := j.kind
		if key == "calendar" {
			key = "event"
		}
		value := obj(data[key])
		description := s(value, "description")
		valid = strings.Contains(description, "\n系统预约编号："+j.booking+"\n") && strings.Contains(description, "\n系统人员编号："+j.member+"\n")
		if j.kind == "task" {
			valid = valid && s(value, "guid") == j.remote && staffExternalAssignee(value, s(j.body, "openId"))
		} else {
			valid = valid && s(value, "event_id") == j.remote && s(value, "organizer_calendar_id") == s(j.body, "calendarId")
		}
	}
	if !valid {
		return fmt.Errorf("资源与当前预约或人员不匹配，禁止覆盖；请重新核对编号")
	}
	// Verification is read-only. The next request applies the current desired state.
	return nil
}
func (a *App) runStaffExternal(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			func() { defer func() { recover() }(); a.staffExternalStep(ctx) }()
		}
	}
}

func staffExternalRetry(tx *sql.Tx, raw M) {
	var status, remote, synced string
	var leaseUntil int64
	must(tx.QueryRow("SELECT status,remote_id,synced_body,lease_until FROM app_staff_external WHERE id=?", s(raw, "id")).Scan(&status, &remote, &synced, &leaseUntil))
	if status == "sending" || leaseUntil > time.Now().Unix() {
		fail(409, "正在同步，请稍后")
	}
	if synced == "" && (status == "uncertain" || s(raw, "remoteId") != "") {
		remote = txt(raw["remoteId"], 256, true)
		if !match(`^[A-Za-z0-9_@.:-]+$`, remote) {
			fail(400, "资源编号格式不正确")
		}
	}
	_, err := tx.Exec("UPDATE app_staff_external SET remote_id=?,status='pending',attempts=0,next_at=0,error='' WHERE id=?", strings.TrimSpace(remote), s(raw, "id"))
	must(err)
}
