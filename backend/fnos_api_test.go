package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFNAPICurrentEnvironmentTokenAndRequestContract(t *testing.T) {
	received := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/trimapp" {
			t.Error("wrong API route")
		}
		var body M
		if json.NewDecoder(r.Body).Decode(&body) != nil || s(body, "appName") != "lumotionflow" || s(body, "req") != "trim.file.getSharedAccessibleFolders" || s(body, "reqId") == "" {
			t.Error("wrong API payload")
		}
		received <- r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"code":0,"data":{"paths":["/vol2/1000/Shootdesk"]}}`)
	}))
	defer server.Close()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	a := &App{FileHTTP: &http.Client{Transport: transport, Timeout: time.Second}}
	for _, token := range []string{"test-token-one", "test-token-two"} {
		t.Setenv("TRIM_API_TOKEN", token)
		result := obj(a.fnCall("trim.file.getSharedAccessibleFolders", M{}))
		eq(t, result["paths"], []any{"/vol2/1000/Shootdesk"})
	}
	eq(t, []string{<-received, <-received}, []string{"Bearer test-token-one", "Bearer test-token-two"})
}

func TestFNAPIAuthenticationErrorsNeverExposeCredentials(t *testing.T) {
	t.Setenv("TRIM_API_TOKEN", "dummy-secret-must-not-appear")
	for _, tc := range []struct {
		status int
		body   string
	}{
		{401, `{"code":200004,"msg":"dummy-secret-must-not-appear"}`},
		{200, `{"code":200004,"msg":"dummy-secret-must-not-appear"}`},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) }))
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		}}
		a := &App{FileHTTP: &http.Client{Transport: transport, Timeout: time.Second}}
		result := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.fnCall("trim.file.getSharedAccessibleFolders", M{}) })(result, httptest.NewRequest("GET", "/", nil))
		if result.Code != 503 || !strings.Contains(result.Body.String(), "应用认证失效") || strings.Contains(result.Body.String(), "dummy-secret") {
			t.Fatalf("unsafe auth error: %d", result.Code)
		}
		transport.CloseIdleConnections()
		server.Close()
	}
}

func TestFNAPIErrorCategoriesGiveCorrectRecovery(t *testing.T) {
	t.Setenv("TRIM_API_TOKEN", "dummy-only")
	for _, tc := range []struct {
		status, code, want int
		text               string
	}{
		{403, 200003, 503, "Scope"}, {400, 200001, 502, "参数"}, {200, 200006, 503, "内部"}, {404, 200005, 503, "系统"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				json.NewEncoder(w).Encode(M{"code": tc.code, "msg": "do-not-echo-dummy-only"})
			}))
			defer server.Close()
			transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}}
			defer transport.CloseIdleConnections()
			a := &App{FileHTTP: &http.Client{Transport: transport, Timeout: time.Second}}
			out := httptest.NewRecorder()
			guarded(func(w http.ResponseWriter, r *http.Request) { a.fnCall("trim.file.checkUserACL", M{}) })(out, httptest.NewRequest("GET", "/", nil))
			if out.Code != tc.want || !strings.Contains(out.Body.String(), tc.text) || strings.Contains(out.Body.String(), "dummy-only") {
				t.Fatalf("wrong recovery: %d %s", out.Code, out.Body.String())
			}
		})
	}
}

func TestFNAPIMalformedSuccessNeverAuthorizes(t *testing.T) {
	t.Setenv("TRIM_API_TOKEN", "dummy-only")
	for _, body := range []string{`{"code":0.5,"data":{"paths":["/private"]}}`, `{"data":{"paths":["/private"]}}`, `{"code":"0","data":{"paths":["/private"]}}`, `not-json`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) }))
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		}}
		a := &App{FileHTTP: &http.Client{Transport: transport, Timeout: time.Second}}
		out := httptest.NewRecorder()
		guarded(func(w http.ResponseWriter, r *http.Request) { a.fnCall("trim.file.getSharedAccessibleFolders", M{}) })(out, httptest.NewRequest("GET", "/", nil))
		transport.CloseIdleConnections()
		server.Close()
		if out.Code != 502 {
			t.Fatalf("malformed response accepted: %d", out.Code)
		}
	}
}
