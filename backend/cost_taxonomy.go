package main

import "time"

var defaultCostCategories = []string{"场地费", "门票", "饮品餐食", "器材租赁", "外援摄影师", "化妆师", "助理", "交通停车", "道具服装", "其他"}

func costTypeCatalog(st State) M {
	out := merge(obj(st.Settings["costTypes"]), M{})
	if st.Settings["costTypes"] == nil {
		for _, name := range defaultCostCategories {
			out[name] = M{"color": "", "archived": false}
		}
	}
	for _, b := range st.Bookings {
		for _, raw := range arr(b["costs"]) {
			name := s(obj(raw), "category")
			if name != "" && out[name] == nil {
				out[name] = M{"color": "", "archived": false}
			}
		}
	}
	return out
}

func costTypeMutation(st *State, u User, b M) {
	action := one(b["action"], "create", "update", "merge", "delete", "restore")
	if !manages(u) && !(userWorks(u, "photographer") && action == "create") {
		fail(403, "成本分类管理仅管理员和统筹可用")
	}
	name := txt(b["name"], 40, true)
	terms := costTypeCatalog(*st)
	if action != "create" && terms[name] == nil {
		fail(404, "分类不存在，请刷新重试")
	}
	target := name
	color := s(obj(terms[name]), "color")
	if action == "update" || action == "merge" {
		target = txt(b["target"], 40, true)
	}
	if action == "merge" {
		if target == name || terms[target] == nil || yes(obj(terms[target]), "archived") {
			fail(400, "请选择其他可用分类")
		}
		color = s(obj(terms[target]), "color")
	} else if action == "create" || action == "update" {
		color = textField(b, "color", 7)
		if !match(`^#[0-9a-fA-F]{6}$`, color) {
			fail(400, "颜色格式不正确")
		}
		if (action == "create" || target != name) && terms[target] != nil {
			fail(409, "分类已存在，可合并或恢复已停用分类")
		}
	}
	if action == "delete" {
		terms[name] = M{"color": color, "archived": true}
	} else {
		if target != name {
			terms[name] = M{"color": s(obj(terms[name]), "color"), "archived": true}
		}
		terms[target] = M{"color": color, "archived": false}
	}
	if len(terms) > 500 {
		fail(400, "最多保存500个成本分类（含已停用）")
	}
	if (action == "update" || action == "merge") && target != name {
		for _, booking := range st.Bookings {
			changed := false
			for _, raw := range arr(booking["costs"]) {
				row := obj(raw)
				if s(row, "category") == name {
					row["category"] = target
					changed = true
				}
			}
			if changed {
				booking["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
			}
		}
	}
	st.Settings["costTypes"] = terms
}
