package main

// Costs belong to a shoot, not to customer receipts. Paid/unpaid is a manual
// settlement flag; reporting uses the shoot date, not a bank transaction date.
func costsInput(raw any) []any {
	rows := arr(raw)
	if len(rows) > 100 {
		fail(400, "每次拍摄最多登记 100 项成本")
	}
	clean := []any{}
	for _, value := range rows {
		b := obj(value)
		clean = append(clean, M{
			"category":    txt(b["category"], 40, true),
			"amountCents": integer(b["amountCents"], 1, 100_000_000, "成本金额"),
			"status":      one(def(b, "status", "unpaid"), "unpaid", "paid"),
			"payee":       textField(b, "payee", 80),
			"notes":       textField(b, "notes", 300),
		})
	}
	return clean
}

func bookingCosts(b M) (total, paid int64) {
	for _, value := range arr(b["costs"]) {
		row := obj(value)
		total += n(row, "amountCents")
		if s(row, "status") == "paid" {
			paid += n(row, "amountCents")
		}
	}
	return
}
