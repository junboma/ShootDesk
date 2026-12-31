package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func preparedBooking(t *testing.T, f *fixture) M {
	t.Helper()
	c := f.req("alice", "customers", "POST", M{"name": "拍前测试客户", "wechat": "test-plan"}, nil)
	f.status(c, 200)
	b := f.req("alice", "bookings", "POST", f.booking("alice", M{"customerId": c.body["id"], "preparation": M{"requirements": "自然光，带两套衣服", "referenceImages": []any{M{"dataUrl": tinyPNG, "caption": "构图参考"}}}, "checklist": []any{M{"id": "battery", "text": "备好电池", "done": false}}}), nil)
	f.status(b, 200)
	return f.snapshot().Bookings[0]
}

func TestPreparationManualConfirmationAndInvalidation(t *testing.T) {
	f := newFixture(t)
	b := preparedBooking(t, f)
	route := "bookings/" + s(b, "id")
	eq(t, s(obj(b["clientConfirmation"]), "status"), "pending")
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": true, "note": "微信已核对", "recordedAt": "fake", "recordedBy": "fake"}, nil), 200)
	b = f.snapshot().Bookings[0]
	c := obj(b["clientConfirmation"])
	eq(t, s(c, "status"), "recorded")
	eq(t, s(c, "recordedBy"), "alice")
	if s(c, "recordedAt") == "" || s(c, "recordedAt") == "fake" {
		t.Fatal("confirmation stamp must come from server")
	}
	// Completion, delivery, internal notes and execution progress are independent.
	f.status(f.req("alice", route, "PATCH", merge(b, M{"status": "completed", "deliveryStatus": "retouching", "notes": "内部记录", "checklist": []any{M{"id": "battery", "text": "备好电池", "done": true}}}), nil), 200)
	b = f.snapshot().Bookings[0]
	eq(t, b["clientConfirmation"], c)
	// Schedule edits by older clients keep the plan, but invalidate its confirmation.
	f.status(f.req("alice", route, "PATCH", f.booking("alice", M{"customerId": b["customerId"], "start": "2026-12-23T13:00", "end": "2026-12-23T14:00"}), nil), 200)
	b = f.snapshot().Bookings[0]
	eq(t, obj(b["preparation"])["requirements"], "自然光，带两套衣服")
	eq(t, obj(arr(b["checklist"])[0])["done"], true)
	eq(t, s(obj(b["clientConfirmation"]), "status"), "outdated")
	eq(t, obj(obj(b["clientConfirmation"])["snapshot"])["start"], "2026-12-23T10:00")
	// Neither a full-form write nor a forged field can make an outdated plan confirmed.
	f.status(f.req("alice", route, "PATCH", merge(b, M{"clientConfirmation": c}), nil), 200)
	eq(t, s(obj(f.snapshot().Bookings[0]["clientConfirmation"]), "status"), "outdated")
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": true, "note": "重新确认"}, nil), 200)
	b = f.snapshot().Bookings[0]
	eq(t, obj(obj(b["clientConfirmation"])["snapshot"])["start"], b["start"])
	f.status(f.req("alice", route, "PATCH", merge(b, M{"preparation": M{"requirements": "需求已变", "referenceImages": []any{}}}), nil), 200)
	eq(t, s(obj(f.snapshot().Bookings[0]["clientConfirmation"]), "status"), "outdated")
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": false}, nil), 200)
	eq(t, f.snapshot().Bookings[0]["clientConfirmation"], pendingClientConfirmation())
}

func TestPreparationImagePermissionsAndCompleteBackup(t *testing.T) {
	f := newFixture(t)
	b := preparedBooking(t, f)
	id := s(b, "id")
	ref := bookingRefs(b)[0]
	route := "booking-images/" + id + "/" + s(ref, "id")
	f.status(f.req("alice", route, "GET", nil, nil), 200)
	f.status(f.req("bob", route, "GET", nil, nil), 403)
	f.status(f.req("", route, "GET", nil, nil), 401)
	f.status(f.req("bob", "bookings", "POST", f.booking("bob", M{"preparation": M{"referenceImages": []any{ref}}}), nil), 403)
	for _, role := range []string{"assistant", "makeup"} {
		m := f.req("admin", "members", "POST", memberData(role, role), nil)
		f.status(m, 200)
		f.ids[role] = s(m.body, "id")
	}
	f.status(f.req("alice", "bookings/"+id, "PATCH", merge(b, M{"makeupArtistId": f.ids["makeup"], "assistantIds": []any{f.ids["assistant"]}}), nil), 200)
	for _, who := range []string{"bob", "assistant", "makeup"} {
		visible := f.req(who, "state", "GET", nil, nil)
		f.status(visible, 200)
		for _, raw := range arr(visible.body["bookings"]) {
			row := obj(raw)
			for _, field := range []string{"preparation", "checklist", "clientConfirmation"} {
				if row[field] != nil {
					t.Fatalf("%s exposed to %s", field, who)
				}
			}
		}
		f.status(f.req(who, route, "GET", nil, nil), 403)
		f.status(f.req(who, "bookings/"+id, "PATCH", M{"action": "client-confirmation", "confirmed": true}, nil), 403)
	}
	f.status(f.req("alice", "bookings/"+id, "PATCH", M{"action": "client-confirmation", "confirmed": true}, nil), 200)
	b = f.snapshot().Bookings[0]
	f.status(f.req("alice", "bookings/"+id, "PATCH", merge(b, M{"preparation": M{"requirements": "已移除当前图", "referenceImages": []any{}}}), nil), 200)
	// Its previous confirmation version remains viewable and included in backup.
	f.status(f.req("alice", route, "GET", nil, nil), 200)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	restored := validateBackup(backup.body)
	eq(t, restored.Bookings, f.snapshot().Bookings)
	images := Images{dir: filepath.Join(t.TempDir(), "images")}
	images.restore(restored, backup.body["imageFiles"])
	if !bytes.Equal(images.read(ref), f.app.Images.read(ref)) {
		t.Fatal("reference image changed during restore")
	}
	expectError(t, 400, func() { images.restore(restored, M{}) })
	delete(restored.Bookings[0], "preparation")
	delete(restored.Bookings[0], "checklist")
	delete(restored.Bookings[0], "clientConfirmation")
	defaults := validateBackup(obj(clone[any](restored)))
	eq(t, defaults.Bookings[0]["preparation"], preparationInput(nil))
	eq(t, defaults.Bookings[0]["checklist"], []any{})
	eq(t, defaults.Bookings[0]["clientConfirmation"], pendingClientConfirmation())
}

func TestPreparationValidationAndStaleConfirmation(t *testing.T) {
	f := newFixture(t)
	b := preparedBooking(t, f)
	route := "bookings/" + s(b, "id")
	stale := fmt.Sprint(f.snapshot().Revision)
	f.status(f.req("alice", route, "PATCH", merge(b, M{"location": "新地点"}), nil), 200)
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": true}, map[string]string{"If-Match": stale}), 409)
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": "yes"}, nil), 400)
	eq(t, s(obj(f.snapshot().Bookings[0]["clientConfirmation"]), "status"), "pending")
	for _, invalid := range []any{[]any{nil}, []any{M{"id": "a", "text": ""}}, []any{M{"id": "a", "text": "电池", "done": "yes"}}, []any{M{"id": "a", "text": "电池"}, M{"id": "a", "text": "合影"}}, []any{M{"id": "a", "text": strings.Repeat("字", 201)}}} {
		f.status(f.req("alice", route, "PATCH", merge(b, M{"checklist": invalid}), nil), 400)
	}
	f.status(f.req("alice", route, "PATCH", merge(b, M{"preparation": M{"requirements": strings.Repeat("字", 4001)}}), nil), 400)
	f.status(f.req("alice", route, "PATCH", merge(b, M{"preparation": M{"referenceImages": []any{nil}}}), nil), 400)
	f.status(f.req("alice", route, "PATCH", merge(b, M{"customerId": ""}), nil), 200)
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": true}, nil), 400)
	f.status(f.req("alice", route, "PATCH", merge(b, M{"status": "cancelled"}), nil), 200)
	f.status(f.req("alice", route, "PATCH", M{"action": "client-confirmation", "confirmed": true}, nil), 400)
}

func TestClientConfirmationTracksOnlyAgreedContent(t *testing.T) {
	before := bookingInput(M{"title": "写真", "photographerId": "p1", "customerId": "c1", "start": "2026-12-25T10:00", "end": "2026-12-25T11:00"})
	before["clientConfirmation"] = M{"status": "recorded", "note": "已核对", "recordedAt": "2026-12-24T10:00:00Z", "recordedBy": "摄影师", "snapshot": clientConfirmationSnapshot(before)}
	for _, change := range []M{{"title": "新主题"}, {"customerId": "c2"}, {"photographerId": "p2"}, {"location": "新地点"}, {"pricing": M{"mode": "custom", "unitPriceCents": 10000, "totalCents": 10000}}, {"preparation": M{"requirements": "新服装", "referenceImages": []any{}}}, {"status": "cancelled"}} {
		next := merge(before, change)
		refreshClientConfirmation(next, before)
		eq(t, s(obj(next["clientConfirmation"]), "status"), "outdated")
		eq(t, obj(next["clientConfirmation"])["snapshot"], obj(before["clientConfirmation"])["snapshot"])
	}
	for _, change := range []M{{"notes": "内部备注"}, {"crewNotes": "协作备注"}, {"status": "completed"}, {"deliveryStatus": "delivered"}, {"checklist": []any{M{"id": "a", "text": "电池", "done": true}}}} {
		next := merge(before, change)
		refreshClientConfirmation(next, before)
		eq(t, s(obj(next["clientConfirmation"]), "status"), "recorded")
	}
}
