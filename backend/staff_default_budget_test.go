package main

import "testing"

func TestStaffDefaultBudgetPreservesSavedChoices(t *testing.T) {
	f := newFixture(t)
	cfg := readStaffExternalConfig(f.store.db)
	eq(t, cfg.MonthlyBudget, 1_000_000)
	if cfg.Tasks || cfg.Calendar || cfg.Bitable {
		t.Fatal("default budget enabled optional sync")
	}
	for _, budget := range []int{0, 5000, 1_000_000} {
		cfg.MonthlyBudget = budget
		_, err := f.store.db.Exec("INSERT OR REPLACE INTO app_integration_secrets(name,value) VALUES('staff_external',?)", jsonText(cfg))
		must(err)
		eq(t, readStaffExternalConfig(f.store.db).MonthlyBudget, budget)
	}
}
