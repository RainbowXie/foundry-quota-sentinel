package ollama

import "testing"

// TestParseAccountIdentity 用实测的账户菜单片段验证 username 与完整邮箱。
func TestParseAccountIdentity(t *testing.T) {
	html := `<div class="truncate text-sm font-medium">dazzling_shockley_553</div>` +
		`<div class="truncate text-xs text-neutral-500">cmdweilan@yahoo.com</div>` +
		`<a href="/settings/billing">Billing</a><a href="mailto:support@ollama.com">support@ollama.com</a>`
	id := ParseAccountIdentity(html)
	if id.Username != "dazzling_shockley_553" {
		t.Fatalf("username = %q", id.Username)
	}
	if id.Email != "cmdweilan@yahoo.com" {
		t.Fatalf("email = %q, want the account email rather than the support address", id.Email)
	}

	// 没有账户菜单时不得把官网支持邮箱当成账户邮箱。
	if got := ParseAccountIdentity(`<a href="mailto:support@ollama.com">support</a>`); got.Email != "" {
		t.Fatalf("must not treat the support address as the account email, got %q", got.Email)
	}
}
