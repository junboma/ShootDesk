package main

import (
	"strings"
	"testing"
)

func TestCustomerShootProfilePreservedAndPrivate(t *testing.T) {
	f := newFixture(t)
	profile := M{"name": "合作客户", "phone": "123", "shootingPreferences": "提前确认流程", "visualStyles": []any{"自然", "纪实"}, "shootingRestrictions": "不拍低角度", "serviceTags": []any{"摄影", "快剪"}, "deliveryRequirements": "七日内交付 JPEG"}
	created := f.req("alice", "customers", "POST", profile, nil)
	f.status(created, 200)
	id := s(created.body, "id")
	f.status(f.req("alice", "customers/"+id, "PATCH", M{"name": "改名", "phone": "123"}, nil), 200)
	saved := find(f.snapshot().Customers, id)
	eq(t, s(saved, "shootingRestrictions"), "不拍低角度")
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(find(restored.Customers, id), "deliveryRequirements"), "七日内交付 JPEG")
	eq(t, len(arr(find(restored.Customers, id)["visualStyles"])), 2)
	f.status(f.req("bob", "customers/"+id, "PATCH", profile, nil), 403)
	view := f.req("bob", "state", "GET", nil, nil)
	f.status(view, 200)
	if strings.Contains(string(view.raw), "不拍低角度") {
		t.Fatal("customer profile leaked")
	}
	profile["shootingPreferences"] = strings.Repeat("字", 2001)
	f.status(f.req("alice", "customers/"+id, "PATCH", profile, nil), 400)
	f.status(f.req("alice", "customers/"+id, "PATCH", M{"name": "改名", "phone": "123", "shootingPreferences": "", "visualStyles": []any{}, "shootingRestrictions": "", "serviceTags": []any{}, "deliveryRequirements": ""}, nil), 200)
	eq(t, s(find(f.snapshot().Customers, id), "shootingRestrictions"), "")
}
