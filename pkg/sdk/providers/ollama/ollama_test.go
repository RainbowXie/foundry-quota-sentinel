package ollama

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ollamaDashboardFragment 是 /dashboard/usage 的实测形状（数值取自线上）。
func ollamaDashboardFragment() string {
	return `<div id="dashboard-monthly-usage">
  <div><div class="text-sm text-muted">Spent</div>
    <p id="dashboard-usage">$15.03</p></div>
  <div><div class="text-sm text-muted">Requests</div>
    <p id="dashboard-requests">1,266</p></div>
  <div id="dashboard-meter">
    <span class="mb-3 block">Monthly credits refill in 4 weeks</span>
    <span class="flex justify-between gap-4 font-medium"><span>Monthly credits</span><span class="tabular-nums">$44.97</span></span>
    <span class="mt-0.5 block text-neutral-500">Refills to $60 on ` + futureRefillDate() + `.</span>
    <span class="mt-3 flex justify-between gap-4 font-medium"><span>Added credits</span><span id="extra-usage-balance" class="tabular-nums">$0</span></span>
    <span class="mt-3 flex justify-between gap-4 border-t border-neutral-200 pt-2 font-medium"><span>Total</span><span class="tabular-nums">$44.97</span></span>
  </div>
</div>`
}

// futureRefillDate 给出一个未来的 refill 日期，避免测试受时间影响。
func futureRefillDate() string {
	return time.Now().AddDate(0, 1, 0).Format("January 2, 2006")
}

// TestParseOllamaQuotaWallet 断言 dashboard 片段的六个钱包字段与两根进度条。
func TestParseOllamaQuotaWallet(t *testing.T) {
	data, err := ParseOllamaQuota(ollamaDashboardFragment())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if data.Lapsed {
		t.Fatal("a subscribed fragment must not be lapsed")
	}
	if math.Abs(data.Spent-15.03) > 0.001 {
		t.Fatalf("spent = %v", data.Spent)
	}
	if data.Requests != 1266 {
		t.Fatalf("requests = %d", data.Requests)
	}
	if math.Abs(data.RefillCap-60) > 0.001 {
		t.Fatalf("refill cap = %v", data.RefillCap)
	}
	if math.Abs(data.Total-44.97) > 0.001 {
		t.Fatalf("total = %v", data.Total)
	}
	if math.Abs(data.Added) > 0.001 {
		t.Fatalf("added = %v", data.Added)
	}
	if data.Monthly == nil {
		t.Fatalf("the monthly progress row must exist: %#v", data)
	}
	if math.Abs(data.Remaining-44.97) > 0.001 {
		t.Fatalf("remaining = %v", data.Remaining)
	}
	if math.Abs(data.Monthly.UsagePercent-25.05) > 0.01 {
		t.Fatalf("monthly used percent = %v, want ~25.05", data.Monthly.UsagePercent)
	}
	if data.Monthly.ResetInSec <= 0 || data.Monthly.ResetDisplay == "" {
		t.Fatalf("monthly reset must derive from the refill date: %#v", data.Monthly)
	}
	// 只有一根进度条：余额不是第二根条，而是 Remaining 金额。
	if data.Monthly == nil {
		t.Fatalf("the monthly row must be the only progress row: %#v", data)
	}
}

// TestParseOllamaQuotaLapsedWithoutCredits 证明没有月度额度块就是"没有订阅"。
func TestParseOllamaQuotaLapsedWithoutCredits(t *testing.T) {
	fragment := `<div><p id="dashboard-usage">$0</p><p id="dashboard-requests">0</p></div>`
	data, err := ParseOllamaQuota(fragment)
	if err != nil {
		t.Fatalf("a fragment without credits must be a state, got %v", err)
	}
	if !data.Lapsed {
		t.Fatal("missing monthly credits must be treated as lapsed")
	}
	if data.Monthly != nil {
		t.Fatalf("lapsed must not carry a progress row: %#v", data)
	}
}

// TestParseOllamaQuotaRejectsBrokenNumbers 证明有块但数字坏了是错误，不是 lapsed。
func TestParseOllamaQuotaRejectsBrokenNumbers(t *testing.T) {
	broken := `<p id="dashboard-usage">n/a</p><p id="dashboard-requests">x</p>` +
		`<span>Monthly credits</span><span class="tabular-nums">$oops</span>` +
		`<span>Refills to $60 on ` + futureRefillDate() + `.</span>` +
		`<span>Total</span><span class="tabular-nums">$1</span>`
	if _, err := ParseOllamaQuota(broken); err == nil {
		t.Fatal("unparseable amounts must error instead of reporting lapsed")
	}
}

// TestParseOllamaQuotaSingleRowIsMonthly 证明只产出一根进度条（月度额度），
// 余额通过 Remaining/Total 暴露而不是第二根条。
func TestParseOllamaQuotaSingleRowIsMonthly(t *testing.T) {
	fragment := `<span>Monthly credits</span><span>$60</span>` +
		`<span>Refills to $60 on ` + futureRefillDate() + `.</span>` +
		`<span>Added credits</span><span>$30</span>` +
		`<span>Total</span><span>$90</span>`
	data, err := ParseOllamaQuota(fragment)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if data.Monthly == nil || data.Monthly.UsagePercent != 0 {
		t.Fatalf("monthly row = %#v, want 0%% used", data.Monthly)
	}
	if math.Abs(data.Total-90) > 0.001 || math.Abs(data.Added-30) > 0.001 {
		t.Fatalf("wallet figures = total %v added %v", data.Total, data.Added)
	}
}

// TestOllamaQuerierReadsDashboardFragment 证明抓取走 /dashboard/usage 并带登录态。
func TestOllamaQuerierReadsDashboardFragment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dashboard/usage" {
			t.Fatalf("path = %q, want /dashboard/usage", r.URL.Path)
		}
		if got := r.Header.Get("Cookie"); got != "__Secure-session=valid" {
			t.Fatalf("Cookie = %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "Ollama login browser" {
			t.Fatalf("User-Agent = %q", got)
		}
		_, _ = fmt.Fprint(w, ollamaDashboardFragment())
	}))
	defer srv.Close()

	q := &OllamaQuerier{Cookie: "__Secure-session=valid", UserAgent: "Ollama login browser",
		BaseURL: srv.URL, Client: srv.Client()}
	data, err := q.FetchQuota()
	if err != nil {
		t.Fatalf("FetchQuota: %v", err)
	}
	if data.Monthly == nil || math.Abs(data.Spent-15.03) > 0.001 {
		t.Fatalf("quota = %#v", data)
	}
}

// TestOllamaQuerierReportsUnauthorized 证明 401 是错误而不是 lapsed。
func TestOllamaQuerierReportsUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("unauthorized"))
	}))
	defer srv.Close()
	q := &OllamaQuerier{Cookie: "c", BaseURL: srv.URL, Client: srv.Client()}
	if _, err := q.FetchQuota(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("401 must surface as an error, got %v", err)
	}
}
