package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// openCodeUserURL 是 Console 的当前用户资料接口（与 /go/status 同一个 API 前缀，
// 但不需要 x-org-id）。
const openCodeUserURL = "https://opencode.ai/console/api/user"

// UserIdentity 是 OpenCode Console 暴露的身份字段。
type UserIdentity struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// FetchUserIdentity 用登录 Cookie 取当前用户身份，供"添加账户自动命名"使用。
func FetchUserIdentity(ctx context.Context, cookie string, client *http.Client) (UserIdentity, error) {
	return fetchUserIdentityAt(ctx, openCodeUserURL, cookie, client)
}

func fetchUserIdentityAt(ctx context.Context, url, cookie string, client *http.Client) (UserIdentity, error) {
	var identity UserIdentity
	if strings.TrimSpace(cookie) == "" {
		return identity, fmt.Errorf("OpenCode 登录状态为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return identity, fmt.Errorf("构造 OpenCode 身份请求失败: %w", err)
	}
	req.Header.Set("accept", "application/json")
	req.Header.Set("cookie", cookie)
	if client == nil {
		client = &http.Client{Timeout: openCodeGoRequestTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return identity, fmt.Errorf("请求 OpenCode 身份失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return identity, fmt.Errorf("OpenCode 身份接口返回 HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&identity); err != nil {
		return identity, fmt.Errorf("解析 OpenCode 身份失败: %w", err)
	}
	return identity, nil
}
