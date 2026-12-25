package server

import (
	"context"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
)

type (
	State            = daemon.State
	Health           = daemon.Health
	ReachableAddress = daemon.ReachableAddress
)

func StatePath() (string, error) { return daemon.StatePath() }

func LogPath() (string, error) { return daemon.LogPath() }

func LoadState() (State, error) { return daemon.LoadState() }

func SaveState(state State) error { return daemon.SaveState(state) }

func ClearState() error { return daemon.ClearState() }

func LoadRunningState(ctx context.Context) (State, error) { return daemon.LoadRunningState(ctx) }

func EnsureRunning(ctx context.Context, cliPath string) (State, error) {
	return daemon.EnsureRunning(ctx, cliPath)
}

func ReadHealth(ctx context.Context, state State) (Health, error) {
	return daemon.ReadHealth(ctx, state)
}

func RunningVersion() string { return daemon.RunningVersion() }
