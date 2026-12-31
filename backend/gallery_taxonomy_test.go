package main

import "testing"

func TestGalleryTagsManagedIndependently(t *testing.T) {
	f := newFixture(t)
	created := f.req("admin", "media", "POST", M{"title": "旧客片", "kind": "album", "purpose": "client", "url": "https://example.com/album", "category": "婚纱照", "tags": []any{"外景", "婚礼", "婚纱照"}}, nil)
	f.status(created, 200)
	f.status(f.req("admin", "gallery-taxonomy", "POST", M{"kind": "tag", "action": "merge", "name": "婚纱照", "target": "婚礼"}, nil), 200)
	m := item(f.snapshot().Media, s(created.body, "id"))
	eq(t, s(m, "category"), "婚纱照")
	eq(t, len(arr(m["tags"])), 2)
	f.status(f.req("admin", "gallery-taxonomy", "POST", M{"kind": "tag", "action": "delete", "name": "婚礼"}, nil), 200)
	m = item(f.snapshot().Media, s(created.body, "id"))
	eq(t, len(arr(m["tags"])), 1)
	eq(t, arr(m["tags"])[0], "外景")
}

func TestGalleryTaxonomyUpdatesAndPersists(t *testing.T) {
	f := newFixture(t)
	create := func(category string, tags []any) string {
		r := f.req("admin", "media", "POST", M{"title": "album", "kind": "album", "purpose": "client", "url": "https://example.com/album", "category": category, "tags": tags}, nil)
		f.status(r, 200)
		return s(r.body, "id")
	}
	first := create("Wedding", []any{"Outdoor", "Portrait"})
	second := create("Wedding", []any{"Outdoor"})
	change := func(kind, action, name, target string) {
		f.status(f.req("reception", "gallery-taxonomy", "POST", M{"kind": kind, "action": action, "name": name, "target": target}, nil), 200)
	}
	change("category", "create", "Travel", "")
	change("category", "rename", "Wedding", "Ceremony")
	for _, id := range []string{first, second} {
		if s(item(f.snapshot().Media, id), "category") != "Ceremony" {
			t.Fatal("rename did not update all albums")
		}
	}
	change("tag", "merge", "Outdoor", "Portrait")
	for _, id := range []string{first, second} {
		tags := arr(item(f.snapshot().Media, id)["tags"])
		if len(tags) != 1 || tags[0] != "Portrait" {
			t.Fatal("tag merge failed", tags)
		}
	}
	change("category", "merge", "Ceremony", "Travel")
	change("tag", "delete", "Portrait", "")
	if len(arr(item(f.snapshot().Media, first)["tags"])) != 0 {
		t.Fatal("deleted tag remains")
	}
	change("category", "delete", "Travel", "")
	st := f.snapshot()
	if len(st.Media) != 2 || s(st.Media[0], "category") != "" {
		t.Fatal("delete removed albums or retained category")
	}
	change("tag", "create", "Unused", "")
	f.status(f.req("admin", "settings", "PATCH", M{"publicBaseUrl": "https://example.com"}, nil), 200)
	st = f.snapshot()
	if !contains(st.Settings["galleryTags"], "Unused") {
		t.Fatal("settings update lost unused term")
	}
	restored := validateBackup(M{"application": "lumotionflow", "schema": currentSchema, "staffWorkflows": []any{}, "dailyIncome": []any{}, "contracts": []any{}, "contractTemplates": []any{}, "contractExports": []any{}, "revision": 0, "members": []any{}, "customers": []any{}, "bookings": []any{}, "media": []any{}, "packages": []any{}, "payments": []any{}, "settings": st.Settings})
	if !contains(restored.Settings["galleryTags"], "Unused") {
		t.Fatal("backup lost taxonomy")
	}
}

func TestGalleryTaxonomyAuthorizationAndValidation(t *testing.T) {
	f := newFixture(t)
	payload := M{"kind": "category", "action": "create", "name": "Existing"}
	f.status(f.req("alice", "gallery-taxonomy", "POST", payload, nil), 403)
	f.status(f.req("admin", "gallery-taxonomy", "POST", payload, nil), 200)
	revision := f.snapshot().Revision
	f.status(f.req("admin", "gallery-taxonomy", "POST", payload, nil), 409)
	f.status(f.req("admin", "gallery-taxonomy", "POST", M{"kind": "category", "action": "merge", "name": "Existing", "target": "Missing"}, nil), 400)
	f.status(f.req("admin", "gallery-taxonomy", "POST", M{"kind": "category", "action": "delete", "name": "Missing"}, nil), 404)
	if f.snapshot().Revision != revision {
		t.Fatal("failed edit changed revision")
	}
	f.status(f.req("admin", "gallery-taxonomy", "POST", M{"kind": "category", "action": "create", "name": "Other"}, map[string]string{"If-Match": "0"}), 409)
	f.status(f.at(f.server.URL+"/not-an-app"+"/api/gallery-taxonomy", "admin", "POST", payload, nil), 404)
}
