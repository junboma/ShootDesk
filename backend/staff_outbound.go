package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
)

// Owns shared outbound knowledge for the SDK card and REST projection adapters.
// Queue settlement and ambiguous-create recovery remain with each adapter.
type staffBudgetTransport struct {
	app  *App
	cfg  feishuAppConfig
	next http.RoundTripper
}
type staffRequestTraceKey struct{}
type staffRequestTrace struct {
	path, method string
	attempted    atomic.Bool
}

var errStaffBudget = errors.New("本系统飞书月度预算已用完，请核对企业官方余额后调整预算")
var errStaffRemoteQuota = errors.New("飞书已返回月额度耗尽，已暂停至下月；如已升级套餐请由管理员恢复")

func staffBudgetAvailable(db staffDBReader, cfg feishuAppConfig) bool {
	var until int64
	must(db.QueryRow("SELECT coalesce((SELECT until_at FROM app_staff_api_pause WHERE app_id=? AND tenant=?),0)", cfg.AppID, cfg.TenantKey).Scan(&until))
	if until > time.Now().Unix() {
		return false
	}
	options := readStaffExternalConfig(db)
	if options.MonthlyBudget <= 0 {
		return true
	}
	var used int
	must(db.QueryRow("SELECT coalesce((SELECT used FROM app_staff_usage WHERE month=? AND app_id=? AND tenant=?),0)", staffMonth(), cfg.AppID, cfg.TenantKey).Scan(&used))
	return used < options.MonthlyBudget
}
func (a *App) staffPauseRemoteQuota(cfg feishuAppConfig) {
	local := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	next := time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, local.Location()).Unix()
	_, _ = a.Store.db.Exec("INSERT INTO app_staff_api_pause(app_id,tenant,until_at) VALUES(?,?,?) ON CONFLICT(app_id,tenant) DO UPDATE SET until_at=excluded.until_at", cfg.AppID, cfg.TenantKey, next)
}

func (a *App) staffReserveUsage(cfg feishuAppConfig, endpoint string) (err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("无法核对飞书调用预算")
		}
	}()
	a.Store.writes.Lock()
	defer a.Store.writes.Unlock()
	tx, err := a.Store.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE studio_meta SET revision=revision WHERE id=1"); err != nil {
		return err
	}
	settings := readStaffExternalConfig(tx)
	var paused int64
	if err = tx.QueryRow("SELECT coalesce((SELECT until_at FROM app_staff_api_pause WHERE app_id=? AND tenant=?),0)", cfg.AppID, cfg.TenantKey).Scan(&paused); err != nil {
		return err
	}
	if paused > time.Now().Unix() {
		return errStaffRemoteQuota
	}
	var used int
	if err = tx.QueryRow("SELECT coalesce((SELECT used FROM app_staff_usage WHERE month=? AND app_id=? AND tenant=?),0)", staffMonth(), cfg.AppID, cfg.TenantKey).Scan(&used); err != nil {
		return err
	}
	if settings.MonthlyBudget > 0 && used >= settings.MonthlyBudget {
		return errStaffBudget
	}
	var until int64
	if err = tx.QueryRow("SELECT coalesce(max(until_ms),0) FROM app_staff_api_limits WHERE app_id=? AND tenant=? AND endpoint IN (?,?,?)", cfg.AppID, cfg.TenantKey, endpoint, staffAPIGroup(endpoint), "*").Scan(&until); err != nil {
		return err
	}
	if until > time.Now().UnixMilli() {
		return staffAPIDeferred{until: time.UnixMilli(until)}
	}
	if _, err = tx.Exec("INSERT INTO app_staff_usage(month,app_id,tenant,used) VALUES(?,?,?,1) ON CONFLICT(month,app_id,tenant) DO UPDATE SET used=used+1", staffMonth(), cfg.AppID, cfg.TenantKey); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO app_staff_api_limits(app_id,tenant,endpoint,until_ms) VALUES(?,?,?,?)
ON CONFLICT(app_id,tenant,endpoint) DO UPDATE SET until_ms=excluded.until_ms`, cfg.AppID, cfg.TenantKey, endpoint, time.Now().Add(staffAPIRequestGap).UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}
func (t staffBudgetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "open.feishu.cn" {
		return nil, fmt.Errorf("飞书请求地址不受支持")
	}
	if err := t.app.staffAdmitRequest(req.Context(), t.cfg, staffAPIEndpoint(req.Method, req.URL.Path)); err != nil {
		return nil, err
	}
	if trace, ok := req.Context().Value(staffRequestTraceKey{}).(*staffRequestTrace); ok && req.URL.Path == trace.path && req.Method == trace.method {
		trace.attempted.Store(true)
	}
	response, err := t.next.RoundTrip(req)
	// Observe HTTP-level throttling here as well: token requests handled
	// internally by the SDK do not reach staffOutboundResult with an ApiResp.
	if response != nil && response.StatusCode == http.StatusTooManyRequests {
		delay := staffAPIRetryDelay(response.Header, time.Now())
		if delay == 0 {
			delay = 60
		}
		t.app.staffPauseAPI(t.cfg, staffAPIEndpoint(req.Method, req.URL.Path), delay)
	}
	return response, err
}
func (a *App) staffHTTPClient(cfg feishuAppConfig) *http.Client {
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if a.StaffHTTP != nil {
		*client = *a.StaffHTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	client.Transport = staffBudgetTransport{a, cfg, next}
	return client
}

type staffOutboundError struct {
	code, status int
	delay        int
	uncertain    bool
}

func (e staffOutboundError) Error() string {
	if staffRemoteRateLimited(e.status, e.code) {
		return "飞书接口触发短期限频，系统将按恢复时间排队重试"
	}
	return fmt.Sprintf("飞书接口失败（HTTP %d，业务码 %d）；请核对权限、资源授权和额度", e.status, e.code)
}

func staffTraceRequest(ctx context.Context, method, path string) (context.Context, *staffRequestTrace) {
	trace := &staffRequestTrace{path: strings.Split(path, "?")[0], method: method}
	return context.WithValue(ctx, staffRequestTraceKey{}, trace), trace
}

// An HTTP success is insufficient: both adapters must receive valid JSON and
// an explicit business code. Never expose remote response bodies or secrets.
func (a *App) staffOutboundResult(cfg feishuAppConfig, trace *staffRequestTrace, resp *larkcore.ApiResp, err error) (M, error) {
	attemptedCreate := trace.method == http.MethodPost && trace.attempted.Load()
	if err != nil {
		if errors.Is(err, errStaffBudget) || errors.Is(err, errStaffRemoteQuota) || staffIsAPIDeferred(err) {
			return nil, err
		}
		return nil, staffOutboundError{uncertain: attemptedCreate}
	}
	if resp == nil {
		return nil, staffOutboundError{uncertain: attemptedCreate}
	}
	var data struct {
		Code *int `json:"code"`
		Data M    `json:"data"`
	}
	decodeErr := json.Unmarshal(resp.RawBody, &data)
	code := 0
	if data.Code != nil {
		code = *data.Code
	}
	delay := staffAPIRetryDelay(resp.Header, time.Now())
	if staffRemoteRateLimited(resp.StatusCode, code) {
		if delay == 0 {
			delay = 60 // Conservative fallback when no recovery time is provided.
		}
		a.staffPauseAPI(cfg, staffAPIPauseScope(staffAPIEndpoint(trace.method, trace.path), code), delay)
	}
	if decodeErr != nil || data.Code == nil {
		return nil, staffOutboundError{status: resp.StatusCode, delay: delay, uncertain: attemptedCreate && resp.StatusCode != http.StatusTooManyRequests}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || *data.Code != 0 {
		if *data.Code == 99991403 {
			a.staffPauseRemoteQuota(cfg)
		}
		return nil, staffOutboundError{code: *data.Code, status: resp.StatusCode, delay: delay, uncertain: resp.StatusCode >= 500 && attemptedCreate}
	}
	return data.Data, nil
}

// Shared waiting rules; each queue still decides whether to retry, stop for
// manual verification, or reconcile a deduplicated card create with PATCH.
func staffOutboundRetry(failure error, attempts, backoffLimit int) (string, int64) {
	now := time.Now()
	next := now.Add(time.Duration(1<<min(attempts+1, backoffLimit)) * time.Second).Unix()
	message := failure.Error()
	var deferred staffAPIDeferred
	if errors.As(failure, &deferred) {
		return message, deferred.until.Unix() + 1
	}
	var remote staffOutboundError
	if errors.As(failure, &remote) {
		if remote.delay > 0 {
			next = now.Add(time.Duration(remote.delay) * time.Second).Unix()
		}
		if remote.code == 99991403 {
			message = "飞书企业月度API额度不足，已暂停至下月；请核对官方后台"
		}
	}
	if errors.Is(failure, errStaffBudget) || errors.Is(failure, errStaffRemoteQuota) {
		next = now.Add(time.Hour).Unix()
	}
	return message, next
}
