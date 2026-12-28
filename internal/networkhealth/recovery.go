package networkhealth

import (
	"context"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/fifolock"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const reuseLifetime = 30 * time.Second

type recent struct {
	diagnosis Diagnosis
	expires   time.Time
}

type Recovery struct {
	Checks Checks
	lock   fifolock.Mutex
	recent map[string]recent
}

var Default = &Recovery{Checks: SystemChecks()}

func (r *Recovery) Recover(ctx context.Context, failure error, hostKey string, repair bool) Diagnosis {
	found, ok := failureTarget(failure, hostKey)
	if !ok || r.lock.Lock(ctx) != nil {
		return Diagnosis{}
	}
	defer r.lock.Unlock()
	if last, exists := r.recent[found.host]; exists && time.Now().Before(last.expires) && (repair || !last.diagnosis.Repaired) {
		return last.diagnosis
	}
	diagnosis := r.Checks.Diagnose(ctx, failure, hostKey, repair)
	if !diagnosis.Found() {
		return diagnosis
	}
	if r.recent == nil {
		r.recent = map[string]recent{}
	}
	r.recent[found.host] = recent{diagnosis, time.Now().Add(reuseLifetime)}
	logging.Log(logging.INFO_LOG_LEVEL, "network diagnosis", logging.LogOptions{Params: map[string]any{
		"host": diagnosis.Host, "cause": string(diagnosis.Cause), "repaired": diagnosis.Repaired,
		"checks": strings.Join(diagnosis.Steps, " "), "error": failure.Error(),
	}})
	switch {
	case diagnosis.Repaired:
		logging.RecordNotification("system", diagnosis.Summary())
	case diagnosis.NeedsReport():
		logging.RecordProblem(diagnosis.Summary())
	}
	return diagnosis
}

const onlineProbeInterval = 2 * time.Second

// WaitOnline blocks until the internet can be reached again. It returns false
// when limit passes or ctx ends first.
func (r *Recovery) WaitOnline(ctx context.Context, limit time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	probe := time.NewTicker(onlineProbeInterval)
	defer probe.Stop()
	for !r.Checks.Online(ctx) {
		select {
		case <-ctx.Done():
			return false
		case <-probe.C:
		}
	}
	if r.lock.Lock(ctx) != nil {
		return false
	}
	defer r.lock.Unlock()
	for host, last := range r.recent {
		if last.diagnosis.Cause == Offline {
			delete(r.recent, host)
		}
	}
	return true
}
