package kimi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFetchCurrentUser 覆盖真实响应形状、缺失昵称与 401。
func TestFetchCurrentUser(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("authorization") != "Bearer token-1" {
			t.Fatalf("authorization = %q", r.Header.Get("authorization"))
		}
		if r.Header.Get("connect-protocol-version") != "1" {
			t.Fatalf("connect-protocol-version = %q", r.Header.Get("connect-protocol-version"))
		}
		_, _ = w.Write([]byte(`{"user":{"id":"dac1v3jacc4ers9rppqg","nickname":"登月者3063",` +
			`"phone":{"countryCode":"86","number":"173****3063"},"globalId":"dac1v3jacc4ers9rppqg"}}`))
	}))
	defer okSrv.Close()
	user, err := fetchCurrentUserAt(context.Background(), okSrv.URL, "token-1", map[string]string{"x-language": "zh-CN"}, okSrv.Client())
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if user.Nick != "登月者3063" || user.Phone != "173****3063" || user.Global != "dac1v3jacc4ers9rppqg" {
		t.Fatalf("identity = %#v", user)
	}

	noNick := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"user":{"globalId":"g-1","phone":{"number":"173****0000"}}}`))
	}))
	defer noNick.Close()
	user, err = fetchCurrentUserAt(context.Background(), noNick.URL, "token-1", nil, noNick.Client())
	if err != nil || user.Nick != "" || user.Global != "g-1" {
		t.Fatalf("identity without nickname = %#v, err = %v", user, err)
	}

	unauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer unauth.Close()
	if _, err := fetchCurrentUserAt(context.Background(), unauth.URL, "token-1", nil, unauth.Client()); err == nil {
		t.Fatal("401 must be an error")
	}
}
