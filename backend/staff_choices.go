package main

import (
	"database/sql"
	"fmt"
	"strings"
)

func staffChoiceKind(name string) (string, bool) {
	switch name {
	case "photographerId":
		return "photographer", false
	case "makeupArtistId":
		return "makeup", false
	case "assistantIds":
		return "assistant", true
	case "customerId":
		return "customers", false
	case "responsibleId", "approverId":
		return "manager", false
	case "specifiedMemberIds", "memberIds":
		return "all", true
	}
	return "", false
}
func staffChoiceLabel(name string) string {
	return map[string]string{"memberIds": "查询人员", "photographerId": "主导人", "makeupArtistId": "化妆师", "assistantIds": "协作人员", "customerId": "客户", "responsibleId": "负责人", "approverId": "审批人", "specifiedMemberIds": "客户指定人员"}[name]
}
func (a *App) staffResolveDraft(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, form M, event, requestID, previousID string) {
	draft := clone(form)
	for _, field := range []string{"photographerId", "makeupArtistId", "assistantIds", "customerId", "responsibleId", "approverId", "specifiedMemberIds", "memberIds"} {
		query, exists := draft[field+"Query"]
		if !exists {
			continue
		}
		text := txt(query, 100, false)
		draft[field+"Query"] = text
		if strings.TrimSpace(text) != "" {
			a.staffCandidatePage(st, tx, cfg, rev, u, draft, event, requestID, previousID, field, 0)
			return
		}
		delete(draft, field+"Query")
	}
	if yes(draft, "_staffQuery") {
		a.staffQueryCard(st, tx, cfg, rev, u, "availability", draft, event)
		return
	}
	id := staffRequest(st, u, M{"booking": draft, "approverId": draft["approverId"], "requestId": requestID, "previousRequestId": previousID}, "draft")
	a.staffRequestCard(st, tx, cfg, rev, find(st.StaffWorkflows, id), memberID(u))
}
func (a *App) staffCandidatePage(st *State, tx *sql.Tx, cfg feishuAppConfig, rev string, u User, draft M, event, requestID, previousID, field string, offset int) {
	kind, multiple := staffChoiceKind(field)
	if kind == "" {
		fail(400, "候选字段无效")
	}
	query := strings.ToLower(s(draft, field+"Query"))
	matches := []any{}
	for _, value := range staffOptions(*st, u, kind) {
		option := obj(value)
		if strings.Contains(strings.ToLower(s(obj(option["text"]), "content")), query) {
			matches = append(matches, value)
		}
	}
	if len(matches) == 0 {
		fail(404, "没有符合关键词的"+staffChoiceLabel(field)+"，请回原表单调整搜索词")
	}
	offset = min(max(0, offset), len(matches))
	end := min(offset+30, len(matches))
	base := M{"draftForm": draft, "field": field, "draftRequestId": requestID, "previousRequestId": previousID}
	title := "选择" + staffChoiceLabel(field)
	a.staffQueue(tx, cfg, rev, u, "candidate:"+event, event, staffCard(title, fmt.Sprintf("符合条件 %d 项，当前 %d—%d。多选可点击‘选择并看下一页’逐页累积；最后点击‘选择并继续’。", len(matches), min(offset+1, len(matches)), end)), func(builder staffCardBuilder, card M) {
		fields := []any{staffSelect("selection", title, matches[offset:end], multiple)}
		actions := []any{builder.button("选择并继续", merge(base, M{"action": "candidate-choose"}), true)}
		if offset > 0 {
			actions = append(actions, builder.button("选择并看上一页", merge(base, M{"action": "candidate-page", "offset": max(0, offset-30)}), true))
		}
		if end < len(matches) {
			actions = append(actions, builder.button("选择并看下一页", merge(base, M{"action": "candidate-page", "offset": end}), true))
		}
		fields = append(fields, actions...)
		staffElements(card, M{"tag": "form", "name": "candidate_selection", "elements": fields})
	})
}
