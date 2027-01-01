package test

import (
	"testing"

	"solomon/internal/server"
)

func TestConcurrentChatEventsArriveInSequenceOrder(t *testing.T) {
	sequences := server.ConcurrentChatRunSequencesForTest(16, 2000)
	for index, sequence := range sequences {
		if want := int64(index + 1); sequence != want {
			t.Fatalf("event %d has sequence %d, want %d", index, sequence, want)
		}
	}
}
