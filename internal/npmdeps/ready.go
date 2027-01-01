package npmdeps

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"solomon/internal/childproc"
	"solomon/internal/processconsole"
)

type lockedPackage struct {
	Version     string `json:"version"`
	Optional    bool   `json:"optional"`
	DevOptional bool   `json:"devOptional"`
	Peer        bool   `json:"peer"`
}

func Ready(ctx context.Context, npm, dir string) bool {
	if !matchesLock(dir) {
		return false
	}
	command := childproc.CommandContext(ctx, npm, "ls", "--depth=0", "--silent")
	processconsole.ConfigureBackground(command)
	command.Dir = dir
	command.Stdout, command.Stderr = io.Discard, io.Discard
	return command.Run() == nil
}

func matchesLock(dir string) bool {
	locked, err := readLock(filepath.Join(dir, "package-lock.json"))
	if err != nil {
		return false
	}
	installed, err := readLock(filepath.Join(dir, "node_modules", ".package-lock.json"))
	if err != nil {
		return false
	}
	for name, want := range locked {
		got, found := installed[name]
		if !found && !want.Optional && !want.DevOptional && !want.Peer || found && got.Version != want.Version {
			return false
		}
	}
	for name := range installed {
		if _, found := locked[name]; !found {
			return false
		}
	}
	return true
}

func readLock(path string) (map[string]lockedPackage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]lockedPackage `json:"packages"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, err
	}
	for name := range lock.Packages {
		if !strings.HasPrefix(name, "node_modules/") {
			delete(lock.Packages, name)
		}
	}
	return lock.Packages, nil
}
