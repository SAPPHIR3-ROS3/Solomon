//go:build !linux && !darwin && !windows

package tcppeer

import "errors"

func Connections() ([]Connection, error) { return nil, errors.ErrUnsupported }
