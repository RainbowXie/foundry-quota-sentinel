package web

import (
	"strings"
	"testing"
)

// requestsContaining 按完整 URL（含 query）计数：startsOf 会丢掉 query，
// 而新增账户与重登录的区别恰恰在 query 上（request= 还是 name=）。
// addAccountPlaceholder 与 sidebar.html 的 addAccountPlaceholder 保持一致。
const addAccountPlaceholder = "新账户"

func requestsContaining(obs schedulerObservation, sub string) int {
	n := 0
	for _, r := range obs.Requests {
		if strings.Contains(r.URL, sub) {
			n++
		}
	}
	return n
}

func lastContainerHTML(obs schedulerObservation, id string) string {
	var last string
	for _, w := range obs.ContainerWrites {
		if w.ID == id {
			last = w.HTML
		}
	}
	return last
}

// reloginFixture 喂一次初始填充：CC 正常、DD 正常。
func reloginInitialFill(percentCC int) []schedulerStep {
	return []schedulerStep{
		{Op: "advance", Ms: 0},
		{Op: "resolve", URL: "api/commandcode", Data: map[string]any{
			"success": true,
			"data": []map[string]any{
				{"name": "CC", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": percentCC, "reset_in_sec": 600},
				}},
				{"name": "DD", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 20, "reset_in_sec": 600},
				}},
			},
		}},
		{Op: "advance", Ms: 0},
	}
}

// TestReloginKeepsBusyCardAcrossPeriodicRefresh 证明进行中账户不被旧凭据的
// 周期填充覆盖，而同 provider 其它账户照常更新。
func TestReloginKeepsBusyCardAcrossPeriodicRefresh(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login"},
		schedulerStep{Op: "advance", Ms: 0},
		// 30s 周期刷新：用旧凭据重新填充两个账户。
		schedulerStep{Op: "advance", Ms: 30000},
	)
	obs := runSchedulerScenario(t, steps)
	// 只检查"点击之后"的写入：先定位第一张 CC 进行中卡片，再断言其后
	// 再也没有 CC 的真实卡片（初始填充渲染真实卡片是合法的）。
	busyAt := -1
	for i, w := range obs.ContainerWrites {
		if w.ID == "commandCodeCards" && strings.Contains(w.HTML, `data-name="CC"`) &&
			strings.Contains(w.HTML, "qspin") {
			busyAt = i
			break
		}
	}
	if busyAt < 0 {
		t.Fatal("clicking re-login must paint an in-flight CC card")
	}
	for _, w := range obs.ContainerWrites[busyAt:] {
		if w.ID != "commandCodeCards" {
			continue
		}
		if strings.Contains(w.HTML, `data-name="CC"`) && !strings.Contains(w.HTML, "qspin") {
			t.Fatalf("in-flight account repainted with credential-derived data, html = %q", w.HTML)
		}
	}
}

// TestReloginFailureShowsReasonAndAction 证明作业失败时卡片显示失败原因并保留重新登录。
func TestReloginFailureShowsReasonAndAction(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login"},
		schedulerStep{Op: "advance", Ms: 1000},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login/status", Data: map[string]any{
			"success": true,
			"data":    map[string]any{"state": "failed", "reason": "凭证验证失败"},
		}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)
	last := lastContainerHTML(obs, "commandCodeCards")
	if !strings.Contains(last, "凭证验证失败") {
		t.Fatalf("failed job must surface its reason, html = %q", last)
	}
	if !strings.Contains(last, "ccLogin") {
		t.Fatalf("failed job must keep the re-login action, html = %q", last)
	}
	if strings.Contains(last, "qspin") {
		t.Fatalf("failed job must leave the loading state, html = %q", last)
	}
}

// TestReloginDuplicateClickStartsOneLogin 证明重复点击不会起第二个登录流程。
func TestReloginDuplicateClickStartsOneLogin(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)
	if n := len(startsOf(obs, "/api/commandcode/login")); n != 1 {
		t.Fatalf("duplicate click must not start a second login, got %d", n)
	}
}

// TestReloginStartFailureConvergesImmediately 证明登录无法启动时立即收敛并显示原因。
func TestReloginStartFailureConvergesImmediately(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login", Data: map[string]any{
			"success": false,
			"error":   "无法启动登录：exec denied",
		}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)
	last := lastContainerHTML(obs, "commandCodeCards")
	if !strings.Contains(last, "exec denied") {
		t.Fatalf("start failure must surface its reason, html = %q", last)
	}
	if strings.Contains(last, "qspin") {
		t.Fatalf("start failure must not leave a spinner, html = %q", last)
	}
	// 没有作业轮询：启动失败不该继续打状态端点。
	if n := len(startsOf(obs, "/api/commandcode/login/status")); n != 0 {
		t.Fatalf("start failure must not poll the status endpoint, got %d", n)
	}
}

// TestReloginOtherAccountsStillUpdate 证明一个账户在进行中时，同 provider 的
// 其它账户仍然照常刷新（抑制只作用于该账户）。
func TestReloginOtherAccountsStillUpdate(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login"},
		schedulerStep{Op: "advance", Ms: 30000},
		// 先解掉登录状态轮询（它的 URL 也含 api/commandcode），保持作业 running。
		schedulerStep{Op: "resolve", URL: "api/commandcode/login/status", Data: map[string]any{
			"success": true,
			"data":    map[string]any{"state": "running"},
		}},
		schedulerStep{Op: "advance", Ms: 0},
		// 周期填充落地：DD 涨到 77%，CC 仍是旧凭据的数据但必须被抑制。
		schedulerStep{Op: "resolve", URL: "api/commandcode", Data: map[string]any{
			"success": true,
			"data": []map[string]any{
				{"name": "CC", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 13, "reset_in_sec": 600},
				}},
				{"name": "DD", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 77, "reset_in_sec": 600},
				}},
			},
		}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)
	last := lastContainerHTML(obs, "commandCodeCards")
	if !strings.Contains(last, "77") {
		t.Fatalf("other accounts must keep updating during a re-login, html = %q", last)
	}
	if !strings.Contains(last, `data-name="CC"`) || !strings.Contains(last, "qspin") {
		t.Fatalf("in-flight account must stay in the loading state, html = %q", last)
	}
}

// TestReloginNewAccountShowsInflightShell 证明新增账户（还不在账户列表里）也会
// 立刻出现进行中壳卡片。
func TestReloginNewAccountShowsInflightShell(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"BRANDNEW"}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)
	last := lastContainerHTML(obs, "commandCodeCards")
	if !strings.Contains(last, `data-name="BRANDNEW"`) {
		t.Fatalf("a brand new account must get an in-flight shell, html = %q", last)
	}
	if !strings.Contains(last, "qspin") {
		t.Fatalf("the new account shell must carry the spinner, html = %q", last)
	}
}

// TestReloginWaitBoundConverges 证明状态轮询有上限：超过上限后卡片收敛为可重试，
// 而不是无限转圈。
func TestReloginWaitBoundConverges(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		// 把上限压到 2 次，便于用假时钟走完超时分支。
		schedulerStep{Op: "set", Name: "RELOGIN_MAX_TICKS", Value: 2},
		schedulerStep{Op: "call", Fn: "ccDoLogin", Args: []any{"CC"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login"},
	)
	for i := 0; i < 3; i++ {
		// resolveAll 返回 {success:true,data:[]} —— 没有终态，等价于 running。
		steps = append(steps,
			schedulerStep{Op: "advance", Ms: 1000},
			schedulerStep{Op: "resolveAll"},
			schedulerStep{Op: "advance", Ms: 0},
		)
	}
	obs := runSchedulerScenario(t, steps)
	last := lastContainerHTML(obs, "commandCodeCards")
	if !strings.Contains(last, "登录未完成") {
		t.Fatalf("wait bound must converge to a retryable state, html = %q", last)
	}
	if !strings.Contains(last, "ccLogin") {
		t.Fatalf("retryable state must keep the re-login action, html = %q", last)
	}
}

// TestAddAccountUsesRequestAndPlaceholder 证明"添加账户"不要求名字：登录用客户端
// 生成的 request 标识，卡片先显示中性占位，成功后换成推导出的账户名。
func TestAddAccountUsesRequestAndPlaceholder(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "addAccount", Args: []any{"commandcode"}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)

	// 登录请求必须带 request 而不是 name。
	if n := requestsContaining(obs, "/api/commandcode/login?request="); n != 1 {
		t.Fatalf("add-account login must carry a request id, got %d", n)
	}
	if n := requestsContaining(obs, "/api/commandcode/login?name="); n != 0 {
		t.Fatalf("add-account login must not send a name, got %d", n)
	}

	var inFlight string
	for _, w := range obs.ContainerWrites {
		if w.ID == "commandCodeCards" && strings.Contains(w.HTML, "qspin") {
			inFlight = w.HTML
		}
	}
	if !strings.Contains(inFlight, `data-name="新账户"`) {
		t.Fatalf("in-flight card must use the neutral placeholder, html = %q", inFlight)
	}
}

// TestAddAccountConvergesToDerivedName 证明作业成功回传 accountName 后，卡片被
// 刷新成真实账户（不再有占位卡片）。
func TestAddAccountConvergesToDerivedName(t *testing.T) {
	steps := reloginInitialFill(13)
	steps = append(steps,
		schedulerStep{Op: "call", Fn: "addAccount", Args: []any{"commandcode"}},
		schedulerStep{Op: "advance", Ms: 0},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login"},
		schedulerStep{Op: "advance", Ms: 1000},
		schedulerStep{Op: "resolve", URL: "api/commandcode/login/status", Data: map[string]any{
			"success": true,
			"data":    map[string]any{"state": "succeeded", "accountName": "cmdweilan@yahoo.com"},
		}},
		schedulerStep{Op: "advance", Ms: 0},
		// 收敛后立即刷新：返回带新账户的列表。
		schedulerStep{Op: "resolve", URL: "api/commandcode", Data: map[string]any{
			"success": true,
			"data": []map[string]any{
				{"name": "cmdweilan@yahoo.com", "success": true, "quota": map[string]any{
					"rolling": map[string]any{"status": "ok", "usage_percent": 42, "reset_in_sec": 600},
				}},
			},
		}},
		schedulerStep{Op: "advance", Ms: 0},
	)
	obs := runSchedulerScenario(t, steps)

	last := lastContainerHTML(obs, "commandCodeCards")
	if !strings.Contains(last, `data-name="cmdweilan@yahoo.com"`) {
		t.Fatalf("card must converge to the derived name, html = %q", last)
	}
	if strings.Contains(last, "新账户") || strings.Contains(last, "qspin") {
		t.Fatalf("placeholder must be gone after success, html = %q", last)
	}
}

// TestSidebarAddAccountSkipsNameInput 证明选了可推导身份的 provider 后不再出现
// 名字输入这一步（结构与调用顺序断言）。
func TestSidebarAddAccountSkipsNameInput(t *testing.T) {
	html, err := webAssets.ReadFile("static/sidebar.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		"needsName: false",
		"if (p.needsName === false) {",
		"addAccount(p.type)",
		"function addAccount(provider)",
		"ADD_ACCOUNT_PLACEHOLDER",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("sidebar missing %q (single-step add flow)", want)
		}
	}
	// 选择分支必须先 closeModal 再拉起登录，避免留下半开的对话框。
	idx := strings.Index(s, "if (p.needsName === false) {")
	if idx < 0 {
		t.Fatal("needsName branch missing")
	}
	block := s[idx : idx+220]
	if strings.Index(block, "closeModal()") > strings.Index(block, "addAccount(") {
		t.Fatalf("modal must close before starting the login, block = %q", block)
	}
}

// TestAddAccountCancelLeavesNoCard 证明添加账户被取消（登录浏览器被关闭）时
// 不留下任何卡片：占位消失，也不出现错误卡片。
func TestAddAccountCancelLeavesNoCard(t *testing.T) {
	t.Run("启动后作业失败", func(t *testing.T) {
		steps := reloginInitialFill(13)
		steps = append(steps,
			schedulerStep{Op: "call", Fn: "addAccount", Args: []any{"commandcode"}},
			schedulerStep{Op: "advance", Ms: 0},
			schedulerStep{Op: "resolve", URL: "api/commandcode/login"},
			schedulerStep{Op: "advance", Ms: 1000},
			// 用户关掉浏览器：子进程退出，作业失败。
			schedulerStep{Op: "resolve", URL: "api/commandcode/login/status", Data: map[string]any{
				"success": true,
				"data": map[string]any{
					"state":  "failed",
					"reason": "连接 OpenCode 登录浏览器失败: 登录浏览器已关闭",
				},
			}},
			schedulerStep{Op: "advance", Ms: 0},
		)
		obs := runSchedulerScenario(t, steps)
		last := lastContainerHTML(obs, "commandCodeCards")
		if strings.Contains(last, addAccountPlaceholder) || strings.Contains(last, "qspin") {
			t.Fatalf("the placeholder must disappear after a cancelled add, html = %q", last)
		}
		if strings.Contains(last, "登录浏览器已关闭") {
			t.Fatalf("a cancelled add must not render an error card, html = %q", last)
		}
		// 既有账户不受影响。
		if !strings.Contains(last, `data-name="CC"`) || !strings.Contains(last, `data-name="DD"`) {
			t.Fatalf("existing accounts must stay intact, html = %q", last)
		}
	})

	t.Run("登录无法启动", func(t *testing.T) {
		steps := reloginInitialFill(13)
		steps = append(steps,
			schedulerStep{Op: "call", Fn: "addAccount", Args: []any{"commandcode"}},
			schedulerStep{Op: "advance", Ms: 0},
			schedulerStep{Op: "resolve", URL: "api/commandcode/login", Data: map[string]any{
				"success": false,
				"error":   "无法启动登录",
			}},
			schedulerStep{Op: "advance", Ms: 0},
		)
		obs := runSchedulerScenario(t, steps)
		last := lastContainerHTML(obs, "commandCodeCards")
		if strings.Contains(last, addAccountPlaceholder) || strings.Contains(last, "qspin") {
			t.Fatalf("start failure must not leave a placeholder, html = %q", last)
		}
		if strings.Contains(last, "无法启动登录") {
			t.Fatalf("start failure must not render an error card, html = %q", last)
		}
	})
}
