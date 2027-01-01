package main

import (
	"strings"
	"testing"
)

func TestStaffDeliveryViewProjectsTitlesAndKeepsCardActionsPrivate(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	_, err := f.store.db.Exec("UPDATE app_staff_jobs SET body=?,status='failed',attempts=3,error='missing permission',updated_at=1798760100", `{"header":{"title":{"content":"预约确认 <主题>"}},"_signature":"private_signature","elements":[{"value":{"token":"private_action"}}]}`)
	must(err)
	res := f.req("admin", "staff?jobStatus=failed", "GET", nil, nil)
	f.status(res, 200)
	jobs := arr(res.body["jobs"])
	if len(jobs) == 0 {
		t.Fatal("missing delivery jobs")
	}
	job := obj(jobs[0])
	eq(t, s(job, "title"), "预约确认 <主题>")
	eq(t, s(job, "status"), "failed")
	eq(t, n(job, "attempts"), 3)
	eq(t, s(job, "error"), "missing permission")
	if strings.Contains(jsonText(res.body), "private_") {
		t.Fatal("delivery view exposed card credentials")
	}
	res = f.req("alice", "staff", "GET", nil, nil)
	f.status(res, 200)
	if _, exists := res.body["jobs"]; exists {
		t.Fatal("non-admin received delivery jobs")
	}
	_, err = f.store.db.Exec("UPDATE app_staff_jobs SET body='invalid json'")
	must(err)
	res = f.req("admin", "staff", "GET", nil, nil)
	f.status(res, 200)
	eq(t, s(obj(arr(res.body["jobs"])[0]), "title"), "协作通知")
}
