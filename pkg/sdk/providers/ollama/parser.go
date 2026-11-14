package ollama

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// dashboard 片段里三个大数字带固定 id。
	ollamaSpentRE    = regexp.MustCompile(`(?is)id="dashboard-usage"[^>]*>([^<]+)<`)
	ollamaRequestsRE = regexp.MustCompile(`(?is)id="dashboard-requests"[^>]*>([^<]+)<`)
	// credits 块：Monthly credits 剩余、refill 上限与日期、added、total。
	ollamaMonthlyRE = regexp.MustCompile(`(?is)<span>\s*Monthly credits\s*</span>\s*<span[^>]*>\s*\$([0-9][0-9,]*\.?[0-9]*)\s*<`)
	ollamaRefillRE  = regexp.MustCompile(`(?is)Refills to \$([0-9][0-9,]*\.?[0-9]*) on ([^.]+)\.`)
	ollamaAddedRE   = regexp.MustCompile(`(?is)<span>\s*Added credits\s*</span>\s*<span[^>]*>\s*\$([0-9][0-9,]*\.?[0-9]*)\s*<`)
	ollamaTotalRE   = regexp.MustCompile(`(?is)>\s*Total\s*</span>\s*<span[^>]*>\s*\$([0-9][0-9,]*\.?[0-9]*)\s*<`)
)

// ParseOllamaQuota 解析 dashboard 的 `/dashboard/usage` 片段（服务端渲染的 HTMX 片段）。
//
// 实测片段要点：
//
//	<p id="dashboard-usage">$15.03</p>
//	<p id="dashboard-requests">1,266</p>
//	<span>Monthly credits</span><span class="tabular-nums">$44.97</span>
//	Refills to $60 on December 13, 2026. …
//	<span>Added credits</span><span id="extra-usage-balance">$0</span>
//	<span>Total</span><span class="tabular-nums">$44.97</span>
func ParseOllamaQuota(fragment string) (*QuotaData, error) {
	now := time.Now()
	data := &QuotaData{FetchedAt: now}

	if m := ollamaSpentRE.FindStringSubmatch(fragment); m != nil {
		v, err := parseOllamaAmount(m[1])
		if err != nil {
			return nil, fmt.Errorf("ollama 本月花费解析失败: %w", err)
		}
		data.Spent = v
	}
	if m := ollamaRequestsRE.FindStringSubmatch(fragment); m != nil {
		v, err := parseOllamaCount(m[1])
		if err != nil {
			return nil, fmt.Errorf("ollama 请求数解析失败: %w", err)
		}
		data.Requests = v
	}

	monthlyMatch := ollamaMonthlyRE.FindStringSubmatch(fragment)
	refillMatch := ollamaRefillRE.FindStringSubmatch(fragment)
	if monthlyMatch == nil || refillMatch == nil {
		// 片段里没有月度额度块：这是"没有订阅"的状态，不是抓取失败。
		data.Lapsed = true
		return data, nil
	}

	remaining, err := parseOllamaAmount(monthlyMatch[1])
	if err != nil {
		return nil, fmt.Errorf("ollama 月度额度解析失败: %w", err)
	}
	cap, err := parseOllamaAmount(refillMatch[1])
	if err != nil || cap <= 0 {
		return nil, fmt.Errorf("ollama 月度额度上限非法: %q", refillMatch[1])
	}
	data.RefillCap = cap

	refillAt, rerr := parseOllamaRefillDate(strings.TrimSpace(refillMatch[2]))
	resetInSec := 0
	if rerr == nil {
		if s := int(refillAt.Sub(now).Seconds()); s > 0 {
			resetInSec = s
		}
	}
	used := cap - remaining
	if used < 0 {
		used = 0
	}
	data.Monthly = &QuotaUsage{
		Status:       "active",
		UsagePercent: clampPercent(used / cap * 100),
		ResetInSec:   resetInSec,
		ResetDisplay: formatOllamaDuration(resetInSec),
	}

	total := remaining
	if m := ollamaTotalRE.FindStringSubmatch(fragment); m != nil {
		if v, err := parseOllamaAmount(m[1]); err == nil {
			total = v
		}
	}
	if m := ollamaAddedRE.FindStringSubmatch(fragment); m != nil {
		if v, err := parseOllamaAmount(m[1]); err == nil {
			data.Added = v
		}
	}
	data.Total = total
	data.Balance = &QuotaUsage{
		Status:       "active",
		UsagePercent: clampPercent(total / cap * 100),
		ResetInSec:   resetInSec,
		ResetDisplay: formatOllamaDuration(resetInSec),
	}
	return data, nil
}

// parseOllamaAmount 解析 `$15.03` / `1,266.50` 这类金额文本。
func parseOllamaAmount(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, fmt.Errorf("金额非法: %q", raw)
	}
	return v, nil
}

// parseOllamaCount 解析 `1,266` 这类请求数文本。
func parseOllamaCount(raw string) (int64, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, fmt.Errorf("计数非法: %q", raw)
	}
	return v, nil
}

// parseOllamaRefillDate 解析 `December 13, 2026`。
func parseOllamaRefillDate(raw string) (time.Time, error) {
	return time.ParseInLocation("January 2, 2006", raw, time.Local)
}

func clampPercent(p float64) float64 {
	if math.IsNaN(p) || p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// formatOllamaDuration 把剩余秒数压成 `12d` / `3h` 这样的紧凑展示。
func formatOllamaDuration(seconds int) string {
	if seconds < 60 {
		return "0m"
	}
	if seconds < 3600 {
		return strconv.Itoa(seconds/60) + "m"
	}
	if seconds < 86400 {
		return strconv.Itoa(seconds/3600) + "h"
	}
	return strconv.Itoa(seconds/86400) + "d"
}
