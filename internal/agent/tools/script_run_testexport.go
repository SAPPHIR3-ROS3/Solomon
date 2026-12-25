package tools

import "time"

func SetScriptPromotionForTest(after time.Duration) func() {
	previous := promoteScriptAfter
	promoteScriptAfter = after
	return func() { promoteScriptAfter = previous }
}
