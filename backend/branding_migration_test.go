package main

import "testing"

func TestLegacyBusinessBackupImportsUnderCurrentBrand(t *testing.T) {
	f := newFixture(t)
	f.status(f.req("alice", "customers", "POST", M{"name": "迁移客户", "phone": "13800000000", "avatar": tinyPNG}, nil), 200)
	backup := f.req("admin", "backup", "GET", nil, nil)
	f.status(backup, 200)
	eq(t, s(backup.body, "application"), "lumotionflow")
	// The previous package used the same schema, with this product identifier.
	backup.body["application"] = "shootdesk"
	old := clone[M](backup.body)
	f.status(f.req("admin", "restore", "POST", M{"backup": backup.body, "confirm": "恢复备份"}, nil), 200)
	eq(t, backup.body, old) // Import must not rewrite the caller's backup object.
	current := f.req("admin", "backup", "GET", nil, nil)
	f.status(current, 200)
	eq(t, s(current.body, "application"), "lumotionflow")
	eq(t, arr(current.body["customers"]), arr(backup.body["customers"]))
	eq(t, current.body["imageFiles"], backup.body["imageFiles"])

	before := f.snapshot()
	for _, invalid := range []M{
		merge(backup.body, M{"application": "unrelated-product"}),
		merge(backup.body, M{"schema": 3}),
		merge(backup.body, M{"imageFiles": M{}}),
	} {
		response := f.req("admin", "restore", "POST", M{"backup": invalid, "confirm": "恢复备份"}, nil)
		f.status(response, 400)
		eq(t, f.snapshot(), before)
	}
}
