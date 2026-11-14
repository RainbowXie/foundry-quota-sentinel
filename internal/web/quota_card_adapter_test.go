package web

// Characterization tests for existing provider card renderers
// (OpenCode Go, Ollama, Kimi).

import (
	"strings"
	"testing"
)

// --- Task 1.2: Characterization Tests for Existing Renderers ---

// TestOpenCodeGoLapsedSubscriptionRendersNotice (quota-exhausted regression,
// OBSERVED 2026-08-19) proves a lapsed OpenCode subscription (quota RPC
// returns null → backend marks quota.lapsed) renders an explicit 失效 notice
// instead of a healthy empty meter card: no Rolling/Weekly rows, no percent
// values, and the "订阅已失效" content in a .qlapse body extension.
func TestOpenCodeGoLapsedSubscriptionRendersNotice(t *testing.T) {
	dto := map[string]any{
		"name":    "opencode-account",
		"success": true,
		"quota": map[string]any{
			"lapsed":  true,
			"rolling": map[string]any{"usage_percent": 0, "status": "unavailable"},
			"weekly":  map[string]any{"usage_percent": 0, "status": "unavailable"},
		},
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "opencode",
		"dto":     dto,
	})

	if !strings.Contains(result, "订阅已失效") {
		t.Error("lapsed card must render the 订阅已失效 notice")
	}
	if strings.Contains(result, "Rolling") || strings.Contains(result, "Weekly") {
		t.Error("lapsed card must not render metric rows")
	}
	if strings.Contains(result, "0%") {
		t.Error("lapsed card must not render zero percent values")
	}
	if !strings.Contains(result, "qlapse") {
		t.Error("lapsed notice must use .qlapse class")
	}
}

// TestOpenCodeGoErrorWithReLogin proves OpenCode Go error cards render with the
// "重新登录" action using the shared error action slot (ocLogin).
func TestOpenCodeGoErrorWithReLogin(t *testing.T) {
	dto := map[string]any{
		"name":    "opencode-broken",
		"success": false,
		"error":   "opencode API returned HTTP 401",
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "opencode",
		"dto":     dto,
	})

	if !strings.Contains(result, `class="qerr"`) {
		t.Error("OpenCode error card must have .qerr element")
	}
	if !strings.Contains(result, "opencode API returned HTTP 401") {
		t.Error("OpenCode error card must display error message")
	}

	if !strings.Contains(result, "ocLogin") {
		t.Error("OpenCode error card must have ocLogin action button")
	}
	if !strings.Contains(result, "重新登录") {
		t.Error("OpenCode error card must have '重新登录' button text")
	}
}

// TestOpenCodeGoMultiWorkspaceCardNaming proves the OpenCode Go card properly
// displays the <account>/<workspace> naming convention when rendered via the shared foundation.
func TestOpenCodeGoMultiWorkspaceCardNaming(t *testing.T) {
	dto := map[string]any{
		"name":    "yahqnt@ethanxie.top/Personal",
		"success": true,
		"quota": map[string]any{
			"rolling": map[string]any{"usage_percent": 16.9, "reset_display": "23m", "reset_in_sec": 1380},
			"weekly":  map[string]any{"usage_percent": 6.8, "reset_display": "5d", "reset_in_sec": 432000},
			"monthly": map[string]any{"usage_percent": 3.4, "reset_display": "30d", "reset_in_sec": 2592000},
		},
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "opencode",
		"dto":     dto,
	})

	if !strings.Contains(result, `data-name="yahqnt@ethanxie.top/Personal"`) {
		t.Error("OpenCode card must carry formatted workspace name in data-name")
	}
	if !strings.Contains(result, "yahqnt@ethanxie.top/Personal") {
		t.Error("OpenCode card must display yahqnt@ethanxie.top/Personal as account name")
	}
}

// TestOpenCodeGoCardStructure proves the OpenCode Go card uses the shared
// foundation structure with Rolling, Weekly, and optional Monthly rows.
func TestOpenCodeGoCardStructure(t *testing.T) {
	dto := map[string]any{
		"name":    "opencode-test",
		"success": true,
		"quota": map[string]any{
			"rolling": map[string]any{"usage_percent": 45.5, "reset_display": "2h", "reset_in_sec": 7200},
			"weekly":  map[string]any{"usage_percent": 72.0, "reset_display": "3d", "reset_in_sec": 259200},
			"monthly": map[string]any{"usage_percent": 15.0, "reset_display": "15d", "reset_in_sec": 1296000},
		},
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "opencode",
		"dto":     dto,
	})

	// Verify card shell structure
	if !strings.Contains(result, `data-prov="opencode"`) {
		t.Error("OpenCode card must have data-prov=opencode")
	}
	if !strings.Contains(result, "OpenCode Go") {
		t.Error("OpenCode card must display provider label")
	}

	// Verify row order: Rolling, Weekly, Monthly
	iRolling := strings.Index(result, "Rolling")
	iWeekly := strings.Index(result, "Weekly")
	iMonthly := strings.Index(result, "Monthly")
	if !(iRolling >= 0 && iWeekly > iRolling && iMonthly > iWeekly) {
		t.Errorf("OpenCode rows must be in order Rolling, Weekly, Monthly; got indices %d, %d, %d", iRolling, iWeekly, iMonthly)
	}

	// Verify decimal percentages preserved
	if !strings.Contains(result, "45.5%") {
		t.Error("OpenCode Rolling must display 45.5%")
	}
	if !strings.Contains(result, "72%") {
		t.Error("OpenCode Weekly must display 72%")
	}
	if !strings.Contains(result, "15%") {
		t.Error("OpenCode Monthly must display 15%")
	}
}

// TestOllamaCardStructure proves the Ollama card keeps the shared progress-bar
// presentation after the wallet migration: a Monthly row and a Balance row, with
// the wallet amounts attached as their detail values instead of Session/Weekly.
func TestOllamaCardStructure(t *testing.T) {
	dto := map[string]any{
		"name":    "ollama-test",
		"success": true,
		"quota": map[string]any{
			"monthly":    map[string]any{"usage_percent": 25.05, "reset_display": "30d", "reset_in_sec": 2592000},
			"balance":    map[string]any{"usage_percent": 74.95, "reset_display": "30d", "reset_in_sec": 2592000},
			"spent":      15.03,
			"requests":   1266,
			"total":      44.97,
			"refill_cap": 60,
		},
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "ollama",
		"dto":     dto,
	})

	if !strings.Contains(result, `data-prov="ollama"`) {
		t.Error("Ollama card must have data-prov=ollama")
	}
	if !strings.Contains(result, "Ollama") {
		t.Error("Ollama card must display provider label")
	}

	// 两根进度条：Monthly 在前，Balance 在后。
	if !strings.Contains(result, "Monthly") || !strings.Contains(result, "Balance") {
		t.Fatalf("Ollama card must render Monthly and Balance progress rows, got %q", result)
	}
	iMonthly := strings.Index(result, "Monthly")
	iBalance := strings.Index(result, "Balance")
	if !(iMonthly >= 0 && iBalance > iMonthly) {
		t.Errorf("Ollama rows must be ordered Monthly then Balance; got %d, %d", iMonthly, iBalance)
	}
	// 进度条本体（宽度百分比）要存在，而不是纯文本数字。
	if !strings.Contains(result, "width:25") || !strings.Contains(result, "width:74") {
		t.Errorf("both rows must render progress bars, got %q", result)
	}
	// 金额挂在 details 上。
	for _, want := range []string{"$15.03", "1266", "$44.97"} {
		if !strings.Contains(result, want) {
			t.Errorf("Ollama card must show wallet detail %q, got %q", want, result)
		}
	}
	// 旧 meter 行必须消失。
	for _, stale := range []string{"Session", "Weekly"} {
		if strings.Contains(result, stale) {
			t.Errorf("Ollama card must not render the retired %q row", stale)
		}
	}
}

// TestOllamaErrorWithReLogin proves Ollama error cards render with the
// "重新登录" action using the shared error action slot.
func TestOllamaErrorWithReLogin(t *testing.T) {
	dto := map[string]any{
		"name":    "ollama-broken",
		"success": false,
		"error":   "Cookie expired",
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "ollama",
		"dto":     dto,
	})

	// Verify error region rendered
	if !strings.Contains(result, `class="qerr"`) {
		t.Error("Ollama error card must have .qerr element")
	}
	if !strings.Contains(result, "Cookie expired") {
		t.Error("Ollama error card must display error message")
	}

	// Verify re-login action rendered
	if !strings.Contains(result, "olLogin") {
		t.Error("Ollama error card must have olLogin action button")
	}
	if !strings.Contains(result, "重新登录") {
		t.Error("Ollama error card must have '重新登录' button text")
	}
}

// TestKimiCardStructure proves Kimi card uses the shared foundation with
// 5h, 7d, and total (Monthly) rows, preserving the Kimi/Code breakdown.
func TestKimiCardStructure(t *testing.T) {
	dto := map[string]any{
		"name":    "kimi-test",
		"success": true,
		"quota": map[string]any{
			"five_hour": map[string]any{"usage_percent": 7.9, "reset_display": "07-31 16:58", "reset_in_sec": 18000},
			"seven_day": map[string]any{"usage_percent": 56.45, "reset_display": "08-04 23:58", "reset_in_sec": 172800},
			"total": map[string]any{
				"total_percent": 11.86,
				"kimi_percent":  0.03,
				"code_percent":  11.83,
				"reset_display": "2026-08-28",
				"reset_in_sec":  1987200,
			},
		},
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "kimi",
		"dto":     dto,
	})

	// Verify card shell structure
	if !strings.Contains(result, `data-prov="kimi"`) {
		t.Error("Kimi card must have data-prov=kimi")
	}
	if !strings.Contains(result, "Kimi Code") {
		t.Error("Kimi card must display provider label")
	}

	// Verify row order: Rolling, Weekly, Monthly
	iRolling := strings.Index(result, "Rolling")
	iWeekly := strings.Index(result, "Weekly")
	iMonthly := strings.Index(result, "Monthly")
	if !(iRolling >= 0 && iWeekly > iRolling && iMonthly > iWeekly) {
		t.Errorf("Kimi rows must be in order Rolling, Weekly, Monthly; got indices %d, %d, %d", iRolling, iWeekly, iMonthly)
	}

	// Verify decimal percentages preserved
	if !strings.Contains(result, "7.9%") {
		t.Error("Kimi Rolling must display 7.9%")
	}
	if !strings.Contains(result, "56.45%") {
		t.Error("Kimi Weekly must display 56.45%")
	}
	if !strings.Contains(result, "11.86%") {
		t.Error("Kimi Monthly must display 11.86%")
	}

	// Verify Kimi/Code breakdown extension
	if !strings.Contains(result, "Kimi 0.03%") {
		t.Error("Kimi card must display 'Kimi 0.03%' breakdown")
	}
	if !strings.Contains(result, "Code 11.83%") {
		t.Error("Kimi card must display 'Code 11.83%' breakdown")
	}

	// Compact duration format verification
	if !strings.Contains(result, "5h") || !strings.Contains(result, "2d") || !strings.Contains(result, "23d") {
		t.Error("Kimi card must use compact duration format (5h, 2d, 23d) from reset_in_sec")
	}
}

// --- Task 1.4: Kimi Percentage Preservation Test ---

// TestKimiPercentagePreservedWithCompactResets proves that specific Kimi
// percentage values remain unchanged while resets switch to compact format.
func TestKimiPercentagePreservedWithCompactResets(t *testing.T) {
	dto := map[string]any{
		"name":    "kimi-test",
		"success": true,
		"quota": map[string]any{
			"five_hour": map[string]any{"usage_percent": 28.21, "reset_display": "07-31 16:58", "reset_in_sec": 18000},
			"seven_day": map[string]any{"usage_percent": 74.86, "reset_display": "08-04 23:58", "reset_in_sec": 172800},
			"total": map[string]any{
				"total_percent": 15.72,
				"kimi_percent":  0.03,
				"code_percent":  15.69,
				"reset_display": "2026-08-28",
				"reset_in_sec":  1987200,
			},
		},
	}

	result := runQuotaCardTest(t, map[string]any{
		"type":    "adapter",
		"adapter": "kimi",
		"dto":     dto,
	})

	// Percentages MUST remain unchanged
	for _, pct := range []string{"28.21%", "74.86%", "15.72%"} {
		if !strings.Contains(result, pct) {
			t.Errorf("Kimi percentage %s must be preserved exactly", pct)
		}
	}

	// Resets MUST use compact format
	for _, reset := range []string{"5h", "2d", "23d"} {
		if !strings.Contains(result, reset) {
			t.Errorf("Kimi reset must use compact format %s", reset)
		}
	}

	// Absolute date strings MUST NOT appear
	for _, absolute := range []string{"07-31 16:58", "08-04 23:58", "2026-08-28"} {
		if strings.Contains(result, absolute) {
			t.Errorf("Kimi card must not display absolute reset %q", absolute)
		}
	}
}
