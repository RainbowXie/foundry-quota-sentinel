package web

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 登录作业状态。前端据终态收敛卡片：success 立即刷新，failed 展示原因，idle 表示没有作业。
const (
	loginJobIdle      = "idle"
	loginJobRunning   = "running"
	loginJobSucceeded = "succeeded"
	loginJobFailed    = "failed"

	// 终态作业只保留一段时间，避免作业表随运行时长无界增长。
	loginJobRetention      = 15 * time.Minute
	loginJobMaxPerProvider = 20
	// 失败原因只取 stderr 的尾部，够定位问题又不把整段日志塞进作业表。
	loginReasonLimit = 1 << 10
)

// loginJob 是一次登录子进程的可观测状态。
// 子进程自己负责校验与落盘，父进程只看退出码与 stderr，因此这里不复制业务语义。
type loginJob struct {
	Provider string
	// Request 是"新增账户"场景的客户端请求标识（此时账户名未知）；Name 是重登录
	// 场景里已知的账户名。两者二选一作为作业键，Key 字段记录实际使用的那个值。
	Request string
	Name    string
	Key     string
	// AccountName 是子进程登录成功后上报的账户名，用于新增账户场景回填卡片。
	AccountName string
	State       string
	Reason      string
	StartedAt   time.Time
	FinishedAt  time.Time
}

// loginJobStore 是进程内的作业表，键为 provider + 账户名。
// 同一账户的并发登录以最后一次 begin 为准，不做互斥：卡片侧已经禁止重复点击，
// 服务端再拒绝一次会把"上一次进程卡死"这类情况变成无法重试。
type loginJobStore struct {
	mu   sync.Mutex
	jobs map[string]loginJob
	now  func() time.Time
}

func newLoginJobStore() *loginJobStore {
	return &loginJobStore{jobs: make(map[string]loginJob), now: time.Now}
}

// loginJobKey 计算作业键：request 优先（新增账户时账户名未知），否则用账户名
// （重登录时卡片已经知道名字）。
func loginJobKey(provider, request, name string) string {
	key := name
	if request != "" {
		key = request
	}
	return provider + "\x00" + key
}

func (s *loginJobStore) begin(provider, request, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	key := loginJobKey(provider, request, name)
	s.jobs[key] = loginJob{
		Provider:  provider,
		Request:   request,
		Name:      name,
		Key:       key,
		State:     loginJobRunning,
		StartedAt: s.now(),
	}
}

func (s *loginJobStore) finish(provider, request, name, state, reason, accountName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := loginJobKey(provider, request, name)
	job := s.jobs[key]
	job.Provider = provider
	job.Request = request
	job.Name = name
	job.Key = key
	job.State = state
	job.Reason = reason
	if accountName != "" {
		job.AccountName = accountName
	}
	if job.StartedAt.IsZero() {
		job.StartedAt = s.now()
	}
	job.FinishedAt = s.now()
	s.jobs[key] = job
}

func (s *loginJobStore) get(provider, request, name string) (loginJob, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[loginJobKey(provider, request, name)]
	return job, ok
}

// pruneLocked 清理过期终态作业，并按 provider 限制条数：running 一律保留。
func (s *loginJobStore) pruneLocked() {
	cutoff := s.now().Add(-loginJobRetention)
	perProvider := make(map[string]int)
	for key, job := range s.jobs {
		if job.State == loginJobRunning {
			perProvider[job.Provider]++
			continue
		}
		if job.FinishedAt.Before(cutoff) {
			delete(s.jobs, key)
			continue
		}
		perProvider[job.Provider]++
	}
	for provider, count := range perProvider {
		if count <= loginJobMaxPerProvider {
			continue
		}
		// 超出上限时优先丢最早的终态作业；running 不参与淘汰。
		oldestKey := ""
		oldest := s.now()
		matched := 0
		for key, job := range s.jobs {
			if job.Provider != provider {
				continue
			}
			if job.State == loginJobRunning {
				matched++
				continue
			}
			if job.FinishedAt.Before(oldest) || oldestKey == "" {
				oldest = job.FinishedAt
				oldestKey = key
			}
			matched++
		}
		for matched > loginJobMaxPerProvider && oldestKey != "" {
			delete(s.jobs, oldestKey)
			matched--
			oldestKey = ""
			oldest = s.now()
			for key, job := range s.jobs {
				if job.Provider != provider || job.State == loginJobRunning {
					continue
				}
				if job.FinishedAt.Before(oldest) || oldestKey == "" {
					oldest = job.FinishedAt
					oldestKey = key
				}
			}
		}
	}
}

// loginProcess 是登录子进程的最小接口，*exec.Cmd 天然满足。
// 抽成接口是为了让作业终态测试用假进程驱动，不依赖平台上的 shell。
type loginProcess interface {
	Wait() error
}

// loginSpawner 启动登录子进程并把它的 stderr 接到给定 writer。
// 返回时进程必须已经启动。provider 决定子命令（login-opencode 等）。
type loginSpawner func(provider, name string, stdout, stderr io.Writer) (loginProcess, error)

// defaultLoginSpawner 就是既有的行为：跑自己的二进制，子命令 login-<provider>。
func defaultLoginSpawner(provider, name string, stdout, stderr io.Writer) (loginProcess, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	args := []string{"login-" + provider}
	if name != "" {
		args = append(args, name)
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// loginAccountNamePrefix 是子进程上报"登录后推导出的账户名"的固定前缀。
// 子进程负责身份获取，父进程只需要一个不会与日志混淆的单行标记。
const loginAccountNamePrefix = "FQS_ACCOUNT_NAME="

// loginAccountName 取最后一条账户名标记；没有或为空则视为无身份。
func loginAccountName(stdout string) string {
	name := ""
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, loginAccountNamePrefix) {
			continue
		}
		if v := strings.TrimSpace(strings.TrimPrefix(line, loginAccountNamePrefix)); v != "" {
			name = v
		}
	}
	return name
}

// loginStderrBuffer 只保留最后 loginReasonLimit 字节，读满即丢旧数据。
// 子进程可能长时间无输出，也可能一次吐很多，因此不能无界缓存。
type loginStderrBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *loginStderrBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > loginReasonLimit {
		b.buf = b.buf[len(b.buf)-loginReasonLimit:]
	}
	return len(p), nil
}

// String 返回缓冲内容的快照（stdout 用它解析账户名标记）。
func (b *loginStderrBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// reason 提取卡片上要展示的失败原因。
//
// 不能取"第一行"：登录子进程的 stderr 里混着 browserauth 的 DevTools 探测日志
// 与各 provider 的轮询日志（每秒好几条），1 KiB 环形缓冲的头部往往是一条被
// 截断的 URL —— 那样会把 Cloudflare 的 turnstile 地址当成失败原因展示。
// 真正的失败由 cmd_login 最后打印（"登录失败: ..."），所以优先取最后一条
// 带错误语义的非噪音行，退而求其次取最后一条非噪音行。
func (b *loginStderrBuffer) reason() string {
	b.mu.Lock()
	buf := string(b.buf)
	b.mu.Unlock()

	lines := strings.Split(buf, "\n")
	// candidate 排除探测日志行与"被截断的 URL 碎片"（无包名前缀，是上一行
	// url=... 被环形缓冲从中间截开后剩下的部分）。
	candidate := func(line string) bool {
		if line == "" || loginLogNoise.MatchString(line) {
			return false
		}
		if strings.Contains(line, "登录失败") {
			return true
		}
		return !loginURLFragment.MatchString(line)
	}
	best := ""
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if !candidate(line) {
			continue
		}
		if loginErrorHint.MatchString(line) {
			best = line
		}
	}
	if best == "" {
		for i := len(lines) - 1; i >= 0; i-- {
			line := strings.TrimSpace(lines[i])
			if !candidate(line) {
				continue
			}
			best = line
			break
		}
	}
	return truncateReason(best)
}

// loginLogNoise 匹配各包的过程性日志行（log.Printf 会带时间戳前缀）。
// 真正的登录失败走 fmt.Fprintf(os.Stderr, "登录失败: %v")，不带包名前缀。
var loginLogNoise = regexp.MustCompile(`^(?:\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} )?(?:browserauth|commandcode|opencode|ollama|kimi|deepseek|openpage): `)

var loginErrorHint = regexp.MustCompile(`(?i)(登录失败|失败|错误|无法|超时|error|failed|denied)`)

// loginURLFragment 识别被截断的 URL / 前端资源片段（Turnstile 挑战地址、
// DevTools 目标 url= 的后半段等），它们没有错误语义，不能当作失败原因。
var loginURLFragment = regexp.MustCompile(`(?i)(://|turnstile|cdn-cgi|challenge-platform|/api/|\.js\b|\.com/)`)

func truncateReason(line string) string {
	if len(line) > 200 {
		return line[:200]
	}
	return line
}

// startLoginJob 启动一次登录并登记作业状态，立即返回（浏览器登录是分钟级交互，
// 不能同步等待）。作业终态由后台 goroutine 收敛。
func (s *Server) startLoginJob(provider, request, name string) error {
	spawn := s.spawnLogin
	if spawn == nil {
		spawn = defaultLoginSpawner
	}
	stdout := &loginStderrBuffer{}
	stderr := &loginStderrBuffer{}
	s.loginJobs.begin(provider, request, name)
	proc, err := spawn(provider, name, stdout, stderr)
	if err != nil {
		s.loginJobs.finish(provider, request, name, loginJobFailed, err.Error(), "")
		return err
	}
	go func() {
		waitErr := proc.Wait()
		accountName := loginAccountName(stdout.String())
		if waitErr == nil {
			s.loginJobs.finish(provider, request, name, loginJobSucceeded, "", accountName)
			return
		}
		reason := stderr.reason()
		if reason == "" {
			reason = waitErr.Error()
		}
		s.loginJobs.finish(provider, request, name, loginJobFailed, reason, accountName)
	}()
	return nil
}

// loginJobView 是状态路由的响应体；未知账户返回 idle，绝不冒充 running。
func (s *Server) loginJobView(provider, request, name string) map[string]any {
	job, ok := s.loginJobs.get(provider, request, name)
	if !ok {
		return map[string]any{"state": loginJobIdle}
	}
	view := map[string]any{
		"state":     job.State,
		"startedAt": job.StartedAt.UTC().Format(time.RFC3339Nano),
	}
	if job.AccountName != "" {
		view["accountName"] = job.AccountName
	}
	if job.Reason != "" {
		view["reason"] = job.Reason
	}
	if !job.FinishedAt.IsZero() {
		view["finishedAt"] = job.FinishedAt.UTC().Format(time.RFC3339Nano)
	}
	return view
}

// registerLoginStatusRoute 为单个 provider 注册状态查询路由。
// 五条薄路由共用同一实现，URL 布局与既有 /api/<provider>/... 一致。
func (s *Server) registerLoginStatusRoute(mux *http.ServeMux, provider string) {
	mux.HandleFunc("/api/"+provider+"/login/status", func(w http.ResponseWriter, r *http.Request) {
		request := r.URL.Query().Get("request")
		name := r.URL.Query().Get("name")
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": s.loginJobView(provider, request, name)})
	})
}
