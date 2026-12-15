//go:build !windows

package wfptest

import "context"

const PipeEnv = "SOLOMON_WFP_PIPE"

func Available() bool { return false }

func Start(context.Context) error { return nil }
