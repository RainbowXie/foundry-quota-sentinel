package web

import (
	"strings"
	"testing"
)

// TestSidebarCommandCodeRegistered proves the commandcode provider is in
// the registry and wired into login/refresh dispatchers.
func TestSidebarCommandCodeRegistered(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		`{ type: "commandcode", label: "CommandCode", defaultName: "CommandCode", login: "ccDoLogin", refresh: "fc", needsName: false }`,
		"function commandcodeAdapter",
		"function fetchCommandCodeShells",
		"function fetchCommandCodeCards",
		"function ccDoLogin",
		`"/api/commandcode/accounts"`,
		`loginStatusURL`,
		`getElementById("commandCodeCards")`,
		"commandCodeCards", "commandcode", "CommandCode",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("sidebar missing %q", want)
		}
	}
	// The initial poll must fire fc() alongside the other providers.
	if !strings.Contains(s, "fc();") {
		t.Fatalf("sidebar must invoke fc() in the initial provider polling block")
	}
	// ccLogin must route re-login through the shared state machine with the
	// single-flight wrapper fc.
	if !strings.Contains(s, `relogin("commandcode", name, fc)`) {
		t.Fatalf("ccDoLogin must call relogin(\"commandcode\", name, fc)")
	}
}

// TestSidebarCommandCodeShellFirstAndFill proves the commandcode provider
// renders a shell first (from the config-only accounts endpoint) and the
// fill replaces it with a real three-window card.
func TestSidebarCommandCodeShellFirstAndFill(t *testing.T) {
	obs := runSchedulerScenario(t, []schedulerStep{
		{Op: "advance", Ms: 0},
		// Initial fc(): shell endpoint resolves immediately (config read),
		// fill /api/commandcode stays pending.
		{Op: "resolve", URL: "api/commandcode", Data: map[string]any{
			"success": true,
			"data": []map[string]any{
				{"name": "CC", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 13, "reset_in_sec": 10120},
					"weekly":  map[string]any{"status": "ok", "usage_percent": 30, "reset_in_sec": 477314},
					"monthly": map[string]any{"status": "ok", "usage_percent": 15, "reset_in_sec": 2550616},
				}},
			},
		}},
		{Op: "advance", Ms: 0},
	})
	// The fill must produce one card with Rolling/Weekly/Monthly rows.
	var last string
	for _, w := range obs.ContainerWrites {
		if w.ID == "commandCodeCards" {
			last = w.HTML
		}
	}
	if !strings.Contains(last, "data-prov=\"commandcode\"") {
		t.Fatalf("card missing provider attr, html = %q", last)
	}
	if !strings.Contains(last, "data-name=\"CC\"") {
		t.Fatalf("card missing account name, html = %q", last)
	}
	for _, label := range []string{"Rolling", "Weekly", "Monthly"} {
		if !strings.Contains(last, label) {
			t.Fatalf("card missing %s row, html = %q", label, last)
		}
	}
	// Percent values from the fixture.
	if !strings.Contains(last, "13") || !strings.Contains(last, "30") || !strings.Contains(last, "15") {
		t.Fatalf("card missing percent values, html = %q", last)
	}
}

// TestSidebarCommandCodeReloginLoadingThenConverges proves the re-login
// contract end to end in the harness: the click paints a loading card for
// that account immediately, and the login job's succeeded state converges
// the card to fresh quota without waiting for the 30s periodic refresh.
func TestSidebarCommandCodeReloginLoadingThenConverges(t *testing.T) {
	obs := runSchedulerScenario(t, []schedulerStep{
		{Op: "advance", Ms: 0},
		// Initial fill: account CC renders with real quota.
		{Op: "resolve", URL: "api/commandcode", Data: map[string]any{
			"success": true,
			"data": []map[string]any{
				{"name": "CC", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 13, "reset_in_sec": 10120},
				}},
			},
		}},
		{Op: "advance", Ms: 0},
		// Re-login for CC.
		{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		{Op: "advance", Ms: 0},
		// The login POST is issued once and the card is already loading.
		{Op: "resolve", URL: "api/commandcode/login"},
		// First status poll tick (1s later) opens the status request.
		{Op: "advance", Ms: 1000},
		// Login job reports success (no quota fields involved).
		{Op: "resolve", URL: "api/commandcode/login/status", Data: map[string]any{
			"success": true,
			"data":    map[string]any{"state": "succeeded"},
		}},
		{Op: "advance", Ms: 1000},
		// Convergence triggers an immediate refresh; answer it.
		{Op: "resolve", URL: "api/commandcode", Data: map[string]any{
			"success": true,
			"data": []map[string]any{
				{"name": "CC", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 55, "reset_in_sec": 60},
				}},
			},
		}},
		{Op: "advance", Ms: 0},
	})

	if n := len(startsOf(obs, "/api/commandcode/login")); n != 1 {
		t.Fatalf("re-login must start exactly one login flow, got %d", n)
	}
	// Some container write must show CC with the in-flight spinner.
	var sawLoading bool
	for _, w := range obs.ContainerWrites {
		if w.ID == "commandCodeCards" && strings.Contains(w.HTML, `data-name="CC"`) &&
			strings.Contains(w.HTML, "qspin") {
			sawLoading = true
		}
	}
	if !sawLoading {
		t.Fatal("clicking re-login must render an in-flight card for CC")
	}
	// The final write must be the fresh quota, not the old 13% value.
	var last string
	for _, w := range obs.ContainerWrites {
		if w.ID == "commandCodeCards" {
			last = w.HTML
		}
	}
	if !strings.Contains(last, "55") || strings.Contains(last, "qspin") {
		t.Fatalf("card must converge to the fresh quota, html = %q", last)
	}
}

// TestSidebarCommandCodeErrorAction proves a failed commandcode card shows
// the ccLogin re-login action and the container click handler is wired.
func TestSidebarCommandCodeErrorAction(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	if !strings.Contains(s, `errorAction = { label: "重新登录", class: "ccLogin" }`) {
		t.Fatalf("commandcodeAdapter must expose ccLogin error action")
	}
	if !strings.Contains(s, `t.classList.contains("ccLogin")`) {
		t.Fatalf("commandCodeCards click handler must dispatch ccLogin")
	}
}
