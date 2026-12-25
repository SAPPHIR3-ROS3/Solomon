package tools

import (
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
)

func SetScriptPromotionForTest(started func(promote func())) func() {
	previous := newScriptPromotion
	newScriptPromotion = func(promote func()) *approvalwait.Budget {
		started(promote)
		return approvalwait.NewBudget(time.Hour, promote)
	}
	return func() { newScriptPromotion = previous }
}
