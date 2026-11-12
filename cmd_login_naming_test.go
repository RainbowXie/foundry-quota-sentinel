package main

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"foundry-quota-sentinel/internal/config"
	"foundry-quota-sentinel/pkg/sdk/auth"
)

// useTempConfig 把配置指向临时文件，避免测试碰真实配置。
func useTempConfig(t *testing.T) {
	t.Helper()
	config.SetPathOverrideForTest(filepath.Join(t.TempDir(), "config.json"))
	t.Cleanup(func() { config.SetPathOverrideForTest("") })
}

// TestResolveAccountNameExplicitKeepsName 证明重登录（带名字）绝不改名。
func TestResolveAccountNameExplicitKeepsName(t *testing.T) {
	useTempConfig(t)
	got := resolveAccountName("commandcode", "旧名字",
		auth.AccountIdentity{Provider: "CommandCode", Email: "new@example.com", ID: "RainbowXie"}, "RainbowXie")
	if got != "旧名字" {
		t.Fatalf("explicit name must be kept, got %q", got)
	}
}

// TestResolveAccountNameReusesExistingNameByHandle 证明"旧名不同但 handle 相同"时
// 沿用旧名，不产生第二个条目。
func TestResolveAccountNameReusesExistingNameByHandle(t *testing.T) {
	useTempConfig(t)
	if err := config.Mutate(func(c *config.Config) error {
		c.UpsertCommandCodeAccount(config.CommandCodeAccount{
			Name: "我的老名字", Cookie: "session_token=x", UserName: "RainbowXie",
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	got := resolveAccountName("commandcode", "",
		auth.AccountIdentity{Provider: "CommandCode", Email: "cmdweilan@yahoo.com", ID: "RainbowXie"}, "RainbowXie")
	if got != "我的老名字" {
		t.Fatalf("an existing handle must keep its stored name, got %q", got)
	}

	// 新增一个不同 handle 的账户时才按身份推导。
	got = resolveAccountName("commandcode", "",
		auth.AccountIdentity{Provider: "CommandCode", Email: "other@example.com", ID: "someoneElse"}, "someoneElse")
	if got != "other@example.com" {
		t.Fatalf("a new identity must use the derived name, got %q", got)
	}
}

// TestResolveAccountNameDisambiguatesCollision 证明同名但不同身份时追加后缀。
func TestResolveAccountNameDisambiguatesCollision(t *testing.T) {
	useTempConfig(t)
	kimiID := "dac1v3jacc4ers9rppqg"
	if err := config.Mutate(func(c *config.Config) error {
		env := config.KimiAuthEnvelope{Version: config.KimiAuthEnvelopeVersion()}
		_ = env.SetField("accessToken", kimiJWT(kimiID))
		c.UpsertKimiAccount(config.KimiAccount{Name: "登月者3063-173****3063", Auth: env})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 同一身份（sub 相同）→ 沿用旧名。
	got := resolveAccountName("kimi", "",
		auth.AccountIdentity{Provider: "Kimi", DisplayName: "登月者3063", MaskedPhone: "173****3063", ID: kimiID}, kimiID)
	if got != "登月者3063-173****3063" {
		t.Fatalf("same identity must keep the name, got %q", got)
	}

	// 不同身份但显示名相同 → 追加 id 后缀。
	got = resolveAccountName("kimi", "",
		auth.AccountIdentity{Provider: "Kimi", DisplayName: "登月者3063", MaskedPhone: "173****3063", ID: "zzz999zzz"}, "zzz999zzz")
	if got == "登月者3063-173****3063" {
		t.Fatalf("a different identity must be disambiguated, got %q", got)
	}
}

// TestResolveAccountNameDefaultWhenNoIdentity 证明拿不到身份时退回原有默认名。
func TestResolveAccountNameDefaultWhenNoIdentity(t *testing.T) {
	useTempConfig(t)
	got := resolveAccountName("ollama", "", auth.AccountIdentity{Provider: "Ollama"}, "")
	if got != "Ollama" {
		t.Fatalf("default name = %q, want Ollama", got)
	}
}

// kimiJWT 构造一个 payload 里带 sub 的假 JWT（header.payload.signature）。
func kimiJWT(sub string) string {
	header := "eyJhbGciOiJIUzI1NiJ9"
	payload := `{"sub":"` + sub + `"}`
	return header + "." + base64URL(payload) + ".sig"
}

// base64URL 是 RawURLEncoding 的测试内简写。
func base64URL(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}
