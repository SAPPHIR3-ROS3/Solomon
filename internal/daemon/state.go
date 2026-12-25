package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type State struct {
	PIDIdentity  string             `json:"pid_identity,omitempty"`
	ViteIdentity string             `json:"vite_identity,omitempty"`
	Home         string             `json:"home,omitempty"`
	PID          int                `json:"pid"`
	URL          string             `json:"url"`
	LocalURL     string             `json:"localhost_url"`
	Addresses    []ReachableAddress `json:"addresses,omitempty"`
	StartedAt    time.Time          `json:"started_at"`
	Version      string             `json:"version"`
	Commit       string             `json:"commit,omitempty"`
	CommitTime   time.Time          `json:"commit_time,omitempty"`
	SourceTree   string             `json:"source_tree,omitempty"`
	Mode         string             `json:"mode"`
	Vite         string             `json:"vite"`
	ViteURL      string             `json:"vite_url,omitempty"`
	VitePID      int                `json:"vite_pid,omitempty"`
	DevDir       string             `json:"dev_directory,omitempty"`
	GOOS         string             `json:"goos"`
	GoVersion    string             `json:"go_version"`
}

type ReachableAddress struct {
	Kind      string `json:"kind"`
	Interface string `json:"interface,omitempty"`
	URL       string `json:"url"`
}

type Health struct {
	OK      bool      `json:"ok"`
	Server  State     `json:"server"`
	Now     time.Time `json:"now"`
	Uptime  string    `json:"uptime"`
	API     string    `json:"api"`
	GUI     string    `json:"gui"`
	Workers string    `json:"workers"`
	// ActiveRuns counts chat runs in progress, so an installation can wait
	// for them before it stops the daemon.
	ActiveRuns int `json:"active_runs"`
}

func StatePath() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "run", "server", "state.json"), nil
}

func LogPath() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "logs", "server", "server.log"), nil
}

func LoadState() (State, error) {
	path, err := StatePath()
	if err != nil {
		return State{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("read server state: %w", err)
	}
	return state, nil
}

func SaveState(state State) error {
	path, err := StatePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func ClearState() error {
	path, err := StatePath()
	if err != nil {
		return err
	}
	_ = os.Remove(path + ".tmp")
	var removeErr error
	for attempt := 0; attempt < 20; attempt++ {
		removeErr = os.Remove(path)
		if removeErr == nil || errors.Is(removeErr, os.ErrNotExist) {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return removeErr
}
