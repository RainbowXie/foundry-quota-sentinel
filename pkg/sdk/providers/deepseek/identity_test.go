package deepseek

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFetchCurrentUser 覆盖真实响应（邮箱/手机号均打码）、401 与业务错误码。
func TestFetchCurrentUser(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("authorization") != "Bearer FVEwezor" {
			t.Fatalf("authorization = %q", r.Header.Get("authorization"))
		}
		// DeepSeek 的边缘 WAF 按 UA 拦截：Go 默认 UA 会拿到 429 Request Blocked，
		// 身份接口必须带浏览器 UA，否则命名永远回退成默认名。
		if got := r.Header.Get("user-agent"); got != deepSeekUserAgent {
			t.Fatalf("user-agent = %q, want the browser UA %q", got, deepSeekUserAgent)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"","data":{"biz_data":{"id":"4e28d9c7-48d3-46eb-bdec-b16544e46ef6",` +
			`"email":"xy****6@163.com","mobile_number":"180******12","id_profile":{"name":"杳"}}}}`))
	}))
	defer okSrv.Close()
	user, err := fetchCurrentUserAt(context.Background(), okSrv.URL, "FVEwezor", okSrv.Client())
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if user.Email != "xy****6@163.com" || user.MobileNumber != "180******12" || user.DisplayName != "杳" {
		t.Fatalf("identity = %#v", user)
	}

	unauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer unauth.Close()
	if _, err := fetchCurrentUserAt(context.Background(), unauth.URL, "t", unauth.Client()); err == nil {
		t.Fatal("401 must be an error")
	}

	badCode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":40002,"msg":"Missing Token","data":null}`))
	}))
	defer badCode.Close()
	if _, err := fetchCurrentUserAt(context.Background(), badCode.URL, "t", badCode.Client()); err == nil {
		t.Fatal("a non-zero business code must be an error")
	}
}
