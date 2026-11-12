package kimi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// kimiCurrentUserURL 是设置页「账号与安全」用的当前用户接口。
const kimiCurrentUserURL = "https://www.kimi.com/apiv2/kimi.gateway.account.v1.UserService/GetCurrentUser"

// UserIdentity 是 Kimi 暴露的身份字段。手机号在服务端就已打码（173****3063）。
type UserIdentity struct {
	ID      string
	Global  string
	Nick    string
	Phone   string
	Country string
}

// FetchCurrentUser 用访问令牌取当前用户身份。该接口是 Connect 风格：
// POST + `connect-protocol-version: 1`，其余头由调用方按信封补充。
func FetchCurrentUser(ctx context.Context, accessToken string, headers map[string]string, client *http.Client) (UserIdentity, error) {
	return fetchCurrentUserAt(ctx, kimiCurrentUserURL, accessToken, headers, client)
}

func fetchCurrentUserAt(ctx context.Context, url, accessToken string, headers map[string]string, client *http.Client) (UserIdentity, error) {
	var identity UserIdentity
	if strings.TrimSpace(accessToken) == "" {
		return identity, fmt.Errorf("Kimi accessToken 为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return identity, fmt.Errorf("构造 Kimi 身份请求失败: %w", err)
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("connect-protocol-version", "1")
	req.Header.Set("authorization", "Bearer "+accessToken)
	for name, value := range headers {
		if value == "" || strings.ContainsAny(value, "\r\n") {
			continue
		}
		req.Header.Set(name, value)
	}
	if client == nil {
		client = kimiHTTPClient(nil)
	}
	resp, err := client.Do(req)
	if err != nil {
		return identity, fmt.Errorf("请求 Kimi 身份失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return identity, fmt.Errorf("Kimi 身份接口返回 HTTP %d", resp.StatusCode)
	}
	var raw struct {
		User struct {
			ID       string `json:"id"`
			Nickname string `json:"nickname"`
			GlobalID string `json:"globalId"`
			Phone    struct {
				CountryCode string `json:"countryCode"`
				Number      string `json:"number"`
			} `json:"phone"`
		} `json:"user"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return identity, fmt.Errorf("解析 Kimi 身份失败: %w", err)
	}
	identity.ID = raw.User.ID
	identity.Global = raw.User.GlobalID
	identity.Nick = raw.User.Nickname
	identity.Phone = raw.User.Phone.Number
	identity.Country = raw.User.Phone.CountryCode
	return identity, nil
}
