package auth

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"foundry-quota-sentinel/pkg/sdk/auth/browserauth"
	"foundry-quota-sentinel/pkg/sdk/providers/kimi"
)

func TestValidateKimiPageURL(t *testing.T) {
	if err := validateKimiPageURL("https://www.kimi.com/membership/subscription?tab=quota"); err != nil {
		t.Fatalf("valid URL rejected: %v", err)
	}

	if err := validateKimiPageURL("http://www.kimi.com/membership/subscription?tab=quota"); err == nil {
		t.Fatal("http scheme must be rejected")
	}

	if err := validateKimiPageURL("https://evil.com/membership/subscription?tab=quota"); err == nil {
		t.Fatal("evil host must be rejected")
	}

	if err := validateKimiPageURL("https://www.kimi.com/membership/subscription"); err == nil {
		t.Fatal("missing tab=quota query param must be rejected")
	}
}

func TestKimiCookieHeader(t *testing.T) {
	cookies := []browserauth.Cookie{
		{Name: "session", Value: "val1", Domain: "www.kimi.com"},
		{Name: "other", Value: "val2", Domain: "evil.com"},
		{Name: "crlf", Value: "val3\r\n", Domain: "www.kimi.com"},
	}
	h := kimiCookieHeader(cookies)
	if h != "session=val1" {
		t.Fatalf("unexpected header: %q", h)
	}
}

func TestKimiBuildEnvelope(t *testing.T) {
	headers := map[string]string{
		"x-msh-device-id": "dev1",
		"x-traffic-id":    "traf1",
		"unrelated":       "skip",
	}
	env := kimiBuildEnvelope("tok", "ref", "session=1", headers)
	if env.AccessToken() != "tok" {
		t.Fatalf("AccessToken = %q, want tok", env.AccessToken())
	}
	if env.RefreshToken() != "ref" {
		t.Fatalf("RefreshToken = %q, want ref", env.RefreshToken())
	}
	if v, _ := env.Field("x_msh_device_id"); v != "dev1" {
		t.Fatalf("x_msh_device_id = %q, want dev1", v)
	}
	if _, ok := env.Field("unrelated"); ok {
		t.Fatal("unrelated field must not be in envelope")
	}
}

// TestKimiMembershipPagePaths 证明账户页判定同时接受 Kimi 迁移后的
// /settings/subscription 与旧 /membership/subscription：迁移只改了 SPA 路径，
// 旧路径仍会重定向过去，两者都不该被判成"没停在会员页"。
func TestKimiMembershipPagePaths(t *testing.T) {
	ok := []string{
		"https://www.kimi.com/settings/subscription?tab=quota",
		"https://www.kimi.com/membership/subscription?tab=quota",
	}
	for _, u := range ok {
		if !isKimiMembershipPage(u) {
			t.Fatalf("%s must be treated as the membership page", u)
		}
	}
	bad := []string{
		"https://www.kimi.com/settings/subscription",
		"https://www.kimi.com/settings/billing",
		"https://www.kimi.com/",
		"https://example.com/settings/subscription",
		"http://www.kimi.com/settings/subscription",
	}
	for _, u := range bad {
		if isKimiMembershipPage(u) {
			t.Fatalf("%s must not be treated as the membership page", baseURLForTest(u))
		}
	}
}

func baseURLForTest(u string) string { return u }

// fakeKimiCDP 是账户页流程测试用的最小 CDP 替身：事件通道永不产出，用来驱动
// "页面自己没有发出受保护请求"的分支。
type fakeKimiCDP struct {
	events       chan browserauth.Event
	pageURL      string
	responseBody string
	closed       bool
}

func (f *fakeKimiCDP) EnableNetwork(context.Context) error { return nil }
func (f *fakeKimiCDP) EnablePage(context.Context) error    { return nil }
func (f *fakeKimiCDP) BrowserCookies(context.Context) ([]browserauth.Cookie, error) {
	return nil, nil
}
func (f *fakeKimiCDP) PageURL(context.Context, ...string) (string, error) { return f.pageURL, nil }
func (f *fakeKimiCDP) Events() <-chan browserauth.Event                   { return f.events }
func (f *fakeKimiCDP) Evaluate(context.Context, string) (json.RawMessage, error) {
	return nil, nil
}
func (f *fakeKimiCDP) AddScriptOnNewDocument(context.Context, string) error { return nil }
func (f *fakeKimiCDP) Navigate(context.Context, string, ...string) error    { return nil }
func (f *fakeKimiCDP) NavigateWithLoader(context.Context, string, ...string) (string, error) {
	return "loader-test", nil
}
func (f *fakeKimiCDP) SetCookiesBestEffort(context.Context, []browserauth.Cookie) browserauth.CookieInjectionResult {
	return browserauth.CookieInjectionResult{}
}
func (f *fakeKimiCDP) GetResponseBody(context.Context, string) (string, error) {
	return f.responseBody, nil
}
func (f *fakeKimiCDP) Close() error { f.closed = true; return nil }

type fakeKimiBrowser struct {
	cdp *fakeKimiCDP
}

func (b *fakeKimiBrowser) CDP(context.Context) (kimiCDP, error) { return b.cdp, nil }
func (b *fakeKimiBrowser) Exited() bool                         { return false }
func (b *fakeKimiBrowser) Close() error                         { return nil }
func (b *fakeKimiBrowser) Wait() error                          { return nil }

// TestKimiPageAuthFallsBackToProbe 证明页面自己不发受保护请求时，流程会走显式
// 探针并判定认证成功——而不是像旧实现那样超时后误报"鉴权未通过"。
func TestKimiPageAuthFallsBackToProbe(t *testing.T) {
	origLaunch := launchKimiBrowser
	origProbe := kimiProbeMembershipStats
	origTimeout := kimiSettleTimeout
	origReady := OpenPageReady
	defer func() {
		launchKimiBrowser = origLaunch
		kimiProbeMembershipStats = origProbe
		kimiSettleTimeout = origTimeout
		OpenPageReady = origReady
	}()

	ready := 0
	OpenPageReady = func() { ready++ }
	kimiSettleTimeout = 10 * time.Millisecond
	probeCalls := 0
	kimiProbeMembershipStats = func(context.Context, *kimi.KimiAuthEnvelope) error {
		probeCalls++
		return nil
	}
	cdp := &fakeKimiCDP{
		events:  make(chan browserauth.Event),
		pageURL: "https://www.kimi.com/settings/subscription?tab=quota",
	}
	launchKimiBrowser = func(context.Context, string) (kimiLoginBrowser, error) {
		return &fakeKimiBrowser{cdp: cdp}, nil
	}

	env := kimi.KimiAuthEnvelope{Version: kimi.KimiAuthEnvelopeVersion()}
	if err := env.SetField("accessToken", "token-for-test"); err != nil {
		t.Fatal(err)
	}
	if err := runKimiPage(context.Background(), &fakeKimiBrowser{cdp: cdp}, kimiMembershipURL, &env); err != nil {
		t.Fatalf("runKimiPage: %v", err)
	}
	if probeCalls != 1 {
		t.Fatalf("probe calls = %d, want 1", probeCalls)
	}
	if ready != 1 {
		t.Fatalf("ready signals = %d, want 1", ready)
	}
}

// TestKimiResponseBodyValidRequiresGroupedQuota proves membership-page readiness
// and rotation evidence keep using quota parsing (total + 5-hour) even though
// login validation no longer depends on it.
func TestKimiResponseBodyValidRequiresGroupedQuota(t *testing.T) {
	now := time.Now()
	totalReset := now.Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	fiveReset := now.Add(5 * time.Hour).UTC().Format(time.RFC3339Nano)
	valid := `{"ratelimitCode5h":{"enabled":true,"resetTime":"` + fiveReset +
		`","ratio":0},"subscriptionBalance":{"amountUsedRatio":0.0219,"kimiCodeUsedRatio":0.0199,"expireTime":"` + totalReset + `"}}`
	stale7d := `{"ratelimitCode7d":{"enabled":true,"resetTime":"` + totalReset + `","ratio":0.1},"ratelimitCode5h":{"enabled":true,"resetTime":"` + fiveReset +
		`","ratio":0},"subscriptionBalance":{"amountUsedRatio":0.0219,"kimiCodeUsedRatio":0.0199,"expireTime":"` + totalReset + `"}}`
	cases := []struct {
		name string
		body string
		want bool
	}{
		{name: "total and 5h", body: valid, want: true},
		{name: "stale 7d tolerated", body: stale7d, want: true},
		{name: "missing 5h", body: `{"subscriptionBalance":{"amountUsedRatio":0.0219,"kimiCodeUsedRatio":0.0199,"expireTime":"` + totalReset + `"}}`, want: false},
		{name: "missing total", body: `{"ratelimitCode5h":{"enabled":true,"resetTime":"` + fiveReset + `","ratio":0}}`, want: false},
		{name: "unauthenticated", body: `{"code":"unauthenticated"}`, want: false},
		{name: "malformed json", body: "not json", want: false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			cdp := &fakeKimiCDP{responseBody: tt.body}
			if got := kimiResponseBodyValid(context.Background(), cdp, "req-1"); got != tt.want {
				t.Fatalf("kimiResponseBodyValid(%s) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}
