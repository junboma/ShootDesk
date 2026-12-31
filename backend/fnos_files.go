package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// fnCall keeps the NAS token on the server and fails closed if the gateway is unavailable.
func (a *App) fnCall(method string, data M) any {
	if a.FileAPI != nil {
		return a.FileAPI(method, data)
	}
	token := os.Getenv("TRIM_API_TOKEN")
	if token == "" {
		log.Printf("[fnos-api] method=%s token_present=false", method)
		fail(503, "当前应用进程未收到飞牛 API 凭据，请从应用中心停止后重新启动；目录授权需要 fnOS 1.2.0401 及以上")
	}
	client := a.FileHTTP
	if client == nil {
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/trim_open_gateway_apiscope.socket")
		}}
		defer transport.CloseIdleConnections()
		client = &http.Client{Transport: transport, Timeout: 10 * time.Second}
	}
	req, e := http.NewRequest("POST", "http://localhost/api/v1/trimapp", bytes.NewBufferString(jsonText(M{"reqId": randomID(8), "req": method, "appName": "lumotionflow", "data": data})))
	must(e)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, e := client.Do(req)
	if e != nil {
		fail(503, "飞牛文件授权服务不可用，请检查系统版本及授权")
	}
	defer res.Body.Close()
	var out M
	decoded := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&out) == nil
	apiCode := int64(-1)
	if code, ok := out["code"].(float64); ok && code >= 0 && code <= 2147483647 && code == float64(int64(code)) {
		apiCode = int64(code)
	}
	if res.StatusCode != 200 || !decoded || apiCode != 0 {
		log.Printf("[fnos-api] method=%s http=%d code=%d", method, res.StatusCode, apiCode)
	}
	if res.StatusCode == http.StatusUnauthorized || apiCode == 200004 {
		fail(503, fmt.Sprintf("飞牛应用认证失效（HTTP %d，code %d），请在应用中心先停止、再启动；若仍失败请查看应用日志中的 fnos-api 记录", res.StatusCode, apiCode))
	}
	if res.StatusCode == http.StatusNotFound || apiCode == 200005 {
		fail(503, "当前飞牛系统未提供所需文件接口，请检查 fnOS 版本与应用注册状态")
	}
	if res.StatusCode == http.StatusForbidden || apiCode == 200003 {
		fail(503, "飞牛开放接口 Scope 权限不足，请检查安装包的 api-scope 声明与应用注册凭据；重新选择目录不能修复此问题")
	}
	if apiCode == 200001 {
		fail(502, "飞牛开放接口请求参数不符合要求，请查看应用日志中的 fnos-api 记录并更新应用")
	}
	if res.StatusCode >= 500 || apiCode == 200006 {
		fail(503, "飞牛开放接口内部异常，请稍后重试；持续失败时查看系统与应用日志")
	}
	if res.StatusCode != 200 || !decoded || apiCode != 0 {
		fail(502, "飞牛开放接口返回异常，请查看应用日志中的 fnos-api 记录")
	}
	return out["data"]
}
func (a *App) sharedRoots() []string {
	// Accessible paths injected at process startup are a snapshot. Runtime
	// authorization must come from the live API so revocation takes effect.
	// System-created data-share directories remain owned application resources.
	roots := installationShares()
	for _, v := range arr(obj(a.fnCall("trim.file.getSharedAccessibleFolders", M{}))["paths"]) {
		if path, ok := v.(string); ok && filepath.IsAbs(path) {
			path = filepath.Clean(path)
			found := false
			for _, root := range roots {
				if root == path {
					found = true
					break
				}
			}
			if !found {
				roots = append(roots, path)
			}
		}
	}
	return roots
}
func (a *App) semanticPathLabels(paths []string) map[string]string {
	labels := map[string]string{}
	for _, path := range paths {
		labels[path] = filepath.Base(filepath.Clean(path))
	}
	if len(paths) == 0 {
		return labels
	}
	if a.DevUser != "" {
		for _, p := range paths {
			labels[p] = "本机测试目录"
		}
		return labels
	}
	// These are display labels, never authorization decisions. Do not let an
	// optional conversion failure prevent choosing already-authorized folders.
	if err := catch(func() {
		value := a.fnCall("trim.file.convertPath", M{"path": paths, "language": "zh-CN"})
		data, ok := value.(map[string]any)
		if !ok {
			log.Printf("[fnos-api] method=trim.file.convertPath data_type=%T", value)
			return
		}
		rows, ok := data["result"].([]any)
		if !ok {
			log.Printf("[fnos-api] method=trim.file.convertPath result_type=%T", data["result"])
			return
		}
		for _, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok {
				log.Printf("[fnos-api] method=trim.file.convertPath item_type=%T", raw)
				continue
			}
			if p := s(row, "path"); labels[p] != "" && s(row, "semanticPath") != "" {
				labels[p] = s(row, "semanticPath")
			}
		}
	}); err != nil {
		log.Printf("[fnos-api] method=trim.file.convertPath display_fallback=true error_type=%T", err)
	}
	return labels
}
func (a *App) acl(u User, paths []string) map[string]bool { return a.fileACL(u, paths, "readable") }
func (a *App) fileACL(u User, paths []string, permission string) map[string]bool {
	out := map[string]bool{}
	if a.DevUser != "" {
		for _, p := range paths {
			out[p] = true
		}
		return out
	}
	uid, e := strconv.ParseInt(u.UID, 10, 64)
	if e != nil || uid < 0 {
		fail(403, "无法识别当前飞牛用户，请从飞牛桌面或客户端打开应用后重试")
	}
	// Deduplicate only this request, especially repeated inventory ancestors.
	// No grant or ACL result survives the call.
	seen := map[string]bool{}
	unique := make([]string, 0, len(paths))
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			unique = append(unique, p)
		}
	}
	paths = unique
	for start := 0; start < len(paths); start += 100 {
		end := start + 100
		if end > len(paths) {
			end = len(paths)
		}
		list := []any{}
		for _, p := range paths[start:end] {
			list = append(list, p)
		}
		for _, v := range arr(a.fnCall("trim.file.checkUserACL", M{"uid": uid, "path": list})) {
			row := obj(v)
			if yes(row, permission) {
				out[s(row, "path")] = true
			}
		}
	}
	return out
}
