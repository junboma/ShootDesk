package main

import "time"

// Quick collection stays a real receipt in the same transaction as the booking.
// Selecting unpaid never deletes receipts or creates an implicit refund.
func bookingQuickReceipt(st *State, u User, booking M, raw any, now string) {
	if raw == nil {
		return
	}
	if !owns(u, booking) {
		fail(403, "只能登记本人主导业务的收款")
	}
	b := obj(raw)
	mode := one(b["mode"], "paid", "partial")
	if s(booking, "kind") != "shoot" || s(booking, "status") == "cancelled" {
		fail(400, "休息或已取消预约不能快捷收款")
	}
	price := obj(booking["pricing"])
	if s(price, "mode") == "none" || s(price, "mode") == "mutual" || n(price, "totalCents") <= 0 {
		fail(400, "请先填写有效报价，再登记收款")
	}
	due := n(price, "totalCents") - bookingNet(*st, s(booking, "id"))
	if due <= 0 {
		if mode == "paid" {
			return
		}
		fail(400, "本单已收全款，请在收退款明细中核对")
	}
	amount := due
	if mode == "partial" {
		amount = integer(b["amountCents"], 1, 100_000_000, "本次收款")
		if amount > due {
			fail(400, "本次收款不能超过剩余未收金额")
		}
	}
	if len(st.Payments) >= 100000 {
		fail(400, "收款记录已达上限")
	}
	date := dateInput(b["date"])
	if date > time.Now().UTC().Add(8*time.Hour).Format("2006-01-02") {
		fail(400, "实际收款日期不能晚于今天")
	}
	method := one(def(b, "method", "unknown"), "wechat", "alipay", "unknown")
	st.Payments = append(st.Payments, M{"id": randomID(16), "bookingId": booking["id"], "photographerId": booking["photographerId"], "type": "receipt", "method": method, "amountCents": amount, "date": date, "notes": "预约表单快捷登记实际收款", "createdAt": now, "updatedAt": now})
}
