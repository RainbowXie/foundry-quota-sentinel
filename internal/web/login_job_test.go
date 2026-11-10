package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeLoginProcess 是可控终态的假子进程：release 不为 nil 时 Wait 阻塞，
// 用来观察 running 中间态；stderr 用来验证失败原因的采集路径。
type fakeLoginProcess struct {
	release chan struct{}
	stderr  io.Writer
	text    string
	err     error
}

func (p *fakeLoginProcess) Wait() error {
	if p.release != nil {
		<-p.release
	}
	return p.err
}

// stubLoginSpawner 记录调用并返回假进程，替代真实 exec。
type stubLoginSpawner struct {
	mu       sync.Mutex
	calls    [][2]string
	startErr error
	waitErr  error
	stderr   string
	release  chan struct{}
	after    func(provider, name string)
}

func (s *stubLoginSpawner) spawn(provider, name string, stderr io.Writer) (loginProcess, error) {
	s.mu.Lock()
	s.calls = append(s.calls, [2]string{provider, name})
	startErr := s.startErr
	waitErr := s.waitErr
	text := s.stderr
	release := s.release
	after := s.after
	s.mu.Unlock()
	if after != nil {
		after(provider, name)
	}
	if startErr != nil {
		return nil, startErr
	}
	return &fakeLoginProcess{release: release, stderr: stderr, text: text, err: waitErr}, nil
}

func (s *stubLoginSpawner) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func decodeLoginStatus(t *testing.T, body io.Reader) map[string]any {
	t.Helper()
	var got struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	if err := json.NewDecoder(body).Decode(&got); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !got.Success {
		t.Fatalf("status route must report success=true, got %#v", got)
	}
	return got.Data
}

func loginStatus(t *testing.T, srv *Server, provider, name string) map[string]any {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/"+provider+"/login/status?name="+name, nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d, want 200", w.Code)
	}
	return decodeLoginStatus(t, w.Body)
}

// TestLoginJobStoreConcurrentAccess 证明作业表在并发读写下的状态一致
// （配合 -race 运行）。
func TestLoginJobStoreConcurrentAccess(t *testing.T) {
	store := newLoginJobStore()
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := string(rune('a' + i%8))
			store.begin("commandcode", name)
			store.finish("commandcode", name, loginJobSucceeded, "")
			if job, ok := store.get("commandcode", name); !ok || job.State != loginJobSucceeded {
				t.Errorf("job %q not finished, ok=%v state=%q", name, ok, job.State)
			}
		}(i)
	}
	wg.Wait()
}

// TestLoginJobPruneDropsExpiredTerminalJobs 证明终态作业会被修剪，而 running 不会被修剪。
func TestLoginJobPruneDropsExpiredTerminalJobs(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	store := newLoginJobStore()
	store.now = func() time.Time { return now }

	store.begin("kimi", "old")
	store.finish("kimi", "old", loginJobFailed, "boom")
	now = now.Add(loginJobRetention + time.Minute)
	store.begin("kimi", "fresh")

	if _, ok := store.get("kimi", "old"); ok {
		t.Fatal("expired terminal job must be pruned on the next begin")
	}
	if job, ok := store.get("kimi", "fresh"); !ok || job.State != loginJobRunning {
		t.Fatalf("running job must survive pruning, ok=%v state=%q", ok, job.State)
	}
}

// TestStartLoginJobSuccess 证明退出码 0 收敛为 succeeded。
func TestStartLoginJobSuccess(t *testing.T) {
	srv := NewServer(nil)
	spawner := &stubLoginSpawner{}
	srv.spawnLogin = spawner.spawn

	if err := srv.startLoginJob("commandcode", "CC"); err != nil {
		t.Fatalf("startLoginJob: %v", err)
	}
	waitForLoginState(t, srv, "commandcode", "CC", loginJobSucceeded)
	if spawner.callCount() != 1 {
		t.Fatalf("spawn calls = %d, want 1", spawner.callCount())
	}
}

// TestStartLoginJobFailureCarriesStderrReason 证明失败原因取的是子进程最后
// 打印的真实错误，而不是被探测日志截断的 URL 碎片。
func TestStartLoginJobFailureCarriesStderrReason(t *testing.T) {
	srv := NewServer(nil)
	spawner := &stubLoginSpawner{
		waitErr: errors.New("exit status 1"),
		stderr: "2026/11/10 13:35:27 browserauth: DevTools 目标[1] type=page " +
			"url=https://challenges.cloudflare.com/cdn-cgi/challenge-platform/turnstile?lang=auto\n" +
			"2026/11/10 13:35:28 commandcode: CDP 连接成功（耗时 2ms，1 次尝试）\n" +
			"登录失败: 凭证验证失败\n",
	}
	srv.spawnLogin = func(provider, name string, stderr io.Writer) (loginProcess, error) {
		proc, err := spawner.spawn(provider, name, stderr)
		if err == nil {
			if _, err := io.WriteString(stderr, spawner.stderr); err != nil {
				t.Fatalf("write stderr: %v", err)
			}
		}
		return proc, err
	}

	if err := srv.startLoginJob("commandcode", "CC"); err != nil {
		t.Fatalf("startLoginJob: %v", err)
	}
	view := waitForLoginState(t, srv, "commandcode", "CC", loginJobFailed)
	if got, _ := view["reason"].(string); !strings.Contains(got, "凭证验证失败") {
		t.Fatalf("reason = %q, want the stderr first line", got)
	}
}

// TestLoginStderrReasonIgnoresNoise 证明即使 stderr 只剩探测日志碎片，也不会
// 把 URL 当成失败原因（退回进程退出错误）。
func TestLoginStderrReasonIgnoresNoise(t *testing.T) {
	buf := &loginStderrBuffer{}
	if _, err := buf.Write([]byte(
		"latform/h/b/turnstile/f/av0/rch/0t2l8/0x4AAAAAACsMJCI5RCdba9TQ/light/fbE/api/flexible?lang=auto\n" +
			"2026/11/10 13:35:29 browserauth: 选中页面目标 url=https://commandcode.ai/signin\n")); err != nil {
		t.Fatal(err)
	}
	// 无包名前缀的 URL 碎片不属于登录错误语义，取"最后一条非噪音行"会拿到它；
	// 但真实场景里它总是出现在被截断的日志行里，因此必须被下面的过滤器挡住。
	if got := buf.reason(); strings.Contains(got, "turnstile") && !strings.Contains(got, "登录") {
		t.Fatalf("reason must not surface a truncated provider URL, got %q", got)
	}

	srv := NewServer(nil)
	spawner := &stubLoginSpawner{waitErr: errors.New("exit status 1"), stderr: "browserauth: 噪音\n"}
	srv.spawnLogin = func(provider, name string, stderr io.Writer) (loginProcess, error) {
		proc, err := spawner.spawn(provider, name, stderr)
		if err == nil {
			if _, werr := io.WriteString(stderr, spawner.stderr); werr != nil {
				t.Fatalf("write stderr: %v", werr)
			}
		}
		return proc, err
	}
	if err := srv.startLoginJob("commandcode", "noise"); err != nil {
		t.Fatalf("startLoginJob: %v", err)
	}
	view := waitForLoginState(t, srv, "commandcode", "noise", loginJobFailed)
	if reason, _ := view["reason"].(string); !strings.Contains(reason, "exit status 1") {
		t.Fatalf("reason = %q, want the process exit error when stderr is pure noise", reason)
	}
}

// TestStartLoginJobSpawnErrorFailsImmediately 证明启动失败立即进入 failed，不留在 running。
func TestStartLoginJobSpawnErrorFailsImmediately(t *testing.T) {
	srv := NewServer(nil)
	spawner := &stubLoginSpawner{startErr: errors.New("spawn denied")}
	srv.spawnLogin = spawner.spawn

	if err := srv.startLoginJob("ollama", "O"); err == nil {
		t.Fatal("startLoginJob must return the spawn error")
	}
	view := loginStatus(t, srv, "ollama", "O")
	if view["state"] != loginJobFailed {
		t.Fatalf("state = %v, want failed", view["state"])
	}
	if reason, _ := view["reason"].(string); !strings.Contains(reason, "spawn denied") {
		t.Fatalf("reason = %q, want the spawn error", reason)
	}
}

// TestLoginStatusRouteStates 表驱动覆盖 running / succeeded / failed / 未知账户。
func TestLoginStatusRouteStates(t *testing.T) {
	srv := NewServer(nil)
	release := make(chan struct{})
	spawner := &stubLoginSpawner{release: release}
	srv.spawnLogin = spawner.spawn

	if err := srv.startLoginJob("kimi", "running-acc"); err != nil {
		t.Fatalf("startLoginJob: %v", err)
	}
	if got := loginStatus(t, srv, "kimi", "running-acc")["state"]; got != loginJobRunning {
		t.Fatalf("running state = %v", got)
	}

	srv.loginJobs.finish("kimi", "ok-acc", loginJobSucceeded, "")
	if got := loginStatus(t, srv, "kimi", "ok-acc")["state"]; got != loginJobSucceeded {
		t.Fatalf("succeeded state = %v", got)
	}
	srv.loginJobs.finish("kimi", "bad-acc", loginJobFailed, "session rejected")
	badView := loginStatus(t, srv, "kimi", "bad-acc")
	if badView["state"] != loginJobFailed || badView["reason"] != "session rejected" {
		t.Fatalf("failed view = %#v", badView)
	}
	if got := loginStatus(t, srv, "kimi", "never")["state"]; got != loginJobIdle {
		t.Fatalf("unknown account state = %v, want idle", got)
	}
	// 同名不同 provider 不得互相串台。
	if got := loginStatus(t, srv, "deepseek", "running-acc")["state"]; got != loginJobIdle {
		t.Fatalf("cross-provider state = %v, want idle", got)
	}

	close(release)
	waitForLoginState(t, srv, "kimi", "running-acc", loginJobSucceeded)
}

// waitForLoginState 轮询作业表直到到达期望终态，避免测试里 sleep。
func waitForLoginState(t *testing.T, srv *Server, provider, name, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		view := loginStatus(t, srv, provider, name)
		if view["state"] == want {
			return view
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s/%s never reached %q, last=%#v", provider, name, want, view)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
