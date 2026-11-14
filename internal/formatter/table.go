package formatter

import (
	"fmt"
	"strings"

	"foundry-quota-sentinel/pkg/sdk/providers/commandcode"
	"foundry-quota-sentinel/pkg/sdk/providers/deepseek"
	"foundry-quota-sentinel/pkg/sdk/providers/kimi"
	"foundry-quota-sentinel/pkg/sdk/providers/ollama"
	"foundry-quota-sentinel/pkg/sdk/providers/opencode"
)

// FormatOpenCodeTable 将 OpenCode 原生 QuotaData 格式化为终端展示表格。
func FormatOpenCodeTable(data *opencode.QuotaData) string {
	var sb strings.Builder
	sb.WriteString("\n========================================\n")
	sb.WriteString("  OpenCode Go 套餐额度\n")
	sb.WriteString("  (涵盖所有通过套餐使用的模型)\n")
	sb.WriteString("----------------------------------------\n")
	if data.Lapsed {
		// 与 Web 卡片（sidebar.html .qlapse）保持对齐：
		// 订阅失效时不展示假的 0% 进度条或 0s 重置倒计时，明确标示订阅状态。
		sb.WriteString("  OpenCode Go 订阅已失效\n")
		sb.WriteString("========================================\n")
		sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
		return sb.String()
	}
	sb.WriteString(fmt.Sprintf("  Rolling: %s  reset in %s\n", ProgressBar(data.Rolling.UsagePercent, 18), data.Rolling.ResetDisplay))
	sb.WriteString(fmt.Sprintf("  Weekly:  %s  reset in %s\n", ProgressBar(data.Weekly.UsagePercent, 18), data.Weekly.ResetDisplay))
	if data.Monthly != nil {
		sb.WriteString(fmt.Sprintf("  Monthly: %s  reset in %s\n", ProgressBar(data.Monthly.UsagePercent, 18), data.Monthly.ResetDisplay))
	} else {
		// Monthly 为空只表示上游没有给出月窗口（v2 的 meters.month 可缺省，旧版 unlimited 也折叠为 nil），
		// 并不等于“无限额度”，因此不能替上游做这个正向断言。
		sb.WriteString("  Monthly: 未提供/无月窗口\n")
	}
	sb.WriteString("========================================\n")
	sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
	return sb.String()
}

// FormatDeepSeekBalanceTable 将 DeepSeek 原生 BalanceData 格式化为终端展示文本。
func FormatDeepSeekBalanceTable(data *deepseek.BalanceData, sym string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\nDeepSeek 账户余额: %s%.2f (%s)\n", sym, data.TotalBalance, data.Currency))
	if data.GrantedBalance > 0 {
		sb.WriteString(fmt.Sprintf("  赠送余额:      %s%.2f\n", sym, data.GrantedBalance))
	}
	if data.ToppedUpBalance > 0 {
		sb.WriteString(fmt.Sprintf("  充值余额:      %s%.2f\n", sym, data.ToppedUpBalance))
	}
	sb.WriteString("\n(此为 DeepSeek 独立账户余额，与 OpenCode Go 套餐无关)\n")
	return sb.String()
}

// FormatKimiTable 将 Kimi 原生 KimiQuotaData 格式化为终端展示表格。
func FormatKimiTable(accountName string, data *kimi.KimiQuotaData) string {
	var sb strings.Builder
	sb.WriteString("\n========================================\n")
	sb.WriteString(fmt.Sprintf("  Kimi Code 账户 %q\n", accountName))
	sb.WriteString("----------------------------------------\n")
	sb.WriteString(fmt.Sprintf("  总使用量:   %s  (Kimi %s / Code %s)  reset %s\n",
		kimi.FormatKimiPercent(data.Total.TotalPercent),
		kimi.FormatKimiPercent(data.Total.KimiPercent),
		kimi.FormatKimiPercent(data.Total.CodePercent),
		data.Total.ResetDisplay))
	sb.WriteString(fmt.Sprintf("  5 小时用量 · Code: %s  reset %s\n",
		kimi.FormatKimiPercent(data.FiveHour.UsagePercent),
		data.FiveHour.ResetDisplay))
	sb.WriteString(fmt.Sprintf("  7 天用量 · Code:   %s  reset %s\n",
		kimi.FormatKimiPercent(data.SevenDay.UsagePercent),
		data.SevenDay.ResetDisplay))
	sb.WriteString("========================================\n")
	sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
	return sb.String()
}

// FormatCommandCodeTable 将 CommandCode 原生 QuotaData 格式化为终端展示表格。
func FormatCommandCodeTable(accountName string, data *commandcode.QuotaData) string {
	var sb strings.Builder
	sb.WriteString("\n========================================\n")
	sb.WriteString(fmt.Sprintf("  CommandCode 账户 %q\n", accountName))
	sb.WriteString("----------------------------------------\n")
	if data.Lapsed {
		// 订阅失效不是抓取失败：不要打印 0% 进度条冒充"额度充足"。
		sb.WriteString("  CommandCode 订阅已失效\n")
		sb.WriteString("========================================\n")
		sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
		return sb.String()
	}
	sb.WriteString(fmt.Sprintf("  5 小时用量: %s  reset in %s\n", ProgressBar(data.Rolling.UsagePercent, 18), data.Rolling.ResetDisplay))
	sb.WriteString(fmt.Sprintf("  周用量:     %s  reset in %s\n", ProgressBar(data.Weekly.UsagePercent, 18), data.Weekly.ResetDisplay))
	if data.Monthly != nil {
		sb.WriteString(fmt.Sprintf("  月用量:     %s  reset in %s\n", ProgressBar(data.Monthly.UsagePercent, 18), data.Monthly.ResetDisplay))
	} else {
		sb.WriteString("  月用量:     无限额度\n")
	}
	sb.WriteString("========================================\n")
	sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
	return sb.String()
}

// FormatOllamaTable 将 Ollama 原生 QuotaData 格式化为终端展示表格。
func FormatOllamaTable(accountName string, data *ollama.QuotaData) string {
	var sb strings.Builder
	sb.WriteString("\n========================================\n")
	sb.WriteString(fmt.Sprintf("  Ollama 账户 %q\n", accountName))
	sb.WriteString("----------------------------------------\n")
	if data.Lapsed {
		// 没有订阅就没有额度条，不打印 0% 进度条冒充"额度充足"。
		sb.WriteString("  Ollama 订阅已失效\n")
		sb.WriteString("========================================\n")
		sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
		return sb.String()
	}
	if data.Monthly != nil {
		sb.WriteString(fmt.Sprintf("  Monthly: %s  reset in %s\n", ProgressBar(data.Monthly.UsagePercent, 18), data.Monthly.ResetDisplay))
		sb.WriteString(fmt.Sprintf("           本月花费 $%.2f · %d 次请求\n", data.Spent, data.Requests))
	}
	if data.Balance != nil {
		sb.WriteString(fmt.Sprintf("  Balance: %s  余额 $%.2f / 上限 $%.2f\n", ProgressBar(data.Balance.UsagePercent, 18), data.Total, data.RefillCap))
	}
	sb.WriteString("========================================\n")
	sb.WriteString(fmt.Sprintf("\n查询时间: %s\n", data.FetchedAt.Format("2006-01-02 15:04:05")))
	return sb.String()
}
