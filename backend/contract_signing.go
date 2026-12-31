package main

import (
	"fmt"
	"math"
	"time"
)

func contractSignatures(raw any) M {
	if raw == nil {
		return M{}
	}
	input := obj(raw)
	out := M{}
	for _, party := range []string{"partyA", "partyB"} {
		if input[party] == nil {
			continue
		}
		row := obj(input[party])
		strokes := arr(row["strokes"])
		if len(strokes) == 0 || len(strokes) > 100 {
			fail(400, "请手写签名，最多100笔")
		}
		clean := []any{}
		count := 0
		distance := float64(0)
		for _, value := range strokes {
			points := arr(value)
			if len(points) < 2 {
				fail(400, "签名笔画过短")
			}
			path := []any{}
			var px, py float64
			for i, point := range points {
				pair := arr(point)
				if len(pair) != 2 {
					fail(400, "签名坐标格式不正确")
				}
				x, y := number(pair[0]), number(pair[1])
				if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) || x < 0 || x > 1 || y < 0 || y > 1 {
					fail(400, "签名坐标超出范围")
				}
				if i > 0 {
					distance += math.Hypot(x-px, y-py)
				}
				px, py = x, y
				path = append(path, []any{x, y})
				count++
				if count > 6000 {
					fail(400, "签名过于复杂，请重新签署")
				}
			}
			clean = append(clean, path)
		}
		if distance < 0.04 {
			fail(400, "请填写完整手写签名")
		}
		date := dateInput(row["date"])
		if date > time.Now().UTC().Add(8*time.Hour).Format("2006-01-02") {
			fail(400, "实际签署日期不能晚于今天")
		}
		out[party] = M{"name": txt(row["name"], 120, true), "date": date, "strokes": clean, "confirmedAt": textField(row, "confirmedAt", 50)}
	}
	return out
}

func signContract(st *State, u User, r, b M, now string) string {
	if s(r, "status") != "draft" {
		fail(409, "该合同已锁定，请刷新后查看")
	}
	if s(b, "expectedUpdatedAt") != s(r, "updatedAt") || s(b, "expectedText") != contractText(r) {
		fail(409, "合同已发生变化，请重新阅读并签名")
	}
	if len(contractChecks(r)) > 0 {
		fail(400, "请先完善合同后再签署")
	}
	if !yes(b, "confirmed") {
		fail(400, "请双方确认完整正文及签署方式")
	}
	if s(r, "promotion") == "yes" && !yes(b, "promotionConfirmed") {
		fail(400, "请单独确认作品展示授权；不能代替第三方肖像权人授权")
	}
	signatures := contractSignatures(b["signatures"])
	for _, party := range []string{"partyA", "partyB"} {
		row := obj(signatures[party])
		if len(row) == 0 {
			fail(400, "需要甲乙双方手写签名")
		}
		row["confirmedAt"] = now
	}
	if len(st.ContractExports) >= 50000 {
		fail(400, "导出版本已达上限")
	}
	r["signatures"] = signatures
	r["signingMethod"] = "in-person-handwriting"
	r["status"] = "signed"
	r["signedText"] = contractText(r)
	r["signedAt"] = now
	r["updatedAt"] = now
	r["signedBy"] = memberID(u)
	r["promotionConfirmed"] = yes(b, "promotionConfirmed")
	r["signatureNote"] = fmt.Sprintf("双方同设备手写确认，系统接收时间 %s；未接入实名认证和CA认证。", now)
	export := merge(contractInput(r), M{"id": randomID(16), "ownerId": r["ownerId"], "contractId": r["id"], "createdAt": now, "updatedAt": now, "text": r["signedText"], "signatures": signatures, "signingMethod": r["signingMethod"], "signedAt": now, "signedBy": r["signedBy"], "promotionConfirmed": r["promotionConfirmed"], "exportedBy": memberID(u)})
	st.ContractExports = append(st.ContractExports, export)
	return s(export, "id")
}

func preserveContractSigning(target, source M) {
	if len(obj(source["signatures"])) == 0 {
		return
	}
	target["signatures"] = contractSignatures(source["signatures"])
	for _, key := range []string{"signedText", "signedAt", "signingMethod", "signedBy"} {
		target[key] = textField(source, key, 500000)
	}
	target["promotionConfirmed"] = yes(source, "promotionConfirmed")
}
