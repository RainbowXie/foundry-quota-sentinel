package kimi

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func kimiResetAt(now time.Time, dur time.Duration) string {
	return now.Add(dur).UTC().Format(time.RFC3339Nano)
}

func kimiMeterFixture(ratio any, reset string) string {
	m := map[string]any{}
	if ratio != nil {
		m["ratio"] = ratio
	}
	m["enabled"] = true
	if reset != "" {
		m["resetTime"] = reset
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func kimiStatsFixture(now time.Time, totalRatio, codeRatio any, totalReset string, fiveHourRatio any, fiveHourReset string) string {
	sb := map[string]any{}
	if totalRatio != nil {
		sb["amountUsedRatio"] = totalRatio
	}
	if codeRatio != nil {
		sb["kimiCodeUsedRatio"] = codeRatio
	}
	if totalReset != "" {
		sb["expireTime"] = totalReset
	}
	sb["type"] = "SUBSCRIPTION"
	sbJSON, _ := json.Marshal(sb)
	return `{"ratelimitCode5h":` + kimiMeterFixture(fiveHourRatio, fiveHourReset) + `,"subscriptionBalance":` + string(sbJSON) + `}`
}

func kimiStatsFixtureWith7d(now time.Time, totalRatio, codeRatio any, totalReset string, fiveHourRatio any, fiveHourReset string, sevenDayRatio any, sevenDayReset string) string {
	base := kimiStatsFixture(now, totalRatio, codeRatio, totalReset, fiveHourRatio, fiveHourReset)
	return `{"ratelimitCode7d":` + kimiMeterFixture(sevenDayRatio, sevenDayReset) + `,` + strings.TrimPrefix(base, "{")
}

func kimiNow() time.Time {
	return time.Date(2026, 7, 29, 16, 0, 0, 0, time.UTC)
}

func TestParseKimiQuotaAcceptsGroupedValuesWithout7d(t *testing.T) {
	now := kimiNow()
	body := kimiStatsFixture(now, 0.0219, 0.0199, kimiResetAt(now, 30*24*time.Hour), nil, kimiResetAt(now, 5*time.Hour))
	got, err := ParseKimiQuota(body, now)
	if err != nil {
		t.Fatalf("ParseKimiQuota: %v", err)
	}
	approx := func(a, b float64) bool { return math.Abs(a-b) < 0.001 }
	if !approx(got.Total.TotalPercent, 2.19) {
		t.Errorf("total = %v, want 2.19", got.Total.TotalPercent)
	}
	if !approx(got.Total.CodePercent, 1.99) {
		t.Errorf("code = %v, want 1.99", got.Total.CodePercent)
	}
	if !approx(got.Total.KimiPercent, 0.20) {
		t.Errorf("kimi = %v, want 0.20", got.Total.KimiPercent)
	}
	if got.FiveHour.UsagePercent != 0 {
		t.Errorf("5h = %v, want 0", got.FiveHour.UsagePercent)
	}
}

func TestParseKimiQuotaIgnoresStale7dField(t *testing.T) {
	now := kimiNow()
	body := kimiStatsFixtureWith7d(now, 0.0219, 0.0199, kimiResetAt(now, 30*24*time.Hour), 0.25, kimiResetAt(now, 5*time.Hour), 0.1042, kimiResetAt(now, 7*24*time.Hour))
	got, err := ParseKimiQuota(body, now)
	if err != nil {
		t.Fatalf("ParseKimiQuota with stale 7d field: %v", err)
	}
	if got.Total.TotalPercent != 2.19 || got.FiveHour.UsagePercent != 25 {
		t.Fatalf("parsed metrics = %#v, want total 2.19 and 5h 25", got)
	}
}

func TestFormatKimiPercent(t *testing.T) {
	tests := []struct {
		val  float64
		want string
	}{
		{0, "0%"},
		{2.19, "2.19%"},
		{10.4, "10.4%"},
		{100, "100%"},
	}
	for _, tt := range tests {
		if got := FormatKimiPercent(tt.val); got != tt.want {
			t.Errorf("FormatKimiPercent(%v) = %q, want %q", tt.val, got, tt.want)
		}
	}
}

func TestParseKimiQuotaRejectsMalformed(t *testing.T) {
	now := kimiNow()
	valid5h := kimiMeterFixture(nil, kimiResetAt(now, 5*time.Hour))
	validBalance := `"subscriptionBalance":{"amountUsedRatio":0.10,"kimiCodeUsedRatio":0.05,"expireTime":"` + kimiResetAt(now, 30*24*time.Hour) + `"}`
	tests := []struct {
		name string
		body string
	}{
		{name: "empty", body: ""},
		{name: "not json", body: "not json"},
		{name: "connect error", body: `{"code":"unauthenticated"}`},
		{name: "missing 5h", body: `{` + validBalance + `}`},
		{name: "missing subscriptionBalance", body: `{"ratelimitCode5h":` + valid5h + `}`},
		{name: "total kimi negative", body: kimiStatsFixture(now, 0.01, 0.02, kimiResetAt(now, 30*24*time.Hour), nil, kimiResetAt(now, 5*time.Hour))},
		{name: "expired reset", body: kimiStatsFixture(now, 0.10, 0.05, kimiResetAt(now, -1*time.Hour), nil, kimiResetAt(now, 5*time.Hour))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseKimiQuota(tt.body, now)
			if err == nil {
				t.Fatalf("expected error for %q, got %+v", tt.name, got)
			}
		})
	}
}
