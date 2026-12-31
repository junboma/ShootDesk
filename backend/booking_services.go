package main

import "time"

var defaultBookingServices = []string{"主摄", "副摄", "视频", "航拍", "胶片", "双机位"}

func bookingServiceCatalog(st State) M {
	out := merge(obj(st.Settings["bookingServices"]), M{})
	if st.Settings["bookingServices"] == nil {
		for _, name := range defaultBookingServices {
			out[name] = ""
		}
	}
	for _, booking := range st.Bookings {
		for _, raw := range arr(booking["serviceTypes"]) {
			name := raw.(string)
			if out[name] == nil {
				out[name] = ""
			}
		}
	}
	return out
}

func bookingServiceMutation(st *State, u User, b M) {
	action := one(b["action"], "create", "update", "merge", "delete")
	if !manages(u) && !(userWorks(u, "photographer") && action == "create") {
		fail(403, "服务类型统一管理仅管理员和统筹可用")
	}
	name := txt(b["name"], 40, true)
	terms := bookingServiceCatalog(*st)
	target := name
	color := s(terms, name)
	if action != "create" && terms[name] == nil {
		fail(404, "服务类型不存在")
	}
	if action == "update" || action == "merge" {
		target = txt(b["target"], 40, true)
	}
	if action == "delete" {
		target = ""
	}
	if action == "merge" {
		if target == name || terms[target] == nil {
			fail(400, "请选择其他已有类型")
		}
		color = s(terms, target)
	} else if action != "delete" {
		color = textField(b, "color", 7)
		if !match(`^#[0-9a-fA-F]{6}$`, color) {
			fail(400, "颜色格式不正确")
		}
		if (action == "create" || target != name) && terms[target] != nil {
			fail(409, "名称已存在，请使用合并")
		}
	}
	delete(terms, name)
	if target != "" {
		terms[target] = color
	}
	if len(terms) > 500 {
		fail(400, "最多500个服务类型")
	}
	if action != "create" {
		for _, booking := range st.Bookings {
			changed := false
			next := []any{}
			seen := map[string]bool{}
			for _, raw := range arr(booking["serviceTypes"]) {
				value := raw.(string)
				if value == name {
					value = target
					changed = true
				}
				if value != "" && !seen[value] {
					next = append(next, value)
					seen[value] = true
				}
			}
			if changed {
				booking["serviceTypes"] = next
				booking["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
			}
		}
	}
	st.Settings["bookingServices"] = terms
}
