package main

import (
	"os"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
)

type hiddenInput struct {
	mu      sync.Mutex
	closed  bool
	restore func()
}

func (h *hiddenInput) set(hidden bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || hidden == (h.restore != nil) {
		return
	}
	if !hidden {
		h.restore()
		h.restore = nil
		return
	}
	if restore, err := secureinput.Hide(int(os.Stdin.Fd())); err == nil {
		h.restore = restore
	}
}

func (h *hiddenInput) close() {
	h.set(false)
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
}
