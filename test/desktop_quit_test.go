package test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/lifecycle"
)

func TestQuitRepeatsUntilTheAppStops(t *testing.T) {
	stopped := make(chan struct{})
	var requests atomic.Int32
	var once sync.Once
	lifecycle.QuitUntilStopped(stopped, time.Millisecond, time.Minute, func() {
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
	lifecycle.QuitUntilStopped(make(chan struct{}), time.Millisecond, 50*time.Millisecond, func() { requests.Add(1) }, func() { forced = true })
	if !forced || requests.Load() == 0 {
		t.Fatalf("forced = %t after %d requests", forced, requests.Load())
	}
}

func TestQuitDoesNothingOnceStopped(t *testing.T) {
	stopped := make(chan struct{})
	close(stopped)
	fail := func() { t.Error("acted on a stopped app") }
	lifecycle.QuitUntilStopped(stopped, time.Millisecond, time.Millisecond, fail, fail)
}
