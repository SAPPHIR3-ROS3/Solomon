package app

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQuitRepeatsUntilTheAppStops(t *testing.T) {
	stopped := make(chan struct{})
	var requests atomic.Int32
	var once sync.Once
	quitUntilStopped(stopped, time.Millisecond, time.Minute, func() {
		if requests.Add(1) >= 3 {
			once.Do(func() { close(stopped) })
		}
	}, func() { t.Error("forced an app that stopped") })
	if requests.Load() < 3 {
		t.Fatalf("quit requests = %d, want at least 3", requests.Load())
	}
}

func TestQuitForcesAnAppThatIgnoresRequests(t *testing.T) {
	var requests atomic.Int32
	forced := false
	quitUntilStopped(make(chan struct{}), time.Millisecond, 50*time.Millisecond, func() { requests.Add(1) }, func() { forced = true })
	if !forced || requests.Load() == 0 {
		t.Fatalf("forced = %t after %d requests", forced, requests.Load())
	}
}

func TestQuitDoesNothingOnceStopped(t *testing.T) {
	stopped := make(chan struct{})
	close(stopped)
	fail := func() { t.Error("acted on a stopped app") }
	quitUntilStopped(stopped, time.Millisecond, time.Millisecond, fail, fail)
}
