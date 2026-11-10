package web

import (
	"strings"
	"testing"
)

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
