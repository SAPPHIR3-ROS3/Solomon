package tools

import (
	"time"

	"solomon/internal/approvalwait"
)

func SetScriptPromotionForTest(started func(promote func())) func() {
	previous := newScriptPromotion
	newScriptPromotion = func(promote func()) *approvalwait.Budget {
		started(promote)
		return approvalwait.NewBudget(time.Hour, promote)
	}
	return func() { newScriptPromotion = previous }
}
