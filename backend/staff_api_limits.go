package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Conservative local pacing, not the provider's published entitlement. All 15
// business operations used here currently allow at least 5 requests/second.
// Slots and server cooldowns share a persisted row, scoped by app/tenant/API.
const staffAPIRequestGap = 250 * time.Millisecond

type staffAPIDeferred struct{ until time.Time }

func (e staffAPIDeferred) Error() string {
	return "飞书接口正在等待限频恢复，将自动重试"
}
func staffIsAPIDeferred(err error) bool {
	var deferred staffAPIDeferred
	return errors.As(err, &deferred)
}

// IDs and query parameters must not split one provider limit into many buckets.
// Only route shapes are persisted; credentials and resource IDs never enter it.
func staffAPIEndpoint(method, path string) string {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(strings.Split(path, "?")[0], "/open-apis"), "/"), "/")
	switch {
	case len(parts) >= 3 && parts[0] == "im" && parts[1] == "v1" && parts[2] == "messages":
		if len(parts) == 4 {
			parts[3] = ":message"
		} else if len(parts) != 3 {
			return method + " other"
		}
	case len(parts) >= 3 && parts[0] == "task" && parts[1] == "v2" && parts[2] == "tasks":
		if len(parts) == 4 {
			parts[3] = ":task"
		} else if len(parts) != 3 {
			return method + " other"
		}
	case len(parts) >= 5 && len(parts) <= 7 && parts[0] == "calendar" && parts[1] == "v4" && parts[2] == "calendars" && parts[4] == "events":
		parts[3] = ":calendar"
		if len(parts) >= 6 {
			parts[5] = ":event"
		}
		if len(parts) == 7 && parts[6] != "attendees" {
			return method + " other"
		}
	case (len(parts) == 7 || len(parts) == 8) && parts[0] == "bitable" && parts[1] == "v1" && parts[2] == "apps" && parts[4] == "tables" && parts[6] == "records":
		parts[3], parts[5] = ":base", ":table"
		if len(parts) == 8 {
			parts[7] = ":record"
		}
	case len(parts) == 4 && parts[0] == "auth" && parts[1] == "v3" && parts[2] == "tenant_access_token" && parts[3] == "internal":
	default:
		return method + " other"
	}
	return method + " /" + strings.Join(parts, "/")
}

func staffAPIGroup(endpoint string) string {
	for _, name := range []string{"im", "task", "calendar", "bitable", "auth"} {
		if strings.Contains(endpoint, " /"+name+"/") {
			return name
		}
	}
	return "other"
}

func staffRemoteRateLimited(status, code int) bool {
	if code == 99991403 {
		return false
	}
	return status == http.StatusTooManyRequests || code == 99991400 || code == 230020 || code == 1254290 || code == 1254112 || code == 190004 || code == 190005 || code == 190010
}

func staffAPIPauseScope(endpoint string, code int) string {
	switch code {
	case 190005: // Calendar's documented application-level throttle.
		return "*"
	case 1254112: // Base-level throttle: conservatively pause all Base operations.
		return "bitable"
	case 190010: // Calendar shared-resource contention.
		return "calendar"
	default:
		return endpoint
	}
}

func (a *App) staffAdmitRequest(ctx context.Context, cfg feishuAppConfig, endpoint string) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := a.staffReserveUsage(cfg, endpoint)
		var deferred staffAPIDeferred
		if !errors.As(err, &deferred) {
			return err
		}
		wait := time.Until(deferred.until)
		// Long provider waits return to the durable queue, never sleeping with
		// a database transaction or business lock held. Small pacing gaps can
		// be awaited so pagination can advance instead of restarting page one.
		if wait > time.Second {
			return err
		}
		timer := time.NewTimer(max(wait, 0))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func staffAPIRetryDelay(header http.Header, now time.Time) int {
	delay, _ := strconv.ParseInt(strings.TrimSpace(header.Get("x-ogw-ratelimit-reset")), 10, 32)
	if retry, err := strconv.ParseInt(strings.TrimSpace(header.Get("Retry-After")), 10, 32); err == nil {
		delay = max(delay, retry)
	} else if at, err := http.ParseTime(header.Get("Retry-After")); err == nil && at.After(now) {
		delay = max(delay, int64(at.Sub(now).Seconds())+1)
	}
	return int(min(max(delay, 0), 1<<31-1))
}

func (a *App) staffPauseAPI(cfg feishuAppConfig, endpoint string, seconds int) {
	until := time.Now().Add(time.Duration(seconds) * time.Second).UnixMilli()
	_, err := a.Store.db.Exec(`INSERT INTO app_staff_api_limits(app_id,tenant,endpoint,until_ms) VALUES(?,?,?,?)
ON CONFLICT(app_id,tenant,endpoint) DO UPDATE SET until_ms=max(until_ms,excluded.until_ms)`, cfg.AppID, cfg.TenantKey, endpoint, until)
	must(err)
}
