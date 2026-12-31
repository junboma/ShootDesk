package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStaffAPIEndpointGroupsResourceIDsAndSeparatesOperations(t *testing.T) {
	for _, pair := range [][2]string{
		{"/open-apis/im/v1/messages/m1", "/open-apis/im/v1/messages/m2"},
		{"/open-apis/task/v2/tasks/a?user_id_type=open_id", "/open-apis/task/v2/tasks/b"},
		{"/open-apis/calendar/v4/calendars/a/events/e1/attendees?page_token=private", "/open-apis/calendar/v4/calendars/b/events/e2/attendees"},
		{"/open-apis/bitable/v1/apps/a/tables/t1/records/r1", "/open-apis/bitable/v1/apps/b/tables/t2/records/r2"},
	} {
		key := staffAPIEndpoint("GET", pair[0])
		eq(t, key, staffAPIEndpoint("GET", pair[1]))
		if key == staffAPIEndpoint("PATCH", pair[0]) || strings.Contains(key, "private") {
			t.Fatal("API bucket mixed methods or retained resource details")
		}
	}
}

func TestStaffAPISharedCooldownPersistsAndDoesNotConsumeBudget(t *testing.T) {
	f := staffFixture(t)
	cfg := readFeishuAppConfig(f.store.db)
	calls := 0
	transport := staffTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		header := http.Header{}
		header.Set("x-ogw-ratelimit-reset", "120")
		header.Set("Retry-After", "180")
		return &http.Response{StatusCode: 429, Header: header, Body: io.NopCloser(strings.NewReader(`{"code":99991400}`)), Request: r}, nil
	})
	f.app.StaffHTTP = &http.Client{Transport: transport}
	call := func(app *App, config feishuAppConfig, path string) error {
		request, err := http.NewRequest("GET", "https://open.feishu.cn"+path, nil)
		must(err)
		response, err := app.staffHTTPClient(config).Do(request)
		if response != nil {
			response.Body.Close()
		}
		return err
	}
	path := "/open-apis/task/v2/tasks/a"
	if err := call(f.app, cfg, path); err != nil {
		t.Fatal(err)
	}
	// A fresh runtime using the same DB must obey a different job's cooldown.
	fresh := &App{Store: f.store, StaffHTTP: &http.Client{Transport: transport}}
	err := call(fresh, cfg, "/open-apis/task/v2/tasks/b?user_id_type=open_id")
	var deferred staffAPIDeferred
	if !errors.As(err, &deferred) || deferred.until.Before(time.Now().Add(175*time.Second)) {
		t.Fatalf("shared server recovery time lost: %v", err)
	}
	eq(t, calls, 1)
	var used int
	must(f.store.db.QueryRow("SELECT used FROM app_staff_usage WHERE month=? AND app_id=? AND tenant=?", staffMonth(), cfg.AppID, cfg.TenantKey).Scan(&used))
	eq(t, used, 1)
	// Another API and another app have independent limits.
	must(call(fresh, cfg, "/open-apis/calendar/v4/calendars/c/events/e"))
	other := cfg
	other.AppID = "cli_other_application"
	must(call(fresh, other, path))
	eq(t, calls, 3)
}

func TestStaffAPIConcurrentRequestsArePacedAndCancelledWaitDoesNotSend(t *testing.T) {
	f := staffFixture(t)
	cfg := readFeishuAppConfig(f.store.db)
	var mu sync.Mutex
	var times []time.Time
	f.app.StaffHTTP = &http.Client{Transport: staffTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		times = append(times, time.Now())
		mu.Unlock()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0}`)), Header: http.Header{}, Request: r}, nil
	})}
	var group sync.WaitGroup
	for range 3 {
		group.Go(func() {
			r, err := http.NewRequest("GET", "https://open.feishu.cn/open-apis/task/v2/tasks/a", nil)
			must(err)
			response, err := f.app.staffHTTPClient(cfg).Do(r)
			if err != nil {
				t.Error(err)
			} else {
				response.Body.Close()
			}
		})
	}
	group.Wait()
	eq(t, len(times), 3)
	for i := 1; i < len(times); i++ {
		if times[i].Sub(times[i-1]) < 200*time.Millisecond {
			t.Fatal("same API requests were sent in a burst")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(f.app.staffAdmitRequest(ctx, cfg, staffAPIEndpoint("GET", "/open-apis/task/v2/tasks/a")), context.Canceled) {
		t.Fatal("cancelled admission did not stop")
	}
}

func TestStaffAPIDeferredJobsRetainRetriesAndDoNotBecomeUncertain(t *testing.T) {
	for _, kind := range []string{"card", "external"} {
		t.Run(kind, func(t *testing.T) {
			f := staffFixture(t)
			staffBind(t, f, "alice", "ou_alice")
			path, table := "/open-apis/im/v1/messages", "app_staff_jobs"
			if kind == "external" {
				externalSettings(t, f, M{"tasks": true})
				externalBooking(t, f)
				path, table = "/open-apis/task/v2/tasks", "app_staff_external"
			}
			cfg, revision := readFeishuAppConfigSnapshot(f.store.db)
			f.app.staffPauseAPI(cfg, staffAPIEndpoint("POST", path), 180)
			calls := 0
			externalTransport(f, func(*http.Request, M) (int, M, error) {
				calls++
				return 200, M{"code": 0}, nil
			})
			for range 6 {
				_, err := f.store.db.Exec("UPDATE " + table + " SET next_at=0")
				must(err)
				if kind == "card" {
					f.app.staffDeliver(context.Background(), cfg, revision)
				} else {
					externalSteps(f, 1)
				}
			}
			eq(t, calls, 0)
			var failed int
			must(f.store.db.QueryRow("SELECT count(*) FROM " + table + " WHERE attempts<>0 OR status IN ('failed','uncertain')").Scan(&failed))
			eq(t, failed, 0)
		})
	}
}

func TestStaffAPILegacy400AndRetryAfterAreHandled(t *testing.T) {
	f := staffFixture(t)
	cfg := readFeishuAppConfig(f.store.db)
	calls := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		calls++
		return 400, M{"code": 99991400}, nil
	})
	_, err := f.app.staffExternalAPI(context.Background(), cfg, "GET", "/task/v2/tasks/a", nil)
	if err == nil {
		t.Fatal("legacy throttling was accepted")
	}
	_, err = f.app.staffExternalAPI(context.Background(), cfg, "GET", "/task/v2/tasks/b", nil)
	if !staffIsAPIDeferred(err) {
		t.Fatalf("legacy throttling did not gate other jobs: %v", err)
	}
	eq(t, calls, 1)
	now := time.Now().UTC().Truncate(time.Second)
	header := http.Header{"Retry-After": []string{now.Add(120 * time.Second).Format(http.TimeFormat)}}
	if staffAPIRetryDelay(header, now) < 120 {
		t.Fatal("HTTP-date Retry-After ignored")
	}
}

func TestStaffTaskPollHonorsRetryTimeBeforeClaiming(t *testing.T) {
	f := staffFixture(t)
	staffBind(t, f, "alice", "ou_alice")
	externalSettings(t, f, M{"tasks": true})
	externalBooking(t, f)
	_, err := f.store.db.Exec("UPDATE app_staff_external SET status='poll-failed',remote_id='task_existing',check_requested=1,next_at=?", time.Now().Add(3*time.Minute).Unix())
	must(err)
	job, err := f.app.staffExternalClaim()
	if err != nil || job != nil {
		t.Fatalf("poll ignored scheduled retry time: %v", err)
	}
}

func TestStaffAPITokenCooldownRetainsDeferredErrorThroughSDK(t *testing.T) {
	f := staffFixture(t)
	cfg := readFeishuAppConfig(f.store.db)
	cfg.AppID = "cli_uncached_" + randomID(8)
	f.app.staffPauseAPI(cfg, staffAPIEndpoint("POST", "/open-apis/auth/v3/tenant_access_token/internal"), 180)
	calls := 0
	externalTransport(f, func(*http.Request, M) (int, M, error) {
		calls++
		return 200, M{"code": 0}, nil
	})
	_, err := f.app.staffExternalAPI(context.Background(), cfg, "GET", "/task/v2/tasks/a", nil)
	if !staffIsAPIDeferred(err) {
		t.Fatalf("SDK erased deferred token error: %v", err)
	}
	eq(t, calls, 0)
}

func TestStaffAPIHTTP200BusinessThrottlesAndWiderScopes(t *testing.T) {
	for _, scenario := range []struct {
		code                        int
		firstMethod, first, blocked string
	}{
		{1254290, "GET", "/bitable/v1/apps/a/tables/t/records/r1", "/bitable/v1/apps/b/tables/u/records/r2"},
		{1254112, "POST", "/bitable/v1/apps/a/tables/t/records", "/bitable/v1/apps/a/tables/t/records/r2"},
		{190005, "POST", "/calendar/v4/calendars/c/events", "/task/v2/tasks/a"},
	} {
		t.Run(jsonText(scenario.code), func(t *testing.T) {
			f := staffFixture(t)
			cfg := readFeishuAppConfig(f.store.db)
			calls := 0
			externalTransport(f, func(*http.Request, M) (int, M, error) {
				calls++
				return 200, M{"code": scenario.code}, nil
			})
			_, err := f.app.staffExternalAPI(context.Background(), cfg, scenario.firstMethod, scenario.first, nil)
			if err == nil || !strings.Contains(err.Error(), "短期限频") {
				t.Fatalf("business throttle was not recognized: %v", err)
			}
			_, err = f.app.staffExternalAPI(context.Background(), cfg, "GET", scenario.blocked, nil)
			if !staffIsAPIDeferred(err) {
				t.Fatalf("documented cooldown scope lost: %v", err)
			}
			eq(t, calls, 1)
			if !staffBudgetAvailable(f.store.db, cfg) {
				t.Fatal("business frequency limit was mistaken for monthly quota exhaustion")
			}
		})
	}
}
