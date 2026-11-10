package browserauth

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// TestDebugfIsSilentByDefault 证明 DevTools 探测日志默认不输出：登录轮询每秒
// 会打好几条，输出到调用方 stderr 会把真正的失败原因挤掉。
func TestDebugfIsSilentByDefault(t *testing.T) {
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(orig)

	t.Setenv("FQS_BROWSERAUTH_DEBUG", "")
	debugf("browserauth: 探测 %d", 1)
	if buf.Len() != 0 {
		t.Fatalf("debug log must be silent by default, got %q", buf.String())
	}

	t.Setenv("FQS_BROWSERAUTH_DEBUG", "1")
	debugf("browserauth: 探测 %d", 1)
	if !strings.Contains(buf.String(), "探测 1") {
		t.Fatalf("debug log must print when enabled, got %q", buf.String())
	}
}
