package web

import (
	"strings"
	"testing"
)

func TestSidebarDoesNotRenderProviderEmptyStateCards(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), "未配置账户") {
		t.Fatal("provider-specific empty state cards hide the account-add flow")
	}
}

// TestSidebarDeepSeekLoginUsesLoginJobStatus proves the DeepSeek login
// converges on the shared login job status instead of a fixed timeout or a
// credential/generation heuristic, so a same-token re-login still converges
// and a cancelled login surfaces a reason instead of a silent 5 minute wait.
func TestSidebarDeepSeekLoginUsesLoginJobStatus(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		`relogin("deepseek", name, fd)`,
		"function pollLoginStatus",
		"loginStatusURL",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("DeepSeek re-login must converge on the login job status, missing %q", want)
		}
	}
	for _, stale := range []string{"dsLoginPoll", "setTimeout(fd, 1500)", "preGeneration"} {
		if strings.Contains(s, stale) {
			t.Fatalf("DeepSeek re-login must not rely on %q any more", stale)
		}
	}
	if !strings.Contains(s, "无法启动登录") {
		t.Fatal("a login that cannot start must surface a reason instead of polling forever")
	}
}

// TestSidebarOpenPageHandlesResponse proves the "open account page"
// action does not fire-and-forget /api/open. A spawn failure (or a
// future subprocess-exit signal) must be surfaced to the user; the
// previous code ignored the response entirely, so an OpenCode page
// that failed before the browser launched (e.g. a rejected cookie)
// showed "no reaction". The handler must read the response and surface
// success=false.
func TestSidebarOpenPageHandlesResponse(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	// The open-page fetch must inspect the JSON response, not just fire.
	if !strings.Contains(string(html), "openPage") {
		t.Fatal("open-account-page action must route through a named openPage handler that checks the response")
	}
	if !strings.Contains(string(html), "openPageError") {
		t.Fatal("open-account-page must surface a spawn failure via an openPageError path")
	}
}

// TestSidebarRendersKimiCardsWithoutBooster (task 5.5, updated by
// fix-kimi-card-layout) proves the sidebar HTML has a Kimi cards container,
// a kcard renderer using the shared Rolling/Monthly labels (the old
// provider-specific Chinese metric labels and Weekly row are gone), a
// Kimi provider option in the add-account modal, and NO booster affordance
// (购买加油包 / kimiAddon are removed from the card; the generic
// context-menu account-page action remains).
func TestSidebarRendersKimiCardsWithoutBooster(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		`id="kimiCards"`,
		`function kcard`,
		`function kimiAdapter`,
		`label: "Rolling"`,
		`label: "Monthly"`,
		`d.five_hour`,
		`t.total_percent`,
		`type: "kimi"`,
		`kimiDoLogin`,
		`/api/kimi`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("sidebar HTML missing %q (Kimi card/modal wiring)", want)
		}
	}
	for _, stale := range []string{`总使用量`, `5 小时用量`, `7 天用量`, `kimiAddon`, `购买加油包`} {
		if strings.Contains(s, stale) {
			t.Fatalf("Kimi card must not contain %q (shared vocabulary; booster affordance removed)", stale)
		}
	}
	start := strings.Index(s, "function kimiAdapter")
	if start < 0 {
		t.Fatal("kimiAdapter function missing")
	}
	end := strings.Index(s[start:], "function commandcodeAdapter")
	if end < 0 {
		t.Fatal("kimiAdapter terminator missing")
	}
	adapter := s[start : start+end]
	for _, stale := range []string{`d.seven_day`, `label: "Weekly"`} {
		if strings.Contains(adapter, stale) {
			t.Fatalf("kimiAdapter must not contain %q", stale)
		}
	}
}

// TestSidebarKimiLoginUsesLoginJobStatus proves the Kimi re-login converges
// on the shared login job status rather than the completion generation.
func TestSidebarKimiLoginUsesLoginJobStatus(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	if !strings.Contains(s, `relogin("kimi", name, fk)`) {
		t.Fatal("Kimi re-login must go through the shared relogin state machine with fk")
	}
	if strings.Contains(s, "kimiLoginPoll") {
		t.Fatal("Kimi re-login must not poll the generation counter any more")
	}
	if strings.Contains(s, "setTimeout(fk, 1500)") {
		t.Fatal("Kimi login must not guess completion with a fixed timeout")
	}
}

// TestSidebarOpenPageErrorIsAToastNotACard proves an open-page failure is shown
// in the fixed toast host, never injected into a provider card container.
// The old code appended it to dsCards: it rendered like an account card,
// then the next refresh wiped it — the "card appears then disappears" bug.
func TestSidebarOpenPageErrorIsAToastNotACard(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	// 展示逻辑集中在 showNotice 里；openPageError 只是它的入口别名。
	start := strings.Index(s, "function showNotice(")
	if start < 0 {
		t.Fatal("showNotice handler missing")
	}
	end := strings.Index(s[start:], "\n            }")
	if end < 0 {
		t.Fatal("showNotice body not terminated")
	}
	body := s[start : start+end]
	if strings.Contains(body, "dsCards") {
		t.Fatalf("notices must not render into a provider card container, got:\n%s", body)
	}
	for _, want := range []string{"optoastHost", "optoast", "data-openpage-error"} {
		if !strings.Contains(body, want) {
			t.Fatalf("showNotice must use the toast host, missing %q", want)
		}
	}
	openIdx := strings.Index(s, "function openPageError(")
	if openIdx < 0 || !strings.Contains(s[openIdx:openIdx+120], "showNotice(msg)") {
		t.Fatal("openPageError must delegate to showNotice")
	}
	for _, want := range []string{
		`id="optoastHost"`,
		".optoast-host {",
		".optoast {",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("sidebar missing toast markup/style %q", want)
		}
	}
}
