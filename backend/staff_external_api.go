package main

import (
	"context"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
)

func (a *App) staffExternalAPI(ctx context.Context, cfg feishuAppConfig, method, path string, body M) (M, error) {
	ctx, trace := staffTraceRequest(ctx, method, "/open-apis"+path)
	client := a.staffHTTPClient(cfg)
	config := &larkcore.Config{BaseUrl: "https://open.feishu.cn", AppId: cfg.AppID, AppSecret: cfg.AppSecret, AppType: larkcore.AppTypeSelfBuilt, EnableTokenCache: true, HttpClient: client, Logger: staffQuietLogger{}}
	larkcore.NewCache(config)
	larkcore.NewSerialization(config)
	resp, err := larkcore.Request(ctx, &larkcore.ApiReq{HttpMethod: method, ApiPath: "/open-apis" + path, Body: body, SupportedAccessTokenTypes: []larkcore.AccessTokenType{larkcore.AccessTokenTypeTenant}}, config)
	return a.staffOutboundResult(cfg, trace, resp, err)
}
