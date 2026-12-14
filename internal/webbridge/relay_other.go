//go:build !linux && !windows

package webbridge

func RunProxyChild([]string) int { return 1 }
