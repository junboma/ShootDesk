package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var contractToken = regexp.MustCompile(`\{\{([^{}]{1,64})\}\}`)

const maxContractText = 500000

func contractAccess(u User, r M) bool {
	return manages(u) || (userWorks(u, "photographer") && s(r, "ownerId") == memberID(u))
}

func contractInput(b M) M {
	fields := M{}
	raw := obj(b["fields"])
	if len(raw) > 80 {
		fail(400, "合同字段最多 80 项")
	}
	for key, value := range raw {
		fields[txt(key, 64, true)] = txt(value, 10000, false)
	}
	body := textField(b, "body", 50000)
	if body == "" {
		fail(400, "请填写合同正文或模板")
	}
	// Check expanded size too: a short template can repeat a long field many times.

	record := M{"title": txt(b["title"], 120, true), "kind": one(def(b, "kind", "photo"), "photo", "video"), "bookingId": textField(b, "bookingId", 64), "customerId": textField(b, "customerId", 64), "body": body, "fields": fields, "totalCents": integer(def(b, "totalCents", int64(0)), 0, 100_000_000, "合同总价"), "pricingKnown": yes(b, "pricingKnown"), "advanceCents": integer(def(b, "advanceCents", int64(0)), 0, 100_000_000, "预付款或定金"), "advanceType": one(def(b, "advanceType", "prepayment"), "prepayment", "deposit", "none"), "promotion": one(def(b, "promotion", "no"), "no", "yes"), "status": one(def(b, "status", "draft"), "draft", "signed", "void"), "signatureNote": textField(b, "signatureNote", 1000)}
	contractText(record)
	return record
}

func contractValues(r M) M {
	out := merge(obj(r["fields"]), M{})
	for _, key := range []string{"addressA", "addressB"} {
		if s(out, key) == "" {
			out[key] = "未填写（选填）"
		}
	}
	amount := func(value int64) string { return fmt.Sprintf("%d.%02d", value/100, value%100) }
	out["totalAmount"] = ""
	if yes(r, "pricingKnown") {
		out["totalAmount"] = amount(n(r, "totalCents"))
	}
	out["advanceAmount"] = amount(n(r, "advanceCents"))
	label := map[string]string{"prepayment": "预付款", "deposit": "定金", "none": "无预付款"}[s(r, "advanceType")]
	out["advanceType"] = label
	out["advanceRule"] = "预付款属于合同价款的一部分，不自动适用定金罚则；未履行部分根据实际履约和依法确认的责任结算退还。"
	if s(r, "advanceType") == "deposit" {
		out["advanceRule"] = "定金合同自实际交付定金时成立。定金不得超过主合同标的额的20%，超过部分不产生定金效力。给付方违约致使合同目的不能实现的，依法无权请求返还定金；收受方发生相应违约的，依法双倍返还。违约金和定金罚则依法择一适用，不重复计算。"
	}
	if s(r, "advanceType") == "none" {
		out["advanceRule"] = "不另收预付款或定金，按本合同约定时间结算。"
	}
	out["promotionRule"] = "未经另行取得权利人的明确许可，乙方不得将涉及肖像、隐私或商业秘密的作品用于作品集、社交账号、广告等公开展示。"
	if s(r, "promotion") == "yes" {
		out["promotionRule"] = "甲方在有权授权的范围内同意乙方按本合同约定范围展示精选作品。授权应由相关肖像权人或有权代表单独确认，涉及未成年人应取得监护人同意；不包括第三方转售、无关产品代言或歪曲使用。肖像许可的解除依法处理。"
	}
	return out
}

func contractText(r M) string {
	fields := contractValues(r)
	body := s(r, "body")
	var out strings.Builder
	length, offset := 0, 0
	write := func(value string) {
		length += utf8.RuneCountInString(value)
		if length > maxContractText {
			fail(400, "合同展开后超过50万字，请减少重复占位符或字段内容")
		}
		out.WriteString(value)
	}
	for _, match := range contractToken.FindAllStringSubmatchIndex(body, -1) {
		write(body[offset:match[0]])
		key := strings.TrimSpace(body[match[2]:match[3]])
		value := s(fields, key)
		if value == "" {
			value = "【待填写：" + key + "】"
		}
		write(value)
		offset = match[1]
	}
	write(body[offset:])
	return out.String()
}

func contractChecks(r M) []any {
	issues := []any{}
	add := func(code, text string) { issues = append(issues, M{"code": code, "message": text}) }
	fields := obj(r["fields"])
	required := map[string]string{"partyA": "甲方姓名 / 名称", "partyB": "乙方姓名 / 名称", "contactA": "甲方联系方式", "contactB": "乙方联系方式", "project": "项目名称", "start": "开始日期时间", "end": "结束日期时间", "location": "服务地点", "services": "服务内容与人员", "delivery": "交付内容、期限和方式", "acceptance": "验收标准及反馈期限", "revisions": "修改范围与次数", "rawFiles": "原片 / 工程文件是否交付", "payment": "付款时间与方式", "extras": "超时与额外费用", "cancellation": "取消、改期及退款规则", "copyright": "著作权与客户使用范围"}
	keys := []string{}
	for key := range required {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.TrimSpace(s(fields, key)) == "" {
			add(key, "请完善"+required[key])
		}
	}
	if !yes(r, "pricingKnown") {
		add("price", "请确认合同总价，未报价不能按零元合同导出")
	}
	if n(r, "advanceCents") > n(r, "totalCents") {
		add("advance", "预付款或定金不能超过合同总价")
	}
	if s(r, "advanceType") == "deposit" && n(r, "advanceCents")*5 > n(r, "totalCents") {
		add("deposit", "定金超过合同总价20%，请调整约定")
	}
	if s(r, "advanceType") == "none" && n(r, "advanceCents") != 0 {
		add("advance", "选择无预付款时金额须为0")
	}
	if s(r, "promotion") == "yes" && strings.TrimSpace(s(fields, "promotionScope")) == "" {
		add("promotion", "请明确展示渠道、作品范围、期限及权利人单独确认方式")
	}
	start, end := s(fields, "start"), s(fields, "end")
	if start != "" && end != "" {
		a, e1 := time.Parse("2006-01-02T15:04", start)
		b, e2 := time.Parse("2006-01-02T15:04", end)
		if e1 != nil || e2 != nil || !b.After(a) {
			add("dates", "日期时间须为有效的开始、结束时间，结束晚于开始")
		}
	}
	values := contractValues(r)
	seen := map[string]bool{}
	for _, m := range contractToken.FindAllStringSubmatch(s(r, "body"), -1) {
		key := strings.TrimSpace(m[1])
		if s(values, key) == "" && !seen[key] {
			add("placeholder", "正文占位符尚未填写："+key)
			seen[key] = true
		}
	}
	if strings.Contains(contractText(r), "{{") || strings.Contains(contractText(r), "}}") {
		add("placeholder", "正文存在未识别的占位符，请核对双花括号")
	}
	return issues
}

func contractMutation(st *State, u User, group, id, method string, b M) string {
	if !manages(u) && !userWorks(u, "photographer") {
		fail(403, "当前角色无合同权限")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var rows *[]M
	switch group {
	case "contracts":
		rows = &st.Contracts
	case "contractTemplates":
		rows = &st.ContractTemplates
	case "contractExports":
		rows = &st.ContractExports
	}
	if group == "contractExports" {
		if method != "POST" || id != "" {
			fail(405, "导出版本只可新增，不可修改或删除")
		}
		original := item(st.Contracts, s(b, "contractId"))
		if s(original, "status") == "void" {
			fail(409, "已作废合同仅可查看历史版本")
		}
		if !contractAccess(u, original) {
			fail(403, "无权导出此合同")
		}
		if len(contractChecks(original)) > 0 {
			fail(400, "合同仍有待完善项，请先检查")
		}
		if len(*rows) >= 50000 {
			fail(400, "导出版本已达上限")
		}
		record := merge(contractInput(original), M{"id": randomID(16), "ownerId": original["ownerId"], "contractId": original["id"], "createdAt": now, "updatedAt": now, "text": contractText(original), "exportedBy": memberID(u)})
		preserveContractSigning(record, original)
		*rows = append(*rows, record)
		return s(record, "id")
	}
	if method == "DELETE" {
		r := item(*rows, id)
		if !contractAccess(u, r) {
			fail(403, "无权删除此记录")
		}
		if group == "contracts" && s(r, "status") != "draft" {
			fail(409, "已登记签署或作废的合同须保留")
		}
		for _, e := range st.ContractExports {
			if s(e, "contractId") == id {
				fail(409, "已有导出版本的合同须保留")
			}
		}
		*rows = without(*rows, id)
		return ""
	}
	if method != "POST" && method != "PATCH" {
		fail(405, "请求方法不支持")
	}
	var old M
	if method == "PATCH" {
		old = item(*rows, id)
		if !contractAccess(u, old) {
			fail(403, "无权修改此记录")
		}
	}
	if old != nil && group == "contracts" && s(b, "action") == "sign" {
		return signContract(st, u, old, b, now)
	}
	if old != nil && group == "contracts" && s(old, "status") != "draft" {
		if s(old, "status") != "signed" || s(b, "action") != "void" {
			fail(409, "已登记签署的合同不可改写，可另建合同或登记作废")
		}
		old["status"] = "void"
		old["updatedAt"] = now
		return ""
	}
	fields := contractInput(b)
	if group == "contractTemplates" {
		fields["status"] = "draft"
		fields["bookingId"] = ""
		fields["customerId"] = ""
	}
	if id := s(fields, "customerId"); id != "" && (old == nil || id != s(old, "customerId")) {
		customer := item(st.Customers, id)
		if !customerAccess(*st, u, customer) {
			fail(403, "只能关联本人有权限的客户")
		}
	}
	if s(fields, "status") == "signed" {
		if len(contractChecks(fields)) > 0 || s(fields, "signatureNote") == "" {
			fail(400, "登记签署前请完善合同，并填写签署日期、方式与凭证保存位置")
		}
	}
	owner := memberID(u)
	if owner == "" {
		owner = "administration"
	}
	if old != nil {
		owner = s(old, "ownerId")
	}
	if (old == nil || s(fields, "bookingId") != s(old, "bookingId")) && s(fields, "bookingId") != "" {
		booking := item(st.Bookings, s(fields, "bookingId"))
		if s(booking, "kind") != "shoot" || (!manages(u) && s(booking, "photographerId") != memberID(u)) {
			fail(403, "只能关联本人有权限的拍摄预约")
		}
		if old == nil {
			owner = s(booking, "photographerId")
		}
	}
	if old == nil {
		limit := 30000
		if group == "contractTemplates" {
			limit = 1000
		}
		if len(*rows) >= limit {
			fail(400, "合同或模板记录已达上限")
		}
		id = randomID(16)
		*rows = append(*rows, merge(fields, M{"id": id, "ownerId": owner, "createdAt": now, "updatedAt": now}))
		return id
	}
	for key, value := range fields {
		old[key] = value
	}
	old["updatedAt"] = now
	return ""
}
