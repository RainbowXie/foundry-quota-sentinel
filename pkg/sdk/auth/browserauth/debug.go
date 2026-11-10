package browserauth

import (
	"log"
	"os"
	"strings"
)

// debugEnabled 由 FQS_BROWSERAUTH_DEBUG 控制。
// DevTools 探测日志在登录轮询里每秒会打好几条，默认输出会把调用方的
// stderr 淹没（登录失败原因就是这样被挤掉的），因此默认关闭。
func debugEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("FQS_BROWSERAUTH_DEBUG"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// debugf 只用于过程性日志；真正的失败仍走 log.Printf 直接输出。
var debugf = func(format string, args ...any) {
	if !debugEnabled() {
		return
	}
	log.Printf(format, args...)
}
