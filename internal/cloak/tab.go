package cloak

import (
	"context"
	"time"
)

func CloseTabQuiet(browser Browser, tabID, intent string) {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = browser.CloseTab(cleanupCtx, tabID, intent)
}
