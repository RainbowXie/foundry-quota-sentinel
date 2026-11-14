package ollama

import (
	"time"
)

// QuotaUsage 表示单个配额用量指标。
// UsagePercent 采用 float64 保留精度，ResetInSec 为重置剩余秒数，ResetDisplay 为格式化后的紧凑时间展示。
type QuotaUsage struct {
	Status       string  `json:"status"`
	UsagePercent float64 `json:"usage_percent"`
	ResetInSec   int     `json:"reset_in_sec"`
	ResetDisplay string  `json:"reset_display"`
}

// QuotaData 是 Ollama 账户的配额领域模型。
//
// Ollama 已把用量改成钱包制：dashboard 的 `/dashboard/usage` 片段给出本月花费、
// 请求数、月度额度（已用/上限/下次 refill）与钱包余额。旧版的 Session/Weekly
// 百分比 meter 已从页面下线，因此这里不再有 Rolling/Weekly 两个窗口。
type QuotaData struct {
	// Monthly 是月度额度：UsagePercent = (refillCap - remaining) / refillCap，
	// ResetInSec/ResetDisplay 取自下一次 refill 日期。
	Monthly *QuotaUsage `json:"monthly,omitempty"`
	// Spent 是本月花费（美元），Requests 是本月请求数。
	Spent    float64 `json:"spent,omitempty"`
	Requests int64   `json:"requests,omitempty"`
	// Remaining 是月度额度剩余（美元），RefillCap 是 refill 后的上限，
	// Total 是当前总余额（剩余 + added credits），Added 是其中充值部分。
	Remaining float64 `json:"remaining,omitempty"`
	RefillCap float64 `json:"refill_cap,omitempty"`
	Total     float64 `json:"total,omitempty"`
	Added     float64 `json:"added,omitempty"`
	// Lapsed 表示账户没有订阅（片段里没有月度额度块）。
	Lapsed    bool      `json:"lapsed,omitempty"`
	FetchedAt time.Time `json:"fetched_at"`
}
