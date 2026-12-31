package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// This tool deliberately has no dependency on Lumotion Flow's store or business
// handlers. A successful probe is not an account binding or a booking action.
type probe struct {
	mu                           sync.Mutex
	appID, tenant, openID, nonce string
	messageID                    string
	accepted                     bool
	verified                     chan struct{}
	onReject                     func(string)
}

func newProbe(appID, tenant, openID string) (*probe, error) {
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, errors.New("无法生成本次测试标识")
	}
	return &probe{appID: appID, tenant: tenant, openID: openID, nonce: hex.EncodeToString(random[:]), verified: make(chan struct{})}, nil
}

func (p *probe) card(done bool) map[string]any {
	content := "仅验证飞书长连接和操作人识别，不读取或更改预约，不建立人员绑定。"
	elements := []any{map[string]any{"tag": "div", "text": map[string]any{"tag": "plain_text", "content": content}}}
	if done {
		elements = append(elements, map[string]any{"tag": "div", "text": map[string]any{"tag": "plain_text", "content": "已收到测试人员的操作；请另行核对客户端是否完成卡片更新。"}})
	} else {
		elements = append(elements, map[string]any{"tag": "action", "actions": []any{map[string]any{
			"tag": "button", "type": "primary", "text": map[string]any{"tag": "plain_text", "content": "验证测试连接"},
			"value": map[string]any{"lumotionflow_probe": p.nonce},
		}}})
	}
	return map[string]any{"config": map[string]any{"wide_screen_mode": true}, "header": map[string]any{"template": "blue", "title": map[string]any{"tag": "plain_text", "content": "Lumotion Flow · M0 接入测试"}}, "elements": elements}
}

func (p *probe) dispatcher() *dispatcher.EventDispatcher {
	d := dispatcher.NewEventDispatcher("", "")
	// Credentials and raw event data must never reach console logs. This
	// dispatcher is used only inside the authenticated SDK WebSocket client;
	// it must NOT be mounted as an unauthenticated HTTP webhook.
	d.Config.Logger = quietLogger{}
	return d.OnP2CardActionTrigger(p.handle)
}

func (p *probe) handle(_ context.Context, e *callback.CardActionTriggerEvent) (*callback.CardActionTriggerResponse, error) {
	deny := func(message string) (*callback.CardActionTriggerResponse, error) {
		if p.onReject != nil {
			p.onReject(message)
		}
		return &callback.CardActionTriggerResponse{Toast: &callback.Toast{Type: "error", Content: message}}, nil
	}
	if e == nil || e.EventV2Base == nil || e.EventV2Base.Header == nil {
		return deny("回调结构不完整（F01）：缺少事件头，请检查卡片回调协议")
	}
	header := e.EventV2Base.Header
	if header.EventID == "" || header.EventType != "card.action.trigger" {
		return deny("回调事件不匹配（F02）：事件标识缺失或类型错误，请核对 card.action.trigger")
	}
	if header.AppID != p.appID {
		return deny("应用不匹配（F03）：请确认只有当前 NAS 测试使用此应用，停止其他测试后重新发卡")
	}
	if header.TenantKey != p.tenant {
		return deny("企业标识不匹配（F04）：请核对 tenant_key，不要填写 App ID 或企业名称")
	}
	if e.Event == nil || e.Event.Operator == nil || e.Event.Action == nil || e.Event.Context == nil {
		return deny("回调结构不完整（F05）：缺少操作人、操作或消息上下文")
	}
	if e.Event.Operator.OpenID != p.openID {
		return deny("测试人员不匹配（F06）：请用接收卡片的同一账号点击，并核对本应用的 open_id")
	}
	if e.Event.Action.Tag != "button" {
		return deny("卡片操作不匹配（F07）：请点击本次测试卡片的验证按钮")
	}
	if tenant := e.Event.Operator.TenantKey; tenant != nil && *tenant != p.tenant {
		return deny("操作人企业不匹配（F08）：请使用配置企业中的测试账号")
	}
	nonce, ok := e.Event.Action.Value["lumotionflow_probe"].(string)
	if !ok || nonce != p.nonce {
		return deny("测试卡片已失效（F09）：请点击最近一次测试发送的卡片，勿点击旧消息")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.messageID == "" {
		return deny("消息关联尚未就绪（F10）：请稍候再点击本次卡片")
	}
	if e.Event.Context.OpenMessageID != p.messageID {
		return deny("消息不匹配（F11）：请停止测试、重新发卡，并点击最新消息")
	}
	content := "测试操作已接收；未改变任何业务数据"
	if p.accepted {
		content = "本次测试已处理；未重复执行"
	} else {
		p.accepted = true
		close(p.verified)
	}
	return &callback.CardActionTriggerResponse{Toast: &callback.Toast{Type: "success", Content: content}, Card: &callback.Card{Type: "raw", Data: p.card(true)}}, nil
}

func (p *probe) recordMessage(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messageID = id
}

// Only initialize the official IM client. Importing the root SDK would pull
// every unrelated generated service into this small diagnostic binary.
func imClient(appID, secret string, client *http.Client) *larkim.V1 {
	config := &larkcore.Config{BaseUrl: "https://open.feishu.cn", AppId: appID, AppSecret: secret,
		AppType: larkcore.AppTypeSelfBuilt, EnableTokenCache: true, HttpClient: client, Logger: quietLogger{}}
	larkcore.NewCache(config)
	larkcore.NewSerialization(config)
	return larkim.New(config)
}

func sendTest(ctx context.Context, im *larkim.V1, p *probe) error {
	card, err := json.Marshal(p.card(false))
	if err != nil {
		return errors.New("无法生成测试卡片")
	}
	req := larkim.NewCreateMessageReqBuilder().ReceiveIdType("open_id").Body(
		larkim.NewCreateMessageReqBodyBuilder().ReceiveId(p.openID).MsgType("interactive").Content(string(card)).Uuid(p.nonce).Build()).Build()
	response, err := im.Message.Create(ctx, req)
	if err != nil {
		// Do not wrap SDK errors: they can include response bodies or URLs.
		return errors.New("测试卡片请求失败，请检查出站网络和应用配置；工具未额外重发")
	}
	if response == nil || response.ApiResp == nil || response.StatusCode != http.StatusOK {
		return errors.New("飞书未返回成功的 HTTP 响应；工具未额外重发")
	}
	if !response.Success() {
		return fmt.Errorf("飞书拒绝测试卡片，业务 code=%d；请按官方错误码检查权限、发布和可用范围", response.Code)
	}
	if response.Data == nil || response.Data.MessageId == nil || strings.TrimSpace(*response.Data.MessageId) == "" {
		return errors.New("飞书响应缺少消息标识，不能判定卡片测试成功")
	}
	p.recordMessage(*response.Data.MessageId)
	return nil
}

func validConfig(appID, secret, tenant, openID string, timeout time.Duration, sending bool) error {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(secret) == "" {
		return errors.New("缺少 FEISHU_APP_ID 或 FEISHU_APP_SECRET；不要把密钥填入命令行或聊天")
	}
	if sending && (strings.TrimSpace(tenant) == "" || strings.TrimSpace(openID) == "") {
		return errors.New("发送测试卡片需要 FEISHU_TENANT_KEY 和 FEISHU_TEST_OPEN_ID")
	}
	if timeout < 10*time.Second || timeout > 15*time.Minute {
		return errors.New("测试时长必须在 10 秒至 15 分钟之间")
	}
	return nil
}

type quietLogger struct{}

func (quietLogger) Debug(context.Context, ...any) {}
func (quietLogger) Info(context.Context, ...any)  {}
func (quietLogger) Warn(context.Context, ...any)  {}
func (quietLogger) Error(context.Context, ...any) {}
