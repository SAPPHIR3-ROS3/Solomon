//go:build !windows

package proxyca

import "errors"

// Store is the OS certificate store. Only Windows needs it: other platforms
// trust the proxy CA through environment variables.
type Store struct{}

var errUnsupported = errors.New("the proxy CA certificate store is only used on Windows")

func (Store) Install([]byte) error         { return errUnsupported }
func (Store) Prune(string, [][]byte) error { return errUnsupported }
