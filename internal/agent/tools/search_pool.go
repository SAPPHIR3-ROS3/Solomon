package tools

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
)

const maxSearchWorkers = 8

func searchWorkerCount() int {
	n := maxSearchWorkers
	if c := runtime.NumCPU(); c < n {
		n = c
	}
	if n < 1 {
		n = 1
	}
	return n
}

type headLimiter struct {
	max   int32
	count atomic.Int32
}

func newHeadLimiter(max int) *headLimiter {
	if max <= 0 {
		return nil
	}
	return &headLimiter{max: int32(max)}
}

func (h *headLimiter) allow() bool {
	if h == nil {
		return true
	}
	for {
		cur := h.count.Load()
		if cur >= h.max {
			return false
		}
		if h.count.CompareAndSwap(cur, cur+1) {
			return true
		}
	}
}

func forEachCandidate(ctx context.Context, candidates <-chan fileCandidate, visit func(fileCandidate) bool) {
	var wg sync.WaitGroup
	for w := 0; w < searchWorkerCount(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case c, ok := <-candidates:
					if !ok || !visit(c) {
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}
