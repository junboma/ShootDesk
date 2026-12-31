package main

import "time"

func incomePlaceCatalog(st State) M {
	out := merge(obj(st.Settings["incomePlaces"]), M{})
	for _, row := range st.DailyIncome {
		if name := s(row, "location"); name != "" && out[name] == nil {
			out[name] = M{"color": "#9a7949", "archived": false}
		}
	}
	return out
}
func incomePlaceMutation(st *State, u User, b M) {
	action := one(b["action"], "create", "update", "hide", "restore")
	if !manages(u) && !(userWorks(u, "photographer") && action == "create") {
		fail(403, "地点统一管理仅管理员和统筹可用")
	}
	name := txt(b["name"], 120, true)
	terms := incomePlaceCatalog(*st)
	if action != "create" && terms[name] == nil {
		fail(404, "地点不存在，请刷新重试")
	}
	target := name
	color := s(obj(terms[name]), "color")
	if action == "create" || action == "update" {
		if action == "update" {
			target = txt(b["target"], 120, true)
		}
		color = txt(b["color"], 7, true)
		if !match(`^#[0-9a-fA-F]{6}$`, color) {
			fail(400, "地点颜色格式不正确")
		}
		if (action == "create" || target != name) && terms[target] != nil {
			fail(409, "地点已存在，请使用或恢复该地点")
		}
	}
	if target != name {
		// Renaming must never merge two financial records silently.
		for _, row := range st.DailyIncome {
			if s(row, "location") != name {
				continue
			}
			for _, other := range st.DailyIncome {
				if s(other, "location") == target && s(other, "date") == s(row, "date") && s(other, "ownerId") == s(row, "ownerId") {
					fail(409, "改名后存在同日同地点收入，请先核对，不能自动合并")
				}
			}
		}
		for _, row := range st.DailyIncome {
			if s(row, "location") == name {
				row["location"] = target
				row["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
			}
		}
		delete(terms, name)
	}
	terms[target] = M{"color": color, "archived": action == "hide"}
	if len(terms) > 500 {
		fail(400, "地点最多500个（含隐藏）")
	}
	st.Settings["incomePlaces"] = terms
}
