package main

import "testing"

func TestCustomerTaxonomyUpdatesAllCustomersAndBackup(t *testing.T) {
	f := newFixture(t)
	create := func(who string) string {
		r := f.req(who, "customers", "POST", M{"name": "客户", "phone": "123", "source": "小红书", "tags": []any{"熟客", "重点客户"}}, nil)
		f.status(r, 200)
		return s(r.body, "id")
	}
	a, b := create("alice"), create("bob")
	change := func(action, kind, name, target, color string) response {
		return f.req("reception", "customer-taxonomy", "POST", M{"action": action, "kind": kind, "name": name, "target": target, "color": color}, nil)
	}
	f.status(change("update", "source", "小红书", "红书推荐", "#cc2244"), 200)
	for _, id := range []string{a, b} {
		c := find(f.snapshot().Customers, id)
		eq(t, s(c, "source"), "红书推荐")
		eq(t, s(obj(obj(c["labelColors"])["source"]), "红书推荐"), "#cc2244")
	}
	f.status(change("merge", "tag", "熟客", "重点客户", ""), 200)
	for _, c := range f.snapshot().Customers {
		eq(t, len(arr(c["tags"])), 1)
	}
	f.status(change("delete", "tag", "重点客户", "", ""), 200)
	for _, c := range f.snapshot().Customers {
		eq(t, len(arr(c["tags"])), 0)
	}
	catalog := customerCatalog(f.snapshot())
	if obj(catalog["tag"])["熟客"] != nil || obj(catalog["tag"])["重点客户"] != nil {
		t.Fatal("deleted defaults reappeared")
	}
	backup := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(obj(customerCatalog(backup)["source"]), "红书推荐"), "#cc2244")
	f.status(f.req("alice", "customer-taxonomy", "POST", M{"kind": "tag", "action": "delete", "name": "高客单"}, nil), 403)
	f.status(change("update", "tag", "高客单", "熟客", "bad"), 400)
	f.status(change("create", "tag", "高客单", "", "#123456"), 409)
	f.status(change("create", "tag", "自定义", "", "#123456"), 200)
	f.status(change("update", "tag", "自定义", "高客单", "#123456"), 409)
}

func TestCustomerVisualStyleManagement(t *testing.T) {
	f := newFixture(t)
	created := f.req("admin", "customers", "POST", M{"name": "风格客户", "phone": "123", "visualStyles": []any{"自然", "纪实"}, "tags": []any{"熟客"}}, nil)
	f.status(created, 200)
	id := s(created.body, "id")
	f.status(f.req("admin", "customer-taxonomy", "POST", M{"kind": "style", "action": "update", "name": "自然", "target": "自然光", "color": "#123456"}, nil), 200)
	c := find(f.snapshot().Customers, id)
	eq(t, arr(c["visualStyles"])[0], "自然光")
	eq(t, arr(c["tags"])[0], "熟客")
	eq(t, s(obj(obj(c["labelColors"])["style"]), "自然光"), "#123456")
	f.status(f.req("admin", "customer-taxonomy", "POST", M{"kind": "style", "action": "merge", "name": "自然光", "target": "纪实"}, nil), 200)
	eq(t, len(arr(find(f.snapshot().Customers, id)["visualStyles"])), 1)
	f.status(f.req("admin", "customer-taxonomy", "POST", M{"kind": "style", "action": "delete", "name": "纪实"}, nil), 200)
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, len(arr(find(restored.Customers, id)["visualStyles"])), 0)
	if obj(customerCatalog(restored)["style"])["纪实"] != nil {
		t.Fatal("deleted visual style reappeared")
	}
}

func TestCustomerServiceTags(t *testing.T) {
	f := newFixture(t)
	r := f.req("admin", "customers", "POST", M{"name": "服务客户", "phone": "123", "serviceTags": []any{"摄影", "快剪"}}, nil)
	f.status(r, 200)
	id := s(r.body, "id")
	eq(t, arr(find(f.snapshot().Customers, id)["serviceTags"]), []any{"摄影", "快剪"})
	f.status(f.req("admin", "customers/"+id, "PATCH", M{"name": "服务客户", "phone": "123", "serviceTags": []any{"摄影", "快剪"}}, nil), 200)
	f.status(f.req("admin", "customer-taxonomy", "POST", M{"kind": "service", "action": "update", "name": "摄影", "target": "照片拍摄", "color": "#123456"}, nil), 200)
	saved := find(f.snapshot().Customers, id)
	eq(t, arr(saved["serviceTags"]), []any{"照片拍摄", "快剪"})
	f.status(f.req("admin", "customer-taxonomy", "POST", M{"kind": "service", "action": "merge", "name": "照片拍摄", "target": "快剪"}, nil), 200)
	eq(t, len(arr(find(f.snapshot().Customers, id)["serviceTags"])), 1)
	f.status(f.req("admin", "customers/"+id, "PATCH", M{"name": "服务客户", "phone": "123"}, nil), 200)
	eq(t, arr(find(f.snapshot().Customers, id)["serviceTags"]), []any{"快剪"})
	restored := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, arr(find(restored.Customers, id)["serviceTags"])[0], "快剪")
	f.status(f.req("admin", "customer-taxonomy", "POST", M{"kind": "service", "action": "delete", "name": "快剪"}, nil), 200)
	eq(t, len(arr(find(f.snapshot().Customers, id)["serviceTags"])), 0)
}
