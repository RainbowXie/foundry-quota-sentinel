package commandcode

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	commandCodeAPIBase         = "https://api.commandcode.ai"
	commandCodeMaxResponseSize = 1 << 20
	commandCodeRequestTimeout  = 15 * time.Second

	// commandCodeUserAgent 固定为浏览器 UA: 上游 Cloudflare 对非浏览器客户端做
	// UA/TLS 指纹级拦截 (实测 Python 客户端会拿到 403 或直接握手超时), 而浏览器
	// UA 稳定返回 200。轮询一旦被拦就会静默失效, 7 天后会话饿死。
	commandCodeUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36"
)

// CommandCodeQuerier 负责与 commandcode.ai API origin 交互获取配额信息。
type CommandCodeQuerier struct {
	Cookie   string
	UserName string
	Client   *http.Client
	BaseURL  string
}

// NewCommandCodeQuerier 从环境变量中读取凭据初始化 Querier。
func NewCommandCodeQuerier() *CommandCodeQuerier {
	return &CommandCodeQuerier{
		Cookie:   os.Getenv("COMMANDCODE_AUTH_COOKIE"),
		UserName: os.Getenv("COMMANDCODE_USER_NAME"),
	}
}

// FetchQuota 分别查询 /internal/billing/credits 与 /internal/billing/subscriptions 获取完整配额数据。
func (q *CommandCodeQuerier) FetchQuota() (*QuotaData, error) {
	if err := q.validate(); err != nil {
		return nil, err
	}
	client := q.Client
	if client == nil {
		client = &http.Client{Timeout: commandCodeRequestTimeout}
	}
	creditsBody, err := q.getJSON(client, "/internal/billing/credits")
	if err != nil {
		return nil, err
	}
	subsBody, err := q.getJSON(client, "/internal/billing/subscriptions")
	if err != nil {
		return nil, err
	}
	return ParseCommandCodeQuota(creditsBody, subsBody, time.Now())
}

// VerifyCredential 只确认会话凭据可用（登录态请求返回 200 且是 JSON），
// 不要求额度字段可解析。
//
// 登录流程靠它判定"登录是否成功"：计划过期、planId 未登记、窗口字段变更
// 都只是额度读不出来，不该反过来把凭据判成无效——那会导致用户明明登录成功
// 却永远存不进去（旧实现用 FetchQuota() 做验证，就是这个后果）。
func (q *CommandCodeQuerier) VerifyCredential() error {
	if err := q.validate(); err != nil {
		return err
	}
	client := q.Client
	if client == nil {
		client = &http.Client{Timeout: commandCodeRequestTimeout}
	}
	body, err := q.getJSON(client, "/internal/billing/credits")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "{") {
		return fmt.Errorf("commandcode API 返回非 JSON 响应")
	}
	return nil
}

func (q *CommandCodeQuerier) validate() error {
	if q.Cookie == "" {
		return fmt.Errorf("commandcode cookie not set")
	}
	return nil
}

func (q *CommandCodeQuerier) getJSON(client *http.Client, path string) (string, error) {
	base := q.BaseURL
	if base == "" {
		base = commandCodeAPIBase
	}
	req, err := http.NewRequest("GET", base+path, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("accept", "*/*")
	req.Header.Set("cookie", q.Cookie)
	req.Header.Set("user-agent", commandCodeUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("commandcode API returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, commandCodeMaxResponseSize+1))
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if len(body) > commandCodeMaxResponseSize {
		return "", fmt.Errorf("commandcode response exceeds %d bytes", commandCodeMaxResponseSize)
	}
	return string(body), nil
}
