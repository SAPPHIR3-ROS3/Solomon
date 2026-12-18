//go:build !windows

package wfptest

import "context"

func Available() bool { return false }

func Start(context.Context) error { return nil }
