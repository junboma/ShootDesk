package main

import (
	"sync"
	"testing"
	"time"
)

// Completion while the business mutex is held proves the idle path does not
// enter the write reservation; this does not depend on worker tick counts.
func deliveryWithoutWriteReservation(t *testing.T, f *fixture, revision string) {
	t.Helper()
	type result struct {
		delivery *staffDelivery
		err      error
	}
	done := make(chan result, 1)
	f.store.writes.Lock()
	go func() {
		delivery, err := f.app.staffClaimDelivery(revision)
		done <- result{delivery, err}
	}()
	select {
	case got := <-done:
		f.store.writes.Unlock()
		if got.err != nil || got.delivery != nil {
			t.Fatalf("idle claim = %v, %v", got.delivery, got.err)
		}
	case <-time.After(2 * time.Second):
		f.store.writes.Unlock()
		<-done
		t.Fatal("inactive delivery waited for the business write reservation")
	}
}

func TestStaffDeliveryIdlePreflightDoesNotWaitForBusinessWrites(t *testing.T) {
	for _, scenario := range []string{"empty", "future-retry", "active-lease", "finished", "disabled", "stale-revision", "old-queue", "local-budget", "remote-quota"} {
		t.Run(scenario, func(t *testing.T) {
			f := staffFixture(t)
			staffBind(t, f, "alice", "ou_alice")
			cfg, revision := readFeishuAppConfigSnapshot(f.store.db)
			now := time.Now().Unix()
			var err error
			switch scenario {
			case "empty":
				_, err = f.store.db.Exec("DELETE FROM app_staff_jobs")
			case "future-retry":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET next_at=?", now+3600)
			case "active-lease":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET status='sending',delivery_until=?", now+3600)
			case "finished":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET status='sent'")
			case "disabled":
				_, err = f.store.db.Exec("UPDATE studio_meta SET settings=json_set(settings,'$.staffCollaborationEnabled',json('false')) WHERE id=1")
			case "stale-revision":
				revision = "outdated-connection"
			case "old-queue":
				_, err = f.store.db.Exec("UPDATE app_staff_jobs SET app_revision='old-connection'")
			case "local-budget":
				_, err = f.store.db.Exec("INSERT OR REPLACE INTO app_integration_secrets(name,value) VALUES('staff_external',?)", jsonText(M{"monthlyBudget": 1}))
				must(err)
				_, err = f.store.db.Exec("INSERT OR REPLACE INTO app_staff_usage(month,app_id,tenant,used) VALUES(?,?,?,1)", staffMonth(), cfg.AppID, cfg.TenantKey)
			case "remote-quota":
				_, err = f.store.db.Exec("INSERT INTO app_staff_api_pause(app_id,tenant,until_at) VALUES(?,?,?)", cfg.AppID, cfg.TenantKey, now+3600)
			}
			must(err)
			deliveryWithoutWriteReservation(t, f, revision)
			if scenario == "future-retry" || scenario == "local-budget" || scenario == "remote-quota" {
				var pending int
				must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE status='pending' AND attempts=0").Scan(&pending))
				if pending == 0 {
					t.Fatal("waiting delivery must retain its pending job and attempts")
				}
			}
		})
	}
}

func TestStaffDeliveryDuePreflightStillClaimsOnlyOnce(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	_, revision := readFeishuAppConfigSnapshot(f.store.db)
	var count int
	must(f.store.db.QueryRow("SELECT count(*) FROM app_staff_jobs WHERE status='pending'").Scan(&count))
	if count != 1 {
		t.Fatalf("fixture needs one pending delivery, got %d", count)
	}
	var wg sync.WaitGroup
	results := make(chan *staffDelivery, 8)
	errors := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			delivery, err := f.app.staffClaimDelivery(revision)
			results <- delivery
			errors <- err
		})
	}
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	claimed := 0
	for delivery := range results {
		if delivery != nil {
			claimed++
		}
	}
	if claimed != 1 {
		t.Fatalf("concurrent claims = %d, want 1", claimed)
	}
	var attempts int
	must(f.store.db.QueryRow("SELECT attempts FROM app_staff_jobs").Scan(&attempts))
	if attempts != 1 {
		t.Fatalf("claim advanced attempts %d times", attempts)
	}
}

func TestStaffDeliveryPreflightRecoversExpiredTerminalLease(t *testing.T) {
	for _, scenario := range []string{"current-connection", "old-connection"} {
		t.Run(scenario, func(t *testing.T) {
			f := staffFixture(t)
			staffBind(t, f, "alice", "ou_alice")
			_, revision := readFeishuAppConfigSnapshot(f.store.db)
			jobRevision := revision
			if scenario == "old-connection" {
				jobRevision = "old-connection"
			}
			_, err := f.store.db.Exec("UPDATE app_staff_jobs SET status='sending',attempts=5,delivery_until=?,delivery_token='expired',app_revision=?", time.Now().Add(-time.Second).Unix(), jobRevision)
			must(err)
			delivery, err := f.app.staffClaimDelivery(revision)
			if err != nil || delivery != nil {
				t.Fatalf("expired terminal claim = %v, %v", delivery, err)
			}
			var status, token string
			must(f.store.db.QueryRow("SELECT status,delivery_token FROM app_staff_jobs").Scan(&status, &token))
			if status != "failed" || token != "" {
				t.Fatal("terminal expired lease was not settled")
			}
		})
	}
}
