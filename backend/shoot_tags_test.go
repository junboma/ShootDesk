package main

import "testing"

func TestShootTagsManageBookingsAndPreserveBackup(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"category": "婚礼"}), nil)
	f.status(created, 200)
	f.status(f.req("alice", "shoot-tags", "POST", M{"action": "update", "name": "婚礼", "target": "婚礼纪实", "color": "#123456"}, nil), 403)
	f.status(f.req("admin", "shoot-tags", "POST", M{"action": "update", "name": "婚礼", "target": "婚礼纪实", "color": "#123456"}, nil), 200)
	eq(t, s(f.snapshot().Bookings[0], "category"), "婚礼纪实")
	eq(t, s(shootTagCatalog(f.snapshot()), "婚礼纪实"), "#123456")
	f.status(f.req("alice", "shoot-tags", "POST", M{"action": "create", "name": "胶片", "color": "#654321"}, nil), 200)
	f.status(f.req("admin", "shoot-tags", "POST", M{"action": "merge", "name": "婚礼纪实", "target": "胶片"}, nil), 200)
	eq(t, s(f.snapshot().Bookings[0], "category"), "胶片")
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(shootTagCatalog(restored), "胶片"), "#654321")
	if shootTagCatalog(restored)["婚礼"] != nil {
		t.Fatal("renamed default returned")
	}
	f.status(f.req("admin", "shoot-tags", "POST", M{"action": "delete", "name": "胶片"}, nil), 200)
	eq(t, s(f.snapshot().Bookings[0], "category"), "")
	f.status(f.req("admin", "shoot-tags", "POST", M{"action": "create", "name": "危险", "color": "red"}, nil), 400)
	f.status(f.req("admin", "shoot-tags", "POST", M{"action": "create", "name": "约拍", "color": "#123456"}, nil), 409)
}
