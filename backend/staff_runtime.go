package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
	larkapplication "github.com/larksuite/oapi-sdk-go/v3/service/application/v6"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
)

type staffRuntime struct {
	mu                        sync.Mutex
	status, message, revision string
}
type staffQuietLogger struct{}

func (staffQuietLogger) Debug(context.Context, ...any) {}
func (staffQuietLogger) Info(context.Context, ...any)  {}
func (staffQuietLogger) Warn(context.Context, ...any)  {}
func (staffQuietLogger) Error(context.Context, ...any) {}
func (a *App) staffStatus() M {
	a.Staff.mu.Lock()
	defer a.Staff.mu.Unlock()
	return M{"status": a.Staff.status, "message": a.Staff.message}
}
func (a *App) staffSetStatus(status, message, revision string) {
	a.Staff.mu.Lock()
	a.Staff.status = status
	a.Staff.message = message
	a.Staff.revision = revision
	a.Staff.mu.Unlock()
}

type staffEventWriter interface {
	staffDBReader
	Exec(string, ...any) (sql.Result, error)
}

type staffCaptureTx struct {
	ctx context.Context
	tx  *sql.Tx
}

func (t staffCaptureTx) QueryRow(query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(t.ctx, query, args...)
}
func (t staffCaptureTx) Exec(query string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(t.ctx, query, args...)
}

func staffLimit(tx staffEventWriter, key string, limit int) {
	minute := time.Now().Unix() / 60
	_, err := tx.Exec(`INSERT INTO app_staff_limits(identity,window,count) VALUES(?,?,1) ON CONFLICT(identity) DO UPDATE SET count=CASE WHEN window=excluded.window THEN count+1 ELSE 1 END,window=excluded.window`, key, minute)
	must(err)
	var count int
	must(tx.QueryRow("SELECT count FROM app_staff_limits WHERE identity=?", key).Scan(&count))
	if count > limit {
		fail(429, "操作频繁，请一分钟后重试")
	}
}
func staffReset(tx *sql.Tx) {
	_, resetErr := tx.Exec("UPDATE app_staff_external SET status='cancelled',body=json_set(body,'$.active',json('false')),error='应用或业务恢复，旧联动已停用，请人工核对飞书端历史资源'")
	must(resetErr)
	external := readStaffExternalConfig(tx)
	external.Tasks = false
	external.Calendar = false
	external.Bitable = false
	_, resetErr = tx.Exec("UPDATE app_integration_secrets SET value=? WHERE name='staff_external'", jsonText(external))
	must(resetErr)
	for _, table := range []string{"app_staff_codes", "app_staff_bindings", "app_staff_actions", "app_staff_action_receipts", "app_staff_invites"} {
		_, err := tx.Exec("DELETE FROM " + table)
		must(err)
	}
	_, err := tx.Exec("UPDATE app_staff_jobs SET status='cancelled',error='配置或业务数据恢复，旧消息已失效' WHERE status<>'cancelled'")
	must(err)
	_, err = tx.Exec("UPDATE app_staff_inbox SET status='cancelled',body='{}' WHERE status='pending'")
	must(err)
}

// Only the authenticated official WebSocket dispatcher may call this method.
// No public HTTP route accepts or relays raw Feishu events.
func (a *App) staffCapture(revision, eventID, tenant, open, messageID, kind string, body M) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(appError); ok {
				err = e
			} else {
				err = fmt.Errorf("事件保存失败")
			}
		}
	}()
	// The official callback has a three-second response window. Bound lock,
	// connection-pool and SQL waits; never acknowledge an event not persisted.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	locked := a.Store.writes.TryLock()
	if !locked {
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for !locked {
			select {
			case <-ctx.Done():
				return fmt.Errorf("协作队列繁忙，事件未保存，请稍后重试")
			case <-ticker.C:
				locked = a.Store.writes.TryLock()
			}
		}
	}
	defer a.Store.writes.Unlock()
	rawTx, e := a.Store.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer rawTx.Rollback()
	tx := staffCaptureTx{ctx: ctx, tx: rawTx}
	cfg, current := readFeishuAppConfigSnapshot(tx)
	var settingsRaw string
	must(tx.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&settingsRaw))
	settings := M{}
	must(json.Unmarshal([]byte(settingsRaw), &settings))
	if !yes(settings, "staffCollaborationEnabled") || revision != current || cfg.TenantKey == "" || cfg.TenantKey != tenant || open == "" || eventID == "" {
		fail(403, "应用、企业或连接已失效")
	}
	var exists int
	must(tx.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE id=? OR (kind='message' AND ?='message' AND app_revision=? AND message_id=? AND open_id=?)", eventID, kind, revision, messageID, open).Scan(&exists))
	if exists > 0 {
		return nil
	}
	// Commit throttled requests as rejected records; rolling back the counter
	// would otherwise make failed-code guessing effectively unlimited.
	staffLimit(tx, "event:"+tenant+":"+open, 40)
	if len(jsonText(body)) > 20000 {
		fail(413, "交互内容过长")
	}
	var pending int
	must(tx.QueryRow("SELECT count(*) FROM app_staff_inbox WHERE status='pending'").Scan(&pending))
	if pending >= 2000 {
		fail(429, "协作队列繁忙，请稍后重试")
	}
	_, e = tx.Exec("INSERT INTO app_staff_inbox(id,app_revision,tenant,open_id,message_id,kind,body,created_at) VALUES(?,?,?,?,?,?,?,?)", eventID, revision, tenant, open, messageID, kind, jsonText(body), time.Now().Unix())
	if e != nil {
		return e
	}
	return rawTx.Commit()
}
func (a *App) staffDispatcher(cfg feishuAppConfig, revision string) *dispatcher.EventDispatcher {
	d := dispatcher.NewEventDispatcher("", "")
	d.Config.Logger = staffQuietLogger{}
	d.OnP2CardActionTrigger(func(ctx context.Context, e *callback.CardActionTriggerEvent) (*callback.CardActionTriggerResponse, error) {
		denied := func(message string) (*callback.CardActionTriggerResponse, error) {
			return &callback.CardActionTriggerResponse{Toast: &callback.Toast{Type: "error", Content: message}}, nil
		}
		if e == nil || e.EventV2Base == nil || e.EventV2Base.Header == nil || e.EventV2Base.Header.AppID != cfg.AppID || e.EventV2Base.Header.EventType != "card.action.trigger" || e.Event == nil || e.Event.Operator == nil || e.Event.Context == nil || e.Event.Action == nil {
			return denied("交互来源无效")
		}
		if t := e.Event.Operator.TenantKey; t != nil && *t != cfg.TenantKey {
			return denied("企业不匹配")
		}
		body := M{"token": e.Event.Action.Value["staff_action"], "form": e.Event.Action.FormValue}
		if err := a.staffCapture(revision, e.EventV2Base.Header.EventID, e.EventV2Base.Header.TenantKey, e.Event.Operator.OpenID, e.Event.Context.OpenMessageID, "action", body); err != nil {
			return denied("请求未保存，请检查绑定或稍后重试")
		}
		return &callback.CardActionTriggerResponse{Toast: &callback.Toast{Type: "info", Content: "请求已接收，处理结果将更新卡片；请勿重复提交"}}, nil
	})
	d.OnP2MessageReceiveV1(func(ctx context.Context, e *larkim.P2MessageReceiveV1) error {
		if e == nil || e.EventV2Base == nil || e.EventV2Base.Header == nil || e.EventV2Base.Header.AppID != cfg.AppID || e.Event == nil || e.Event.Sender == nil || e.Event.Sender.SenderId == nil || e.Event.Message == nil {
			return nil
		}
		m := e.Event.Message
		if e.Event.Sender.SenderType == nil || *e.Event.Sender.SenderType != "user" {
			return nil
		}
		if e.Event.Sender.TenantKey != nil && *e.Event.Sender.TenantKey != cfg.TenantKey {
			return nil
		}
		if m.ChatType == nil || *m.ChatType != "p2p" || m.MessageType == nil || *m.MessageType != "text" || m.Content == nil || m.MessageId == nil || e.Event.Sender.SenderId.OpenId == nil {
			return nil
		}
		var content M
		if json.Unmarshal([]byte(*m.Content), &content) != nil {
			return nil
		}
		return a.staffCapture(revision, e.EventV2Base.Header.EventID, e.EventV2Base.Header.TenantKey, *e.Event.Sender.SenderId.OpenId, *m.MessageId, "message", M{"text": textField(content, "text", 500)})
	})
	d.OnP2BotMenuV6(func(ctx context.Context, e *larkapplication.P2BotMenuV6) error {
		if e == nil || e.EventV2Base == nil || e.EventV2Base.Header == nil || e.EventV2Base.Header.AppID != cfg.AppID || e.EventV2Base.Header.TenantKey != cfg.TenantKey || e.Event == nil || e.Event.EventKey == nil || e.Event.Operator == nil || e.Event.Operator.OperatorId == nil || e.Event.Operator.OperatorId.OpenId == nil {
			return nil
		}
		command := staffBotMenuCommands[*e.Event.EventKey]
		if command == "" {
			return nil
		}
		// Use the same persisted, deduplicated path as an authenticated text
		// command. Menu keys never carry arbitrary business actions or identity.
		return a.staffCapture(revision, e.EventV2Base.Header.EventID, e.EventV2Base.Header.TenantKey, *e.Event.Operator.OperatorId.OpenId, "menu:"+e.EventV2Base.Header.EventID, "message", M{"text": command})
	})
	return d
}

var staffBotMenuCommands = map[string]string{
	"lf_today": "今日安排", "lf_tasks": "我的任务", "lf_pending": "我的待确认",
	"lf_schedule": "查档期", "lf_new_booking": "新建预约", "lf_approvals": "待审批",
	"lf_sync_tasks": "同步任务", "lf_menu": "菜单", "lf_manage": "管理预约",
}

func staffIM(cfg feishuAppConfig, client *http.Client) *larkim.V1 {
	config := &larkcore.Config{BaseUrl: "https://open.feishu.cn", AppId: cfg.AppID, AppSecret: cfg.AppSecret, AppType: larkcore.AppTypeSelfBuilt, EnableTokenCache: true, HttpClient: client, Logger: staffQuietLogger{}}
	larkcore.NewCache(config)
	larkcore.NewSerialization(config)
	return larkim.New(config)
}
func (a *App) runStaff(ctx context.Context) {
	var cancel context.CancelFunc
	var done chan struct{}
	current := ""
	var next time.Time
	failures := 0
	stop := func() {
		if cancel != nil {
			cancel()
			if done != nil {
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
			}
			cancel = nil
			done = nil
		}
	}
	defer stop()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		func() {
			defer func() {
				if recover() != nil {
					a.staffSetStatus("error", "协作后台暂时不可用，请检查配置和数据库", current)
				}
			}()
			// Lightweight settings read; no full booking/attachment snapshot per tick.
			var raw string
			if a.Store.db.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&raw) != nil {
				return
			}
			settings := M{}
			if json.Unmarshal([]byte(raw), &settings) != nil {
				return
			}
			cfg, rev := readFeishuAppConfigSnapshot(a.Store.db)
			enabled := yes(settings, "staffCollaborationEnabled") && cfg.AppID != "" && cfg.AppSecret != "" && cfg.TenantKey != ""
			if !enabled {
				stop()
				current = ""
				a.staffSetStatus("disabled", "正式协作未启用", rev)
				return
			}
			if current != rev {
				stop()
				current = rev
				failures = 0
				next = time.Time{}
			}
			if done != nil {
				select {
				case <-done:
					cancel = nil
					done = nil
					failures++
					delay := time.Duration(1<<min(failures, 6))*time.Second + time.Duration(rand.IntN(1000))*time.Millisecond
					next = time.Now().Add(delay)
					a.staffSetStatus("reconnecting", "连接断开，稍后自动重连", rev)
				default:
				}
			}
			if done == nil && !time.Now().Before(next) {
				sessionCtx, c := context.WithCancel(ctx)
				cancel = c
				done = make(chan struct{})
				finished := done
				a.staffSetStatus("connecting", "正在建立正式协作长连接", rev)
				client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				ws := larkws.NewClient(cfg.AppID, cfg.AppSecret, larkws.WithLogger(staffQuietLogger{}), larkws.WithHttpClient(client), larkws.WithAutoReconnect(false), larkws.WithEventHandler(a.staffDispatcher(cfg, rev)), larkws.WithOnReady(func() { a.staffSetStatus("connected", "正式协作已连接", rev) }))
				go func() {
					defer close(finished)
					defer client.CloseIdleConnections()
					go func() {
						<-sessionCtx.Done()
						shutdown, c := context.WithTimeout(context.Background(), 3*time.Second)
						defer c()
						_ = ws.CloseAndWait(shutdown)
					}()
					_ = ws.Start(sessionCtx)
					c()
				}()
			}
			a.staffProcessInbox()
			a.staffDeliver(ctx, cfg, rev)
		}()
	}
}

func (a *App) staffProcessInbox() {
	var id, revision, tenant, open, messageID, kind, raw string
	err := a.Store.db.QueryRow("SELECT id,app_revision,tenant,open_id,message_id,kind,body FROM app_staff_inbox WHERE status='pending' ORDER BY created_at,id LIMIT 1").Scan(&id, &revision, &tenant, &open, &messageID, &kind, &raw)
	if err == sql.ErrNoRows {
		return
	}
	if err != nil {
		return
	}
	// Empty revision is permitted only for server-owned background work; the
	// current snapshot and permissions are still read under the write lock.
	err = a.applyStaffEvent(staffInboxEvent{id: id, revision: revision, tenant: tenant, open: open, messageID: messageID, kind: kind, raw: raw})
	if err != nil {
		// Failure must not roll back throttling/deduplication or leave the user
		// waiting indefinitely; never forward raw SDK/database errors.
		message := "处理失败，请回网页核对后重试"
		if e, ok := err.(appError); ok {
			message = e.Message
		}
		_, _ = a.Store.db.Exec("UPDATE app_staff_inbox SET status='failed',error=?,body='{}' WHERE id=?", message, id)
		a.staffErrorReply(revision, tenant, open, id, message)
	}
}

func (a *App) staffDeliver(ctx context.Context, cfg feishuAppConfig, rev string) {
	delivery, err := a.staffClaimDelivery(rev)
	if err != nil || delivery == nil {
		return
	}
	cfg = delivery.config
	id, raw, messageID, open := delivery.id, delivery.body, delivery.messageID, delivery.openID

	card := M{}
	if json.Unmarshal([]byte(raw), &card) != nil {
		a.staffFinishDelivery(delivery, "", fmt.Errorf("卡片内容格式无效"))
		return
	}
	delete(card, "_signature")
	payload := jsonText(card)
	// A synchronous worker allows at most one network call per tick. The SDK
	// retries no business operation; timeout can still lead to duplicate sends.
	callCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := a.staffHTTPClient(cfg)
	defer client.CloseIdleConnections()
	im := staffIM(cfg, client)
	method, path := http.MethodPatch, "/open-apis/im/v1/messages/"+messageID
	if messageID == "" {
		method, path = http.MethodPost, "/open-apis/im/v1/messages"
	}
	callCtx, trace := staffTraceRequest(callCtx, method, path)
	var response *larkcore.ApiResp
	var callErr error
	if messageID == "" {
		result, err := im.Message.Create(callCtx, larkim.NewCreateMessageReqBuilder().ReceiveIdType("open_id").Body(larkim.NewCreateMessageReqBodyBuilder().ReceiveId(open).MsgType("interactive").Content(payload).Uuid(id).Build()).Build())
		callErr = err
		if result != nil {
			response = result.ApiResp
		}
	} else {
		result, err := im.Message.Patch(callCtx, larkim.NewPatchMessageReqBuilder().MessageId(messageID).Body(larkim.NewPatchMessageReqBodyBuilder().Content(payload).Build()).Build())
		callErr = err
		if result != nil {
			response = result.ApiResp
		}
	}
	data, failure := a.staffOutboundResult(cfg, trace, response, callErr)
	newID := messageID
	if failure == nil && messageID == "" {
		newID = strings.TrimSpace(s(data, "message_id"))
		if newID == "" {
			failure = fmt.Errorf("飞书未返回消息编号")
		}
	}
	a.staffFinishDelivery(delivery, newID, failure)
}

func (a *App) staffErrorReply(rev, tenant, open, eventID, message string) {
	defer func() { _ = recover() }()
	a.Store.writes.Lock()
	defer a.Store.writes.Unlock()
	tx, e := a.Store.db.Begin()
	if e != nil {
		return
	}
	defer tx.Rollback()
	cfg, current := readFeishuAppConfigSnapshot(tx)
	if rev != current || tenant != cfg.TenantKey {
		return
	}
	st, e := readState(tx)
	if e != nil {
		return
	}
	var bound int
	must(tx.QueryRow("SELECT count(*) FROM app_staff_bindings WHERE app_id=? AND tenant=? AND open_id=?", cfg.AppID, tenant, open).Scan(&bound))
	if bound == 0 {
		// Only verified incoming single-chat users receive this non-sensitive
		// guidance. No person/booking lookup is exposed to unbound identities.
		card := staffCard("尚未完成绑定", "无需系统账号：请联系管理员在“人员绑定与邀请”生成专属邀请，按邀请消息在当前机器人单聊发送，等待管理员核准。\n已有系统账号：也可登录拍摄档期，在账号菜单 → 工作人员协作中心生成本人绑定码，再发送“绑定 空格 绑定码”。\n邀请与绑定码十分钟有效，请勿转发。")
		_, e = tx.Exec("INSERT OR IGNORE INTO app_staff_jobs(id,logical_key,member_id,generation,app_revision,body,updated_at) VALUES(?,?,?,?,?,?,?)", randomID(16), "guest:"+rev+":"+eventID, "guest:"+open, tenant, rev, jsonText(card), time.Now().Unix())
		must(e)
	} else {
		u, _ := staffBoundUser(st, tx, cfg.AppID, tenant, open)
		a.staffQueue(tx, cfg, rev, u, "error:"+eventID, "error:"+eventID, staffCard("操作未完成", message), nil)
	}
	_ = tx.Commit()
}

func (a *App) staffText(st *State, tx *sql.Tx, cfg feishuAppConfig, rev, tenant, open, text, eventID string) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "绑定 ") {
		code := strings.TrimSpace(strings.TrimPrefix(text, "绑定 "))
		if a.staffClaimInvite(st, tx, cfg, rev, tenant, open, code, eventID) {
			return
		}
		u := staffBindAccount(*st, tx, cfg, tenant, open, code)
		id := memberID(u)
		staffAudit(st, u, "绑定飞书", id, "")
		a.staffMenu(tx, cfg, rev, u, eventID)
		a.staffSync(st, State{}, tx)
		return
	}
	u, _ := staffBoundUser(*st, tx, cfg.AppID, tenant, open)
	switch text {
	case "今日安排", "我的今日安排":
		a.staffQueryCard(st, tx, cfg, rev, u, "today", M{}, eventID)
	case "我的任务":
		a.staffQueryCard(st, tx, cfg, rev, u, "work", M{}, eventID)
	case "同步任务":
		staffRequestExternalCheck(tx, u)
		a.staffQueue(tx, cfg, rev, u, "manual-task-check:"+eventID, eventID, staffCard("已安排核对飞书任务", "将按预算和队列核对本人前后七天内最多50项关联任务。默认每小时自动对账；也可通过任务卡片直接回填岗位完成。"), nil)
	case "我的待确认":
		a.staffQueryCard(st, tx, cfg, rev, u, "pending", M{}, eventID)
	case "查档期":
		a.staffQueryForm(st, tx, cfg, rev, u, eventID)
	case "新建预约":
		a.staffCreateForm(st, tx, cfg, rev, u, eventID, nil)
	case "待审批":
		a.staffRequestList(st, tx, cfg, rev, u, eventID)
	case "管理预约":
		a.staffCommand(st, tx, cfg, rev, u, M{"action": "manage-list"}, M{}, eventID)
	default:
		a.staffMenu(tx, cfg, rev, u, eventID)
	}
}
