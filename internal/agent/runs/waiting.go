package runs

import "time"

func (r *Run) SetWaiting(waiting bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if waiting {
		if r.waits++; r.waits > 1 {
			return
		}
		r.waitStart = time.Now()
	} else {
		if r.waits == 0 {
			return
		}
		if r.waits--; r.waits > 0 {
			return
		}
		r.waited += time.Since(r.waitStart)
	}
	for _, hook := range r.waitHooks {
		hook(waiting)
	}
}

func (r *Run) OnWaiting(hook func(waiting bool)) func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waitHooks == nil {
		r.waitHooks = map[int]func(bool){}
	}
	id := r.nextHook
	r.nextHook++
	r.waitHooks[id] = hook
	if r.waits > 0 {
		hook(true)
	}
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.waitHooks, id)
	}
}

func (r *Run) elapsedLocked(now time.Time) time.Duration {
	elapsed := now.Sub(r.Started) - r.waited
	if r.waits > 0 && now.After(r.waitStart) {
		elapsed -= now.Sub(r.waitStart)
	}
	return max(elapsed, 0)
}
