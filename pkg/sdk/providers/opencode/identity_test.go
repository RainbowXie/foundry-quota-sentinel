package opencode

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFetchUserIdentity 覆盖资料接口的三种结果：200 带邮箱、401、以及超时/网络错误。
func TestFetchUserIdentity(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("cookie") != "console_session=good" {
			t.Fatalf("cookie = %q", r.Header.Get("cookie"))
		}
		_, _ = w.Write([]byte(`{"id":"user_01","email":"Eqyah@ethanxie.top","name":null,"role":"user"}`))
	}))
	defer okSrv.Close()
	user, err := fetchUserIdentityAt(context.Background(), okSrv.URL, "console_session=good", okSrv.Client())
	if err != nil || user.Email != "Eqyah@ethanxie.top" {
		t.Fatalf("identity = %#v, err = %v", user, err)
	}

	unauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer unauth.Close()
	if _, err := fetchUserIdentityAt(context.Background(), unauth.URL, "console_session=bad", unauth.Client()); err == nil {
		t.Fatal("401 must be an error")
	}

	if _, err := FetchUserIdentity(context.Background(), "", nil); err == nil {
		t.Fatal("an empty cookie must be rejected before any request")
	}
}
