package isolation

import (
	"bytes"
	"fmt"
	"os/exec"
	"sync"
)

var activations sync.Map
var afterWait sync.Map

func Start(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	if value, ok := activations.LoadAndDelete(cmd); ok {
		if err := value.(func() error)(); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return fmt.Errorf("activate isolated process: %w", err)
		}
	}
	return nil
}

func CombinedOutput(cmd *exec.Cmd) ([]byte, error) {
	if cmd.Stdout != nil || cmd.Stderr != nil {
		return nil, fmt.Errorf("isolated output is already configured")
	}
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := Start(cmd); err != nil {
		return output.Bytes(), err
	}
	err := cmd.Wait()
	if syncErr := finishWait(cmd); err == nil {
		err = syncErr
	}
	return output.Bytes(), err
}

func finishWait(cmd *exec.Cmd) error {
	value, ok := afterWait.LoadAndDelete(cmd)
	if !ok {
		return nil
	}
	return value.(func() error)()
}
