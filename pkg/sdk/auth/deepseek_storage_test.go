package auth

import (
	"strings"
	"testing"
)

// TestDeepSeekSnapshotAuthTokenUsesUserTokenKey 守住 40003 那次事故：
// 快照里存在与 userToken 同形状的追踪 id（smidV2，63 字符），按"第一个 token
// 形状匹配"取值会把它当凭据写进配置。同步必须只认 userToken 存储键。
func TestDeepSeekSnapshotAuthTokenUsesUserTokenKey(t *testing.T) {
	good := "FVEwezorHxAusKn3wjsKUy4WlLdS3zq7x9mP0rT2vB8yN6cK4dJ1hG5fA3sE" // 64 字符
	snapshot := `{"l":{` +
		`"smidV2":"20261105190707997c44a9d1a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4"` + `,` +
		`"userToken":"{\"value\":\"` + good + `\",\"__version\":\"0\"}"` + `,` +
		`"theme":"system"},` +
		`"s":{}}`

	tok, ok := deepSeekSnapshotAuthToken(snapshot)
	if !ok {
		t.Fatal("userToken must be extracted from the snapshot")
	}
	if tok != good {
		t.Fatalf("extracted %q, want the userToken value", tok)
	}
	if strings.Contains(tok, "smid") || len(tok) == 63 {
		t.Fatalf("must not extract the tracking id, got %q", tok)
	}
	// 候选列表里确实还有别的 token 形状字符串——这正是旧实现的取值来源。
	if cands := deepSeekStorageCandidates(snapshot); len(cands) < 2 {
		t.Fatalf("fixture must contain more than one token-shaped value, got %v", cands)
	}
	// 缺少 userToken 键时不得退化为"随便取一个"。
	if _, ok := deepSeekSnapshotAuthToken(`{"l":{"smidV2":"abc"},"s":{}}`); ok {
		t.Fatal("a snapshot without userToken must not yield a credential")
	}
}
