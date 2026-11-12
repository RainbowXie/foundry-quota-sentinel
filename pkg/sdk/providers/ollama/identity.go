package ollama

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var (
	// ollamaAccountMenuRE 命中账户菜单里并排的 username 与 email 两个 div。
	ollamaAccountMenuRE = regexp.MustCompile(`(?is)text-sm font-medium">([^<]{1,80})</div>\s*<div[^>]*text-xs[^>]*>([^<]{1,120})</div>`)
	ollamaEmailRE       = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// AccountIdentity 是 Ollama 设置页暴露的身份字段。
type AccountIdentity struct {
	Username string
	Email    string
}

// ParseAccountIdentity 从设置页 HTML 里取 username 与完整邮箱。
// 该页面是服务端渲染的，账户菜单形如：
//
//	<div class="truncate text-sm font-medium">dazzling_shockley_553</div>
//	<div class="truncate text-xs text-neutral-500">cmdweilan@yahoo.com</div>
func ParseAccountIdentity(html string) AccountIdentity {
	var id AccountIdentity
	if m := ollamaAccountMenuRE.FindStringSubmatch(html); m != nil {
		id.Username = strings.TrimSpace(m[1])
		if e := ollamaEmailRE.FindString(m[2]); e != "" {
			id.Email = e
		}
	}
	if id.Email == "" {
		// 兜底：页面里唯一一个非官网域名的邮箱就是账户邮箱。
		for _, e := range ollamaEmailRE.FindAllString(html, -1) {
			if !strings.HasSuffix(strings.ToLower(e), "@ollama.com") {
				id.Email = e
				break
			}
		}
	}
	return id
}

// FetchAccountIdentity 取设置页并解析身份，供"添加账户自动命名"使用。
func (q *OllamaQuerier) FetchAccountIdentity() (AccountIdentity, error) {
	if q.Cookie == "" {
		return AccountIdentity{}, fmt.Errorf("Ollama cookie not set")
	}
	baseURL := q.BaseURL
	if baseURL == "" {
		baseURL = ollamaBaseURL
	}
	userAgent := strings.TrimSpace(q.UserAgent)
	if userAgent == "" {
		userAgent = ollamaUserAgent
	}
	if strings.ContainsAny(userAgent, "\r\n") {
		return AccountIdentity{}, fmt.Errorf("invalid Ollama user agent")
	}
	ctx, cancel := context.WithTimeout(context.Background(), ollamaRequestTimeout)
	defer cancel()
	client := q.Client
	if client == nil {
		client = &http.Client{Timeout: ollamaRequestTimeout}
	}
	page, err := q.fetchPage(ctx, client, baseURL, "/settings", userAgent)
	if err != nil {
		return AccountIdentity{}, err
	}
	return ParseAccountIdentity(page), nil
}
