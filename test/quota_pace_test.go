package test

import (
	"encoding/json"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
)

func TestQuotaBarsCarryTheirWindow(t *testing.T) {
	const reset = int64(4083998400000)
	for _, test := range []struct {
		name, kind, body string
		resetsAt         int64
		seconds          int64
	}{
		{"ChatGPT", "chatgpt", `{"rate_limit":{"primary_window":{"used_percent":9,"limit_window_seconds":18000,"reset_at":4083998400}}}`, reset, 18000},
		{"Claude", "claude", `{"seven_day":{"utilization":8,"resets_at":"2099-06-01T12:00:00+00:00"}}`, reset, 604800},
		{"Claude without a started window", "claude", `{"five_hour":{"utilization":0,"resets_at":null}}`, 0, 18000},
		{"Cursor", "cursor", `{"billingCycleStart":"4081320000000","billingCycleEnd":"4083998400000","planUsage":{"autoPercentUsed":6}}`, reset, 2678400},
		{"Cursor without a start", "cursor", `{"billingCycleEnd":4083998400000,"planUsage":{"autoPercentUsed":6}}`, 0, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			var payload any
			if err := json.Unmarshal([]byte(test.body), &payload); err != nil {
				t.Fatal(err)
			}
			bars := quota.QuotaBarsForTest(payload, test.kind)
			if len(bars) == 0 || bars[0].ResetsAt != test.resetsAt || bars[0].WindowSeconds != test.seconds {
				t.Fatalf("unexpected window: %+v", bars)
			}
		})
	}
}
