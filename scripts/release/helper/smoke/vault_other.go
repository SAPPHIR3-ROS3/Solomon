//go:build !windows

package main

import (
	"context"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
)

// Only Windows has the vault service yet.
type vaultCheck struct{}

func newVaultCheck(context.Context, string, []byte) (vaultCheck, error) { return vaultCheck{}, nil }

func (vaultCheck) servedBy(install.Release) bool       { return false }
func (vaultCheck) check(context.Context) error         { return nil }
func (vaultCheck) restartDaemon(context.Context) error { return nil }
func (vaultCheck) close()                              {}

func serviceReady(string) error { return nil }
func restartService() error     { return nil }
