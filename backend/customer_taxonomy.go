package main

import (
	"time"
)

func customerServiceTags(c M) []any { return arr(c["serviceTags"]) }

var customerDefaultTerms = map[string][]string{
	"source":  {"小红书", "抖音", "快手", "微信好友", "朋友圈", "朋友介绍", "老客复购", "线下到店", "美团 / 大众点评", "其他"},
	"service": {"摄影", "摄像", "快剪", "精修", "婚礼跟拍", "婚礼摄像", "活动跟拍", "短视频"},
	"style":   {"自然", "明亮", "纪实", "清新", "复古", "电影感", "情绪", "极简"},
	"tag":     {"重点客户", "熟客", "高客单", "付费积极", "一次性客户", "待维护", "已转介绍", "沉默客户", "高频约拍"},
}

func customerCatalog(st State) M {
	out := M{}
	for _, kind := range []string{"source", "tag", "style", "service"} {
		terms := merge(obj(obj(st.Settings["customerTaxonomy"])[kind]), M{})
		if obj(st.Settings["customerTaxonomy"])[kind] == nil {
			for _, name := range customerDefaultTerms[kind] {
				terms[name] = ""
			}
		}
		for _, c := range st.Customers {
			field := "tags"
			if kind == "style" {
				field = "visualStyles"
			}
			names := arr(c[field])
			if kind == "service" {
				names = customerServiceTags(c)
			}
			if kind == "source" {
				names = []any{s(c, "source")}
			}
			for _, raw := range names {
				name := raw.(string)
				if name != "" && terms[name] == nil {
					terms[name] = s(obj(obj(c["labelColors"])[kind]), name)
				}
			}
		}
		out[kind] = terms
	}
	return out
}

func customerTaxonomy(st *State, u User, b M) {
	if !manages(u) {
		fail(403, "来源与标签统一管理仅管理员和统筹可用")
	}
	kind := one(b["kind"], "source", "tag", "style", "service")
	action := one(b["action"], "create", "update", "merge", "delete")
	limit := 40
	if kind == "service" {
		limit = 1000
	}
	if kind == "source" {
		limit = 60
	}
	name := txt(b["name"], limit, true)
	catalog := customerCatalog(*st)
	terms := obj(catalog[kind])
	if action != "create" && terms[name] == nil {
		fail(404, "选项不存在，请刷新后重试")
	}
	target := name
	color := s(terms, name)
	if action == "update" || action == "merge" {
		target = txt(b["target"], limit, true)
	}
	if action == "delete" {
		target = ""
	}
	if action == "merge" {
		if target == name || terms[target] == nil {
			fail(400, "请选择其他已有选项")
		}
		color = s(terms, target)
	} else if action != "delete" {
		color = textField(b, "color", 7)
		if !match(`^#[0-9a-fA-F]{6}$`, color) {
			fail(400, "请选择有效颜色")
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
		fail(400, "每类最多 500 个选项")
	}
	for _, c := range st.Customers {
		colors := merge(obj(c["labelColors"]), M{})
		group := merge(obj(colors[kind]), M{})
		delete(group, name)
		if target != "" {
			group[target] = color
		}
		colors[kind] = group
		changed := false
		if kind == "source" && s(c, "source") == name {
			c["source"] = target
			changed = true
		}
		if kind != "source" {
			field := "tags"
			if kind == "style" {
				field = "visualStyles"
			}
			next := []any{}
			seen := map[string]bool{}
			values := arr(c[field])
			if kind == "service" {
				field = "serviceTags"
				values = customerServiceTags(c)
			}
			for _, raw := range values {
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
				c[field] = next
			}
		}
		if changed {
			c["labelColors"] = colors
			c["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
		}
	}
	st.Settings["customerTaxonomy"] = catalog
}
