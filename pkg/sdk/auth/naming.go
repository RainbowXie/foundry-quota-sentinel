package auth

import (
	"strings"
)

// AccountIdentity 是从 provider 登录态里能拿到的全部身份字段。
// 各 provider 提供的字段不同（CommandCode/OpenCode/Ollama 给完整邮箱，
// Kimi/DeepSeek 只给显示名加打码手机号），因此用同一份结构承载可空字段。
type AccountIdentity struct {
	Provider string
	// ID 是 provider 侧的稳定身份标识，用于同 provider 内判断"是不是同一个账户"。
	ID string
	// Email/Phone 是完整值；MaskedEmail/MaskedPhone 含 `*`，只能展示或消歧。
	Email       string
	Phone       string
	DisplayName string
	MaskedEmail string
	MaskedPhone string
}

// NormalizeAccountName 归一化账户名：去首尾空白、折叠连续空白、邮箱小写、截断到 64 字符。
func NormalizeAccountName(name string) string {
	name = strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
	if name == "" {
		return ""
	}
	if strings.Contains(name, "@") {
		name = strings.ToLower(name)
	}
	if len([]rune(name)) > 64 {
		r := []rune(name)
		name = string(r[:64])
	}
	return name
}

// DeriveAccountName 按 spec 的优先级推导账户名：
// 完整 email → 完整 phone → <显示名>-<打码手机号> → <显示名>-<打码邮箱> → 显示名 → <Provider>-<id 后 6 位>。
// 返回空串表示拿不到任何身份，由调用方决定回退（保留手输或按 provider 计数）。
func DeriveAccountName(id AccountIdentity) string {
	if v := strings.TrimSpace(id.Email); v != "" {
		return NormalizeAccountName(v)
	}
	if v := strings.TrimSpace(id.Phone); v != "" {
		return NormalizeAccountName(v)
	}
	display := strings.TrimSpace(id.DisplayName)
	if display != "" {
		if v := strings.TrimSpace(id.MaskedPhone); v != "" {
			return NormalizeAccountName(display + "-" + v)
		}
		if v := strings.TrimSpace(id.MaskedEmail); v != "" {
			return NormalizeAccountName(display + "-" + v)
		}
		return NormalizeAccountName(display)
	}
	if v := strings.TrimSpace(id.MaskedPhone); v != "" {
		return NormalizeAccountName(v)
	}
	if v := strings.TrimSpace(id.MaskedEmail); v != "" {
		return NormalizeAccountName(v)
	}
	if suffix := shortIdentityID(id.ID); suffix != "" {
		provider := strings.TrimSpace(id.Provider)
		if provider == "" {
			provider = "Account"
		}
		return NormalizeAccountName(provider + "-" + suffix)
	}
	return ""
}

// DisambiguateAccountName 处理"同名但身份不同"：名字已被别的身份占用时追加
// `-<id 后 4~6 位>`；占用者就是同一身份时原样返回（等价于覆盖）。
func DisambiguateAccountName(name, identityID string, taken map[string]string) string {
	if name == "" || len(taken) == 0 {
		return name
	}
	ownerID, exists := taken[name]
	if !exists || ownerID == "" || identityID == "" || ownerID == identityID {
		return name
	}
	suffix := shortIdentityID(identityID)
	if suffix == "" {
		return name
	}
	return NormalizeAccountName(name + "-" + suffix)
}

// shortIdentityID 取身份 id 的末 6 位（打码值里常含 `*`，这里只用于 id）。
func shortIdentityID(id string) string {
	id = strings.TrimSpace(id)
	id = strings.ReplaceAll(id, "-", "")
	if len(id) <= 6 {
		return id
	}
	return id[len(id)-6:]
}
