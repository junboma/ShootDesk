package main

import (
	"fmt"
	"strings"
	"time"
)

const dailyIncomeSchema = `CREATE TABLE IF NOT EXISTS dailyIncome(id TEXT PRIMARY KEY,position INTEGER NOT NULL,payload TEXT NOT NULL CHECK(json_valid(payload)),owner_id TEXT GENERATED ALWAYS AS (json_extract(payload,'$.ownerId')) STORED NOT NULL,occurred_on TEXT GENERATED ALWAYS AS (json_extract(payload,'$.date')) STORED NOT NULL,location_name TEXT GENERATED ALWAYS AS (coalesce(json_extract(payload,'$.location'),'')) STORED NOT NULL,amount_cents INTEGER GENERATED ALWAYS AS (json_extract(payload,'$.amountCents')) STORED NOT NULL CHECK(amount_cents>=0),UNIQUE(owner_id,occurred_on,location_name),CHECK(id=json_extract(payload,'$.id')))`

func dailyIncomeAccess(u User, row M) bool {
	return manages(u) || (userWorks(u, "photographer") && s(row, "ownerId") == memberID(u))
}

// Replay entry and total events. A daily total resets the balance; later entries
// add to that balance. Thus entering a total never counts earlier entries twice.
func dailyIncomeInput(raw M) M {
	day := dateInput(raw["date"])
	if day > time.Now().UTC().Add(8*time.Hour).Format("2006-01-02") {
		fail(400, "收入不能登记在未来日期")
	}
	events := arr(raw["events"])
	if len(events) == 0 || len(events) > 1000 {
		fail(400, "每天同一地点支持1至1000次收入登记")
	}
	clean, ids := []any{}, map[string]bool{}
	var wechat, alipay int64
	mode := "entry"
	for _, value := range events {
		event := obj(value)
		id := txt(event["id"], 64, true)
		if ids[id] {
			fail(400, "收入记录编号重复")
		}
		ids[id] = true
		mode = one(event["action"], "entry", "total")
		wx := integer(event["wechatCents"], 0, 100_000_000, "微信收入")
		ali := integer(event["alipayCents"], 0, 100_000_000, "支付宝收入")
		if yes(event, "moved") {
			clean = append(clean, M{"id": id, "action": mode, "wechatCents": wx, "alipayCents": ali, "createdAt": textField(event, "createdAt", 40), "notes": textField(event, "notes", 500), "moved": true})
			continue
		}
		if mode == "entry" {
			if (wx == 0) == (ali == 0) {
				fail(400, "逐单收入请选择一种收款方式并填写大于0的金额")
			}
			wechat += wx
			alipay += ali
		} else {
			wechat, alipay = wx, ali
		}
		if wechat+alipay > 100_000_000 {
			fail(400, "当日总收入不能超过100万元")
		}
		stamp := txt(event["createdAt"], 40, true)
		if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
			fail(400, "收入记录时间无效")
		}
		clean = append(clean, M{"id": id, "action": mode, "wechatCents": wx, "alipayCents": ali, "createdAt": stamp, "notes": textField(event, "notes", 500)})
	}
	return M{"date": day, "location": textField(raw, "location", 120), "ownerId": txt(raw["ownerId"], 64, true), "amountCents": wechat + alipay, "wechatCents": wechat, "alipayCents": alipay, "mode": mode, "events": clean}
}

func dailyIncomeMutation(st *State, u User, method, id string, raw M) string {
	if !manages(u) && !userWorks(u, "photographer") {
		fail(403, "当前角色无权登记摄影打野收入")
	}
	if method == "POST" && id != "" && s(raw, "action") == "edit-event" {
		row := item(st.DailyIncome, id)
		if !dailyIncomeAccess(u, row) {
			fail(403, "只能修改本人收入")
		}
		if s(raw, "expectedUpdatedAt") != s(row, "updatedAt") {
			fail(409, "收入记录已更新，请重新打开")
		}
		events := clone[[]any](arr(row["events"]))
		index := -1
		for i, v := range events {
			if s(obj(v), "id") == s(raw, "eventId") {
				index = i
				break
			}
		}
		if index < 0 {
			fail(404, "该条流水不存在")
		}
		wx := integer(raw["wechatCents"], 0, 100_000_000, "微信收入")
		ali := integer(raw["alipayCents"], 0, 100_000_000, "支付宝收入")
		var prevWx, prevAli int64
		for _, v := range events[:index] {
			e := obj(v)
			if yes(e, "moved") {
				continue
			}
			if s(e, "action") == "total" {
				prevWx = n(e, "wechatCents")
				prevAli = n(e, "alipayCents")
			} else {
				prevWx += n(e, "wechatCents")
				prevAli += n(e, "alipayCents")
			}
		}
		e := obj(events[index])
		if yes(e, "moved") {
			fail(409, "此流水已移至其他地点，请重新打开")
		}
		oldWx, oldAli := n(e, "wechatCents"), n(e, "alipayCents")
		location := s(row, "location")
		if _, ok := raw["location"]; ok {
			location = textField(raw, "location", 120)
		}
		if location != s(row, "location") {
			var target M
			for _, r := range st.DailyIncome {
				if s(r, "ownerId") == s(row, "ownerId") && s(r, "date") == s(row, "date") && s(r, "location") == location {
					target = r
					break
				}
			}
			if s(raw, "targetUpdatedAt") != s(target, "updatedAt") {
				fail(409, "目标地点的收入已更新，请重新打开核对")
			}
			contribWx, contribAli := oldWx, oldAli
			if s(e, "action") == "total" {
				contribWx -= prevWx
				contribAli -= prevAli
			}
			if contribWx < 0 || contribAli < 0 {
				fail(400, "减少金额的更正记录不能单独移地点，请先核对总额")
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			targetEvents := clone[[]any](arr(target["events"]))
			targetEvents = append(targetEvents, M{"id": randomID(16), "action": "total", "wechatCents": n(target, "wechatCents") + wx, "alipayCents": n(target, "alipayCents") + ali, "createdAt": e["createdAt"], "notes": "地点核对（sum），来源记录 " + id + "，原金额 " + fmt.Sprint(wx+ali) + " 分"})
			fields := dailyIncomeInput(M{"date": row["date"], "ownerId": row["ownerId"], "location": location, "events": targetEvents})
			if target == nil {
				if len(st.DailyIncome) >= 30000 {
					fail(400, "打野记录已达上限")
				}
				fields["id"] = randomID(16)
				fields["createdAt"] = now
				fields["updatedAt"] = now
				st.DailyIncome = append(st.DailyIncome, fields)
			} else {
				for k, v := range fields {
					target[k] = v
				}
				target["updatedAt"] = now
			}
			e["moved"] = true
			for _, v := range events[index+1:] {
				later := obj(v)
				if s(later, "action") == "total" && !yes(later, "moved") {
					later["wechatCents"] = n(later, "wechatCents") - contribWx
					later["alipayCents"] = n(later, "alipayCents") - contribAli
				}
			}
			source := dailyIncomeInput(merge(row, M{"events": events}))
			for k, v := range source {
				row[k] = v
			}
			row["updatedAt"] = now
			return id
		}
		if strings.HasPrefix(s(e, "notes"), "地点核对（") {
			wx += prevWx
			ali += prevAli
		}
		dx, da := wx-oldWx, ali-oldAli
		e["wechatCents"] = wx
		e["alipayCents"] = ali
		for _, v := range events[index+1:] {
			later := obj(v)
			if s(later, "action") == "total" {
				later["wechatCents"] = n(later, "wechatCents") + dx
				later["alipayCents"] = n(later, "alipayCents") + da
			}
		}
		fields := dailyIncomeInput(merge(row, M{"events": events}))
		for key, value := range fields {
			row[key] = value
		}
		row["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
		return id
	}
	if method == "POST" && id != "" && s(raw, "action") == "set-location" {
		row := item(st.DailyIncome, id)
		if !dailyIncomeAccess(u, row) {
			fail(403, "只能修改本人的打野地点")
		}
		if s(raw, "expectedUpdatedAt") != s(row, "updatedAt") {
			fail(409, "记录已更新，请重新打开后设置地点")
		}
		location := textField(raw, "location", 120)
		for _, other := range st.DailyIncome {
			if s(other, "id") != id && s(other, "date") == s(row, "date") && s(other, "ownerId") == s(row, "ownerId") && s(other, "location") == location {
				resolution := s(raw, "resolution")
				if resolution != "" {
					one(resolution, "sum", "duplicate")
					if !yes(raw, "confirmed") || s(raw, "targetId") != s(other, "id") || s(raw, "targetUpdatedAt") != s(other, "updatedAt") {
						fail(409, "目标收入已变化，请重新打开并核对两笔记录")
					}
					now := time.Now().UTC().Format(time.RFC3339Nano)
					wx, ali := n(other, "wechatCents"), n(other, "alipayCents")
					if resolution == "sum" {
						wx += n(row, "wechatCents")
						ali += n(row, "alipayCents")
					}
					// Keep both histories. The moved source becomes a zero balance,
					// rather than deleting its original record or replaying its totals.
					for _, change := range []struct {
						record  M
						wx, ali int64
						note    string
					}{
						{other, wx, ali, "地点核对（" + resolution + "），来源记录 " + id + "，原金额 " + fmt.Sprint(n(row, "amountCents")) + " 分"},
						{row, 0, 0, "地点核对（" + resolution + "），归入记录 " + s(other, "id") + "，地点：" + location},
					} {
						events := append(arr(change.record["events"]), M{"id": randomID(16), "action": "total", "wechatCents": change.wx, "alipayCents": change.ali, "createdAt": now, "notes": change.note})
						fields := dailyIncomeInput(merge(change.record, M{"events": events}))
						for key, value := range fields {
							change.record[key] = value
						}
						change.record["updatedAt"] = now
					}
					return s(other, "id")
				}
				fail(409, "当天此地点已有收入记录，请先核对两笔金额；系统不会自动合并")
			}
		}
		row["location"] = location
		row["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
		return id
	}
	if method != "POST" || id != "" {
		fail(405, "请按日期登记收入；记错时可重新填写当天总额更正")
	}
	owner := s(raw, "ownerId")
	if owner == "" {
		owner = memberID(u)
	}
	if owner == "" && manages(u) {
		owner = "administration"
	}
	if !dailyIncomeAccess(u, M{"ownerId": owner}) {
		fail(403, "只能登记本人的摄影打野收入")
	}
	if owner != "administration" {
		member := item(st.Members, owner)
		if !memberFinancial(member) {
			fail(400, "请选择具有经营记账权限的成员")
		}
	}
	day := dateInput(raw["date"])
	location := textField(raw, "location", 120)
	requestID := txt(raw["requestId"], 64, true)
	action := one(raw["action"], "entry", "total")
	wx := integer(def(raw, "wechatCents", int64(0)), 0, 100_000_000, "微信收入")
	ali := integer(def(raw, "alipayCents", int64(0)), 0, 100_000_000, "支付宝收入")
	var row M
	for _, candidate := range st.DailyIncome {
		if s(candidate, "ownerId") == owner {
			for _, value := range arr(candidate["events"]) {
				event := obj(value)
				if s(event, "id") != requestID {
					continue
				}
				if s(candidate, "date") != day || s(candidate, "location") != location || s(event, "action") != action || n(event, "wechatCents") != wx || n(event, "alipayCents") != ali {
					fail(409, "此笔收入已保存，请重新打开再登记新收入")
				}
				return s(candidate, "id")
			}
		}
		if s(candidate, "ownerId") == owner && s(candidate, "date") == day && s(candidate, "location") == location {
			row = candidate
		}
	}
	events := arr(row["events"])
	if action == "entry" {
		for _, value := range events {
			if s(obj(value), "action") == "total" && s(raw, "totalEntryChoice") != "merge" {
				fail(409, "已有日总额，请明确选择合并本次收入或丢弃本次输入")
			}
		}
	}
	if s(raw, "expectedUpdatedAt") != s(row, "updatedAt") {
		fail(409, "当天收入已被更新，请重新打开记录核对金额后保存")
	}
	if row == nil && len(st.DailyIncome) >= 30000 {
		fail(400, "打野收入记录已达上限")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	events = append(events, M{"id": requestID, "action": action, "wechatCents": wx, "alipayCents": ali, "createdAt": now})
	fields := dailyIncomeInput(M{"date": day, "location": location, "ownerId": owner, "events": events})
	fields["updatedAt"] = now
	if row == nil {
		fields["id"], fields["createdAt"] = randomID(16), now
		st.DailyIncome = append(st.DailyIncome, fields)
		return s(fields, "id")
	}
	for key, value := range fields {
		row[key] = value
	}
	return s(row, "id")
}
