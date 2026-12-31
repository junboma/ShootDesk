package main

import "time"

var defaultShootTags = []string{"约拍", "陪拍", "婚礼", "领证", "商拍", "人像写真", "情侣约拍", "家庭亲子", "婚礼跟拍", "婚纱照", "旅拍", "商业拍摄", "产品拍摄", "活动跟拍", "会议活动", "证件照", "毕业照", "孕妇照", "宠物写真", "视频拍摄"}

func shootTagCatalog(st State) M {
	out := merge(obj(st.Settings["shootTags"]), M{})
	if st.Settings["shootTags"] == nil {
		for _, name := range defaultShootTags {
			out[name] = ""
		}
	}
	for _, b := range st.Bookings {
		if s(b, "kind") == "shoot" && s(b, "category") != "" && out[s(b, "category")] == nil {
			out[s(b, "category")] = ""
		}
	}
	return out
}

func shootTagMutation(st *State, u User, b M) {
	if !manages(u) && !(userWorks(u, "photographer") && s(b, "action") == "create") {
		fail(403, "拍摄标签统一管理仅管理员和统筹可用")
	}
	action := one(b["action"], "create", "update", "merge", "delete")
	name := txt(b["name"], 40, true)
	terms := shootTagCatalog(*st)
	target := name
	color := s(terms, name)
	if action != "create" && terms[name] == nil {
		fail(404, "标签不存在，请刷新重试")
	}
	if action == "update" || action == "merge" {
		target = txt(b["target"], 40, true)
	}
	if action == "delete" {
		target = ""
	}
	if action == "merge" {
		if target == name || terms[target] == nil {
			fail(400, "请选择其他已有标签")
		}
		color = s(terms, target)
	} else if action != "delete" {
		color = textField(b, "color", 7)
		if !match(`^#[0-9a-fA-F]{6}$`, color) {
			fail(400, "颜色格式不正确")
		}
		if (action == "create" || target != name) && terms[target] != nil {
			fail(409, "标签名称已存在，请使用合并")
		}
	}
	delete(terms, name)
	if target != "" {
		terms[target] = color
	}
	if len(terms) > 500 {
		fail(400, "最多500个拍摄标签")
	}
	for _, booking := range st.Bookings {
		if s(booking, "kind") == "shoot" && s(booking, "category") == name {
			booking["category"] = target
			booking["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
		}
	}
	st.Settings["shootTags"] = terms
}
