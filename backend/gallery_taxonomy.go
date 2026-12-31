package main

import "time"

func galleryTerms(st State, kind string) []any {
	key := "galleryCategories"
	if kind == "tag" {
		key = "galleryTags"
	}
	out := []any{}
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, raw := range arr(st.Settings[key]) {
		add(raw.(string))
	}
	for _, m := range st.Media {
		if kind == "category" {
			add(s(m, "category"))
		} else {
			for _, raw := range arr(m["tags"]) {
				add(raw.(string))
			}
		}
	}
	return out
}

// Called inside the existing revision-checked SQLite transaction, so term and
// album updates are committed together, including records outside the UI filter.
func galleryTaxonomy(st *State, u User, b M) {
	if !manages(u) {
		fail(403, "分类与标签管理仅管理员和统筹可用")
	}
	kind := one(b["kind"], "category", "tag")
	action := one(b["action"], "create", "rename", "merge", "delete")
	limit := 64
	key := "galleryTags"
	if kind == "category" {
		limit = 60
		key = "galleryCategories"
	}
	name := txt(b["name"], limit, true)
	terms := galleryTerms(*st, kind)
	exists := func(value string) bool {
		for _, raw := range terms {
			if raw == value {
				return true
			}
		}
		return false
	}
	target := ""
	if action == "rename" || action == "merge" {
		target = txt(b["target"], limit, true)
		if target == name {
			fail(400, "请选择不同的名称")
		}
	}
	if action == "create" || action == "rename" {
		candidate := target
		if action == "create" {
			candidate = name
		}
		if exists(candidate) {
			fail(409, "名称已存在，请使用合并")
		}
	}
	if action != "create" && !exists(name) {
		fail(404, "分类或标签不存在，请刷新")
	}
	if action == "merge" && !exists(target) {
		fail(400, "请选择已有的合并目标")
	}
	next := []any{}
	for _, raw := range terms {
		if raw != name || action == "create" {
			next = append(next, raw)
		}
	}
	if action == "create" {
		next = append(next, name)
	}
	if action == "rename" {
		next = append(next, target)
	}
	if len(next) > 500 {
		fail(400, "分类或标签最多保存 500 个")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if action != "create" {
		for _, m := range st.Media {
			changed := false
			if kind == "category" {
				if s(m, "category") == name {
					m["category"] = target
					changed = true
				}
			} else {
				tags := []any{}
				seen := map[string]bool{}
				values := arr(m["tags"])
				for _, raw := range values {
					v := raw.(string)
					if v == name {
						v = target
						changed = true
					}
					if v != "" && !seen[v] {
						tags = append(tags, v)
						seen[v] = true
					}
				}
				if changed {
					m["tags"] = tags
				}
			}
			if changed {
				m["updatedAt"] = now
			}
		}
	}
	st.Settings[key] = next
}
