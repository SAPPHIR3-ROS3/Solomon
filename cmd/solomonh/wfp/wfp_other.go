//go:build !windows

package wfp

import (
	"context"
	"fmt"
)

func RunService(context.Context) error {
	return fmt.Errorf("WFP service is only supported on Windows")
}

func Apply(string) (func(), error) {
	return nil, fmt.Errorf("WFP filtering is only supported on Windows")
}

func Install(string) error {
	return fmt.Errorf("WFP service is only supported on Windows")
}

func Ready(string) error {
	return fmt.Errorf("WFP service is only supported on Windows")
}

func Restart(string) error {
	return nil
}
