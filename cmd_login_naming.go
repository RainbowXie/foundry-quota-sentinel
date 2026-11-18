package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"foundry-quota-sentinel/internal/config"
	"foundry-quota-sentinel/pkg/sdk/auth"
	"foundry-quota-sentinel/pkg/sdk/providers/deepseek"
	"foundry-quota-sentinel/pkg/sdk/providers/kimi"
	"foundry-quota-sentinel/pkg/sdk/providers/ollama"
	"foundry-quota-sentinel/pkg/sdk/providers/opencode"
)

// unknownOwner 表示"这个名字已被占用，但占用者的稳定 id 未知"。
// 与真实 id 不同，因此会触发消歧后缀，避免把别人的账户覆盖掉。
const unknownOwner = "\x00unknown"

// defaultAccountName 是拿不到任何身份时的兜底名（与原行为一致）。
func defaultAccountName(provider string) string {
	switch provider {
	case "opencode":
		return "OpenCode"
	case "deepseek":
		return "DeepSeek"
	case "ollama":
		return "Ollama"
	case "kimi":
		return "Kimi"
	default:
		return "CommandCode"
	}
}

// resolveAccountName 决定这次登录要保存的账户名。
// explicit 非空表示这是重登录（卡片上已有名字），保持原名不动；否则按身份推导，
// 并优先沿用同一身份已有账户的名字，避免旧账户被改名后多出一条。
func resolveAccountName(provider, explicit string, identity auth.AccountIdentity, legacyKey string) string {
	if explicit != "" {
		return explicit
	}
	derived := auth.DeriveAccountName(identity)
	if derived == "" {
		return defaultAccountName(provider)
	}
	if existing := existingAccountName(provider, legacyKey); existing != "" {
		return existing
	}
	return auth.DisambiguateAccountName(derived, identity.ID, takenAccountNames(provider))
}

// existingAccountName 按 provider 的稳定 handle 找既有账户名。
func existingAccountName(provider, legacyKey string) string {
	if legacyKey == "" {
		return ""
	}
	cfg := config.Load()
	switch provider {
	case "commandcode":
		for _, a := range cfg.CommandCodeAccounts {
			if a.UserName == legacyKey {
				return a.Name
			}
		}
	case "opencode":
		for name, p := range cfg.Profiles {
			if p.WorkspaceID == legacyKey {
				return name
			}
		}
	case "kimi":
		for _, a := range cfg.KimiAccounts {
			if kimiTokenSubject(a.Auth.AccessToken()) == legacyKey {
				return a.Name
			}
		}
	case "deepseek":
		key := tokenFingerprint(legacyKey)
		for _, a := range cfg.DeepSeekAccounts {
			if tokenFingerprint(a.Token) == key {
				return a.Name
			}
		}
	}
	return ""
}

// takenAccountNames 返回"名字 → 占用者稳定 id"。
func takenAccountNames(provider string) map[string]string {
	taken := map[string]string{}
	cfg := config.Load()
	switch provider {
	case "commandcode":
		for _, a := range cfg.CommandCodeAccounts {
			if a.UserName != "" {
				taken[a.Name] = a.UserName
			} else {
				taken[a.Name] = unknownOwner
			}
		}
	case "opencode":
		for name, p := range cfg.Profiles {
			if p.WorkspaceID != "" {
				taken[name] = p.WorkspaceID
			} else {
				taken[name] = unknownOwner
			}
		}
	case "kimi":
		for _, a := range cfg.KimiAccounts {
			if sub := kimiTokenSubject(a.Auth.AccessToken()); sub != "" {
				taken[a.Name] = sub
			} else {
				taken[a.Name] = unknownOwner
			}
		}
	case "deepseek":
		for _, a := range cfg.DeepSeekAccounts {
			if a.Token != "" {
				taken[a.Name] = tokenFingerprint(a.Token)
			} else {
				taken[a.Name] = unknownOwner
			}
		}
	default:
		for _, a := range cfg.OllamaAccounts {
			taken[a.Name] = unknownOwner
		}
	}
	return taken
}

// kimiTokenSubject 从 Kimi 访问令牌（JWT）里取 sub，作为账户稳定 id。
func kimiTokenSubject(accessToken string) string {
	parts := strings.Split(accessToken, ".")
	if len(parts) < 2 {
		return ""
	}
	payload := strings.TrimRight(parts[1], "=")
	decoded, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return ""
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(decoded, &claims) != nil {
		return ""
	}
	return strings.TrimSpace(claims.Sub)
}

// tokenFingerprint 给不透明 token 生成稳定指纹（不写明文到比较逻辑里）。
func tokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:8])
}

// warnIdentityFailure 把身份推导失败写到 stderr：失败本身不阻断保存（名字按规则
// 退化成 provider 默认名），但沉默会让"名字怎么变成 DeepSeek 了"无从排查。
func warnIdentityFailure(provider string, err error) {
	if err == nil {
		return
	}
	fmt.Fprintf(os.Stderr, "提示: 取 %s 账户身份失败，账户名将使用默认值: %v\n", provider, err)
}

// deriveCommandCodeIdentity 从登录拿到的 Cookie 里取身份。
func deriveCommandCodeIdentity(cookie string) (auth.AccountIdentity, string) {
	email, userName := auth.CommandCodeSessionIdentity(cookie)
	return auth.AccountIdentity{
		Provider: "CommandCode",
		ID:       userName,
		Email:    email,
		// userName 作为显示名回退（邮箱缺失时用）。
		DisplayName: userName,
	}, userName
}

// deriveOpenCodeIdentity 用登录 Cookie 取 Console 用户资料。
func deriveOpenCodeIdentity(cookie, wsid string) (auth.AccountIdentity, string) {
	identity := auth.AccountIdentity{Provider: "OpenCode", ID: wsid}
	user, err := opencode.FetchUserIdentity(context.Background(), cookie, nil)
	warnIdentityFailure("OpenCode", err)
	if err == nil {
		if user.Email != "" {
			identity.Email = user.Email
		}
		if user.Name != "" {
			identity.DisplayName = user.Name
		}
		if wsid == "" && user.ID != "" {
			identity.ID = user.ID
		}
	}
	return identity, wsid
}

// deriveKimiIdentity 用访问令牌取当前用户。
func deriveKimiIdentity(env kimi.KimiAuthEnvelope) auth.AccountIdentity {
	identity := auth.AccountIdentity{
		Provider: "Kimi",
		ID:       kimiTokenSubject(env.AccessToken()),
	}
	user, err := kimi.FetchCurrentUser(context.Background(), env.AccessToken(), env.HTTPHeaders(), nil)
	if err != nil {
		warnIdentityFailure("Kimi", err)
		return identity
	}
	if user.Global != "" {
		identity.ID = user.Global
	}
	identity.DisplayName = user.Nick
	identity.MaskedPhone = user.Phone
	return identity
}

// deriveDeepSeekIdentity 用网页 token 取当前用户（邮箱/手机号均为打码值）。
func deriveDeepSeekIdentity(token string) auth.AccountIdentity {
	identity := auth.AccountIdentity{Provider: "DeepSeek"}
	user, err := deepseek.FetchCurrentUser(context.Background(), token, nil)
	if err != nil {
		warnIdentityFailure("DeepSeek", err)
		return identity
	}
	identity.ID = user.ID
	identity.MaskedEmail = user.Email
	identity.MaskedPhone = user.MobileNumber
	identity.DisplayName = user.DisplayName
	return identity
}

// deriveOllamaIdentity 从设置页取邮箱与用户名（服务端渲染，完整邮箱）。
func deriveOllamaIdentity(cookie, userAgent string) auth.AccountIdentity {
	identity := auth.AccountIdentity{Provider: "Ollama"}
	q := &ollama.OllamaQuerier{Cookie: cookie, UserAgent: userAgent}
	acc, err := q.FetchAccountIdentity()
	if err != nil {
		warnIdentityFailure("Ollama", err)
		return identity
	}
	identity.Email = acc.Email
	identity.DisplayName = acc.Username
	identity.ID = acc.Username
	return identity
}
