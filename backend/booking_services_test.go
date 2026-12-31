package main

import "testing"

func TestBookingServiceTypesManageAndPreserve(t *testing.T) {
	f := newFixture(t)
	created := f.req("alice", "bookings", "POST", f.booking("alice", M{"serviceTypes": []any{"主摄", "视频", "主摄"}}), nil)
	f.status(created, 200)
	id := s(created.body, "id")
	eq(t, len(arr(f.snapshot().Bookings[0]["serviceTypes"])), 2)
	f.status(f.req("alice", "bookings/"+id, "PATCH", f.booking("alice", M{"notes": "旧客户端编辑"}), nil), 200)
	eq(t, len(arr(f.snapshot().Bookings[0]["serviceTypes"])), 2)
	f.status(f.req("admin", "booking-services", "POST", M{"action": "update", "name": "主摄", "target": "主摄影师", "color": "#123456"}, nil), 200)
	eq(t, arr(f.snapshot().Bookings[0]["serviceTypes"])[0], "主摄影师")
	f.status(f.req("admin", "booking-services", "POST", M{"action": "merge", "name": "主摄影师", "target": "视频"}, nil), 200)
	eq(t, len(arr(f.snapshot().Bookings[0]["serviceTypes"])), 1)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, arr(restored.Bookings[0]["serviceTypes"])[0], "视频")
	f.status(f.req("bob", "booking-services", "POST", M{"action": "delete", "name": "视频"}, nil), 403)
	f.status(f.req("admin", "booking-services", "POST", M{"action": "delete", "name": "视频"}, nil), 200)
	eq(t, len(arr(f.snapshot().Bookings[0]["serviceTypes"])), 0)
}
