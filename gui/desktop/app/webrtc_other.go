//go:build !darwin || !cgo

package app

func disableWebRTC() bool { return true }
