package auth

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

// TestCommandCodeSessionIdentity 用真实 cookie 结构验证邮箱优先与 userName 回退。
func TestCommandCodeSessionIdentity(t *testing.T) {
	doc := map[string]any{
		"session": map[string]any{
			"user": map[string]any{"email": "CmdWeilan@Yahoo.com", "userName": "RainbowXie"},
		},
	}
	raw, _ := json.Marshal(doc)
	cookie := "__Secure-commandcode_prod_.session_token=tok." +
		base64.RawURLEncoding.EncodeToString([]byte("sig")) + "; " +
		"__Secure-commandcode_prod_.session_data=" + base64.RawURLEncoding.EncodeToString(raw)

	email, userName := CommandCodeSessionIdentity(cookie)
	if email != "CmdWeilan@Yahoo.com" {
		t.Fatalf("email = %q", email)
	}
	// 归一化交给 DeriveAccountName；这里只验证原始取值。
	if userName != "RainbowXie" {
		t.Fatalf("userName = %q", userName)
	}

	derived := DeriveAccountName(AccountIdentity{Provider: "CommandCode", Email: email, DisplayName: userName})
	if derived != "cmdweilan@yahoo.com" {
		t.Fatalf("derived = %q, want the lowercased email", derived)
	}

	// 邮箱缺失时回退到 userName。
	doc2 := map[string]any{"session": map[string]any{"user": map[string]any{"userName": "RainbowXie"}}}
	raw2, _ := json.Marshal(doc2)
	cookie2 := "__Secure-commandcode_prod_.session_data=" + base64.RawURLEncoding.EncodeToString(raw2)
	email2, userName2 := CommandCodeSessionIdentity(cookie2)
	if email2 != "" || userName2 != "RainbowXie" {
		t.Fatalf("fallback identity = (%q,%q)", email2, userName2)
	}
	if got := DeriveAccountName(AccountIdentity{Provider: "CommandCode", DisplayName: userName2}); got != "RainbowXie" {
		t.Fatalf("fallback name = %q", got)
	}
}
