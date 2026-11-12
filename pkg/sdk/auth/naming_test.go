package auth

import "testing"

// TestDeriveAccountName 覆盖五家 provider 的真实身份形态与优先级。
func TestDeriveAccountName(t *testing.T) {
	cases := []struct {
		name string
		in   AccountIdentity
		want string
	}{
		{
			name: "CommandCode 完整邮箱优先",
			in:   AccountIdentity{Provider: "CommandCode", Email: "cmdweilan@yahoo.com", DisplayName: "RainbowXie"},
			want: "cmdweilan@yahoo.com",
		},
		{
			name: "OpenCode 完整邮箱",
			in:   AccountIdentity{Provider: "OpenCode", Email: "Eqyah@ethanxie.top"},
			want: "eqyah@ethanxie.top",
		},
		{
			name: "Ollama 完整邮箱",
			in:   AccountIdentity{Provider: "Ollama", Email: "cmdweilan@yahoo.com", DisplayName: "dazzling_shockley_553"},
			want: "cmdweilan@yahoo.com",
		},
		{
			name: "Kimi 显示名 + 打码手机号",
			in:   AccountIdentity{Provider: "Kimi", DisplayName: "登月者3063", MaskedPhone: "173****3063", ID: "dac1v3jacc4ers9rppqg"},
			want: "登月者3063-173****3063",
		},
		{
			name: "DeepSeek 显示名 + 打码手机号",
			in:   AccountIdentity{Provider: "DeepSeek", DisplayName: "杳", MaskedPhone: "180******12", ID: "4e28d9c7-48d3-46eb-bdec-b16544e46ef6"},
			want: "杳-180******12",
		},
		{
			name: "只有显示名时用打码邮箱",
			in:   AccountIdentity{Provider: "DeepSeek", DisplayName: "杳", MaskedEmail: "xy****6@163.com"},
			want: "杳-xy****6@163.com",
		},
		{
			name: "只有显示名",
			in:   AccountIdentity{Provider: "Kimi", DisplayName: "登月者3063"},
			want: "登月者3063",
		},
		{
			name: "完全没有身份时按 id 末 6 位兜底",
			in:   AccountIdentity{Provider: "Kimi", ID: "dac1v3jacc4ers9rppqg"},
			want: "Kimi-9rppqg",
		},
		{
			name: "空身份返回空串",
			in:   AccountIdentity{Provider: "Ollama"},
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveAccountName(tc.in); got != tc.want {
				t.Fatalf("DeriveAccountName() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestDeriveAccountNameFallsBackToShortID 单独守住 id 兜底的格式（末 6 位）。
func TestDeriveAccountNameFallsBackToShortID(t *testing.T) {
	got := DeriveAccountName(AccountIdentity{Provider: "Kimi", ID: "dac1v3jacc4ers9rppqg"})
	if got != "Kimi-9rppqg" {
		t.Fatalf("fallback name = %q, want Kimi-9rppqg", got)
	}
	// uuid 去掉连字符后取末 6 位
	got = DeriveAccountName(AccountIdentity{Provider: "DeepSeek", ID: "4e28d9c7-48d3-46eb-bdec-b16544e46ef6"})
	if got != "DeepSeek-e46ef6" {
		t.Fatalf("uuid fallback name = %q, want DeepSeek-e46ef6", got)
	}
}

// TestNormalizeAccountName 覆盖 trim/空白折叠/邮箱小写/64 字符截断。
func TestNormalizeAccountName(t *testing.T) {
	if got := NormalizeAccountName("  CmdWeilan@Yahoo.com  "); got != "cmdweilan@yahoo.com" {
		t.Fatalf("email must be lowercased, got %q", got)
	}
	if got := NormalizeAccountName("登月者   3063"); got != "登月者 3063" {
		t.Fatalf("whitespace must collapse, got %q", got)
	}
	long := make([]rune, 0, 80)
	for i := 0; i < 80; i++ {
		long = append(long, 'a')
	}
	if got := NormalizeAccountName(string(long)); len([]rune(got)) != 64 {
		t.Fatalf("name must be capped at 64 runes, got %d", len([]rune(got)))
	}
}

// TestDisambiguateAccountName 覆盖"同名不同身份 → 追加 id 后缀"与"同一身份 → 原名"。
func TestDisambiguateAccountName(t *testing.T) {
	taken := map[string]string{
		"登月者3063-173****3063": "global-a",
	}
	if got := DisambiguateAccountName("登月者3063-173****3063", "global-a", taken); got != "登月者3063-173****3063" {
		t.Fatalf("same identity must keep the name, got %q", got)
	}
	got := DisambiguateAccountName("登月者3063-173****3063", "global-b", taken)
	if got == "登月者3063-173****3063" {
		t.Fatalf("a different identity must be disambiguated, got %q", got)
	}
	if want := "登月者3063-173****3063-" + shortIdentityID("global-b"); got != want {
		t.Fatalf("disambiguated name = %q, want %q", got, want)
	}
}
