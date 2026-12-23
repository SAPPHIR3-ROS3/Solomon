package service

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

const (
	label  = "org.solomon.solomonh"
	target = "system/" + label
)

// definition returns the launchd job. AbandonProcessGroup leaves the daemons
// of the users running while the service restarts; ProcessType keeps launchd
// from throttling them.
func definition(installed string) (string, fs.FileMode) {
	var path strings.Builder
	_ = xml.EscapeText(&path, []byte(installed))
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key><array><string>%s</string><string>%s</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>AbandonProcessGroup</key><true/>
	<key>ProcessType</key><string>Interactive</string>
	<key>StandardErrorPath</key><string>/var/log/solomonh.log</string>
</dict>
</plist>
`, label, path.String(), RunCommand), 0o644
}

func register(bool) error {
	if err := unregister(); err != nil {
		return err
	}
	// Enabled again if the user switched it off in Login Items.
	_ = run("/bin/launchctl", "enable", target)
	var err error
	// launchd may still be finishing the removal of the previous job.
	for range 20 {
		if err = run("/bin/launchctl", "bootstrap", "system", vault.ServiceDefinition()); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

func loaded() bool { return exec.Command("/bin/launchctl", "print", target).Run() == nil }

func restart() error {
	if !loaded() {
		return register(false)
	}
	return run("/bin/launchctl", "kickstart", "-k", target)
}

func unregister() error {
	if !loaded() {
		return nil
	}
	err := run("/bin/launchctl", "bootout", target)
	for range 40 {
		if !loaded() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	if _, statErr := os.Stat(vault.ServiceDefinition()); errors.Is(statErr, fs.ErrNotExist) {
		return nil
	}
	return err
}
