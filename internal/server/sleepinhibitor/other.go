//go:build !linux && !darwin && !windows

package sleepinhibitor

import "errors"

func Acquire() (func(), error) {
	return nil, errors.New("preventing sleep is currently supported on Linux, macOS and Windows")
}
