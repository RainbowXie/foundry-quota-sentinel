package deepseek

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// deepSeekCurrentUserURL 是网页端"个人信息"页背后真正的身份接口。
// 注意前缀是 auth-api，/api/v0/users/* 并不存在（会 404）。
const deepSeekCurrentUserURL = "https://platform.deepseek.com/auth-api/v0/users/current"

// UserIdentity 是 DeepSeek 暴露的身份字段；邮箱与手机号在服务端就已打码。
type UserIdentity struct {
	ID           string
	Email        string
	MobileNumber string
	DisplayName  string
}

// FetchCurrentUser 用网页 Bearer token 取当前用户身份。
func FetchCurrentUser(ctx context.Context, token string, client *http.Client) (UserIdentity, error) {
	return fetchCurrentUserAt(ctx, deepSeekCurrentUserURL, token, client)
}

func fetchCurrentUserAt(ctx context.Context, url, token string, client *http.Client) (UserIdentity, error) {
	var identity UserIdentity
	if strings.TrimSpace(token) == "" {
		return identity, fmt.Errorf("DeepSeek token 为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return identity, fmt.Errorf("构造 DeepSeek 身份请求失败: %w", err)
	}
	req.Header.Set("accept", "*/*")
	req.Header.Set("authorization", "Bearer "+token)
	req.Header.Set("referer", "https://platform.deepseek.com/profile")
	req.Header.Set("user-agent", deepSeekUserAgent)
	if client == nil {
		client = &http.Client{Timeout: 15e9}
	}
	resp, err := client.Do(req)
	if err != nil {
		return identity, fmt.Errorf("请求 DeepSeek 身份失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return identity, fmt.Errorf("DeepSeek 身份接口返回 HTTP %d", resp.StatusCode)
	}
	var raw struct {
		Code int `json:"code"`
		Data struct {
			BizData struct {
				ID           string `json:"id"`
				Email        string `json:"email"`
				MobileNumber string `json:"mobile_number"`
				IDProfile    struct {
					Name string `json:"name"`
				} `json:"id_profile"`
			} `json:"biz_data"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return identity, fmt.Errorf("解析 DeepSeek 身份失败: %w", err)
	}
	if raw.Code != 0 {
		return identity, fmt.Errorf("DeepSeek 身份接口返回 code=%d", raw.Code)
	}
	identity.ID = raw.Data.BizData.ID
	identity.Email = raw.Data.BizData.Email
	identity.MobileNumber = raw.Data.BizData.MobileNumber
	identity.DisplayName = raw.Data.BizData.IDProfile.Name
	return identity, nil
}
