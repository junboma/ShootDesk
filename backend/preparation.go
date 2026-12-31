package main

import "time"

func preparationInput(v any) M {
	b := obj(v)
	return M{"requirements": textField(b, "requirements", 4000), "referenceImages": references(b["referenceImages"])}
}

func checklistInput(v any) []any {
	a := arr(v)
	if len(a) > 40 {
		fail(400, "执行清单最多 40 项")
	}
	out, seen := []any{}, map[string]bool{}
	for _, raw := range a {
		row := obj(raw)
		id := txt(row["id"], 64, true)
		if !match(`^[a-zA-Z0-9_-]{1,64}$`, id) || seen[id] {
			fail(400, "清单编号无效或重复")
		}
		done, ok := def(row, "done", false).(bool)
		if !ok {
			fail(400, "清单完成状态不正确")
		}
		seen[id] = true
		out = append(out, M{"id": id, "text": txt(row["text"], 200, true), "done": done})
	}
	return out
}

func pendingClientConfirmation() M {
	return M{"status": "pending", "note": "", "recordedAt": "", "recordedBy": "", "snapshot": nil}
}

// Keep the most recently confirmed version, even after the live plan changes.
func clientConfirmationSnapshot(b M) M {
	return M{"title": txt(b["title"], 100, true), "photographerId": textField(b, "photographerId", 64), "customerId": textField(b, "customerId", 64), "start": timestamp(b["start"]), "end": timestamp(b["end"]), "location": textField(b, "location", 200), "locationPoint": locationPoint(b["locationPoint"]), "pricing": priceSnapshot(b["pricing"]), "preparation": preparationInput(b["preparation"])}
}

func clientConfirmationInput(v any) M {
	if v == nil {
		return pendingClientConfirmation()
	}
	b := obj(v)
	status := one(def(b, "status", "pending"), "pending", "recorded", "outdated")
	if status == "pending" {
		return pendingClientConfirmation()
	}
	stamp := txt(b["recordedAt"], 50, true)
	if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
		fail(400, "拍前确认记录时间不正确")
	}
	return M{"status": status, "note": textField(b, "note", 500), "recordedAt": stamp, "recordedBy": txt(b["recordedBy"], 100, true), "snapshot": clientConfirmationSnapshot(obj(b["snapshot"]))}
}

func refreshClientConfirmation(next, previous M) {
	confirmation := clientConfirmationInput(previous["clientConfirmation"])
	if s(next, "kind") == "block" {
		next["clientConfirmation"] = pendingClientConfirmation()
		return
	}
	if s(confirmation, "status") == "recorded" && (s(next, "status") == "cancelled" || jsonText(clientConfirmationSnapshot(next)) != jsonText(confirmation["snapshot"])) {
		confirmation["status"] = "outdated"
	}
	next["clientConfirmation"] = confirmation
}

func bookingRefs(b M) []M {
	out := []M{}
	for _, raw := range arr(obj(b["preparation"])["referenceImages"]) {
		out = append(out, obj(raw))
	}
	return out
}

func (images Images) preparation(v any, previous M) M {
	b := obj(v)
	a := arr(b["referenceImages"])
	if len(a) > 6 {
		fail(400, "每次拍摄最多添加 6 张参考图")
	}
	refs := []any{}
	for _, raw := range a {
		if raw == nil {
			fail(400, "参考图格式不正确")
		}
		m := obj(raw)
		refs = append(refs, merge(obj(images.materialize(m, bookingRefs(previous))), M{"caption": textField(m, "caption", 200)}))
	}
	return preparationInput(merge(b, M{"referenceImages": refs}))
}
