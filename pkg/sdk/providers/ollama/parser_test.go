package ollama

import (
	"errors"
	"testing"
)

// TestOllamaMissingMetersIsAState 证明"没有额度条"是可识别的状态（按量付费），
// 不是解析错误，且账单页的 Pay as you go 能被识别。
func TestOllamaMissingMetersIsAState(t *testing.T) {
	empty := `<html><body><div>Settings</div></body></html>`
	_, err := ParseOllamaQuota(empty)
	if !errors.Is(err, ErrMissingMeters) {
		t.Fatalf("missing meters must be typed, got %v", err)
	}

	billing := `<html><body><span class="font-semibold">Current plan: Pay as you go</span>` +
		`<p>Save up to 66% on usage credits with a subscription.</p></body></html>`
	if !OllamaPagePayAsYouGo(billing) {
		t.Fatal("billing page must be detected as pay-as-you-go")
	}
	subscribed := `<html><body><span>Current plan: Pro</span></body></html>`
	if OllamaPagePayAsYouGo(subscribed) {
		t.Fatal("a Pro plan must not be treated as pay-as-you-go")
	}
}
