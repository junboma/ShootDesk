package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
)

func main() {
	if err := runWithInput(os.Args[1:], os.Getenv, os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, getenv func(string) string, out io.Writer) error {
	return runWithInput(args, getenv, out, nil)
}

func runWithInput(args []string, getenv func(string) string, out io.Writer, input io.Reader) (runErr error) {
	flags := flag.NewFlagSet("feishu-probe", flag.ContinueOnError)
	flags.SetOutput(out)
	connect := flags.Bool("connect", false, "建立飞书出站长连接；默认只输出离线测试卡片")
	send := flags.Bool("send-test", false, "向 FEISHU_TEST_OPEN_ID 发送一张测试卡片，必须同时指定 --connect")
	timeout := flags.Duration("timeout", 5*time.Minute, "测试时长：10s 至 15m")
	managed := flags.Bool("managed", false, "由应用通过标准输入提供配置并接收结构化测试状态")
	hold := flags.Bool("hold", false, "连接测试保持至时限，不自动发送消息")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("不接受位置参数；凭据只能通过环境变量提供")
	}
	if *send && !*connect {
		return errors.New("--send-test 必须与 --connect 同时使用")
	}
	if (*managed || *hold) && !*connect {
		return errors.New("托管或保持连接模式必须同时指定 --connect")
	}
	var outputMu sync.Mutex
	emit := func(status, message string) {
		outputMu.Lock()
		defer outputMu.Unlock()
		if *managed {
			_ = json.NewEncoder(out).Encode(map[string]string{"status": status, "message": message})
		} else {
			fmt.Fprintln(out, message)
		}
	}
	defer func() {
		if *managed && runErr != nil {
			emit("failed", runErr.Error())
		}
	}()
	if !*connect {
		p, err := newProbe("offline-app", "offline-tenant", "offline-user")
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(p.card(false))
	}
	var appID, secret, tenant, openID string
	if *managed {
		if input == nil {
			return errors.New("缺少应用提供的测试配置")
		}
		var cfg struct {
			AppID      string `json:"appId"`
			AppSecret  string `json:"appSecret"`
			TenantKey  string `json:"tenantKey"`
			TestOpenID string `json:"testOpenId"`
		}
		decoder := json.NewDecoder(io.LimitReader(input, 8192))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&cfg) != nil {
			return errors.New("应用提供的测试配置格式无效")
		}
		appID, secret, tenant, openID = cfg.AppID, cfg.AppSecret, cfg.TenantKey, cfg.TestOpenID
	} else {
		appID, secret = getenv("FEISHU_APP_ID"), getenv("FEISHU_APP_SECRET")
		tenant, openID = getenv("FEISHU_TENANT_KEY"), getenv("FEISHU_TEST_OPEN_ID")
	}
	if err := validConfig(appID, secret, tenant, openID, *timeout, *send); err != nil {
		return err
	}
	p, err := newProbe(appID, tenant, openID)
	if err != nil {
		return err
	}
	p.onReject = func(message string) { emit("rejected", message) }
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, *timeout)
	defer cancel()
	if *managed {
		// Parent keeps stdin open for the session. EOF also stops the helper if
		// the NAS service crashes or is killed before normal shutdown.
		go func() { _, _ = io.Copy(io.Discard, input); cancel() }()
	}
	// No redirects: credentials should never follow a redirect to another host.
	httpClient := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer httpClient.CloseIdleConnections()
	ready := make(chan struct{}, 1)
	var once sync.Once
	client := larkws.NewClient(appID, secret, larkws.WithEventHandler(p.dispatcher()),
		larkws.WithLogger(quietLogger{}), larkws.WithHttpClient(httpClient), larkws.WithAutoReconnect(false),
		larkws.WithOnReady(func() { once.Do(func() { ready <- struct{}{} }) }))
	finished := make(chan error, 1)
	go func() { finished <- client.Start(ctx) }()
	defer func() {
		cancel()
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		client.CloseAndWait(closeCtx)
	}()
	emit("connecting", "正在验证飞书出站长连接；不读取 Lumotion Flow 数据，不开放监听端口。")
	select {
	case <-ready:
		emit("connected", "长连接已建立；这不代表卡片投递、回调和业务验证已通过。")
	case <-finished:
		return errors.New("长连接未建立，请检查应用凭据、长连接接收设置和出站网络")
	case <-ctx.Done():
		return errors.New("连接测试超时或已停止，未完成卡片验证")
	}
	if !*send {
		emit("connected", "长连接已建立，未发送消息；请在飞书后台保存长连接接收设置。")
		if *hold {
			select {
			case <-ctx.Done():
				emit("expired", "连接测试已到期或已停止；可重新发起测试。")
			case <-finished:
				return errors.New("连接测试中途断开，请检查出站网络和接收设置")
			}
		}
		return nil
	}
	emit("sending", "正在向指定测试人员发送一张测试卡片。")
	if err := sendTest(ctx, imClient(appID, secret, httpClient), p); err != nil {
		return err
	}
	emit("sent", "测试卡片已由飞书接口接收；请测试人员在飞书点击“验证测试连接”。")
	select {
	case <-p.verified:
		emit("verified", "已收到指定应用、企业、测试人员及本次消息的匹配回调。请核对卡片是否更新。")
		// Let the SDK return the toast/card update before closing the socket.
		// Stay connected until timeout or operator stop so mobile/desktop replay
		// and repeated clicks can also be checked during this bounded session.
		select {
		case <-ctx.Done():
			emit("expired", "回调验证已通过，测试连接已到期或已停止；请另行核对飞书卡片显示。")
		case <-finished:
			return errors.New("回调已收到，但连接随后断开；请记录断线情况后重新测试")
		}
		return nil
	case <-finished:
		return errors.New("连接已断开，尚未收到匹配回调；测试未通过")
	case <-ctx.Done():
		return errors.New("测试超时或已停止，尚未收到匹配回调；测试未通过")
	}
}
