//go:build !windows && !linux && !darwin

package server

import (
	"context"
	"errors"
	"net/http"
)

var errVaultPlatform = errors.New("the vault is not available on this platform")

func vaultPeerIsCurrentUser(*http.Request) error { return errVaultPlatform }

func authorizeVaultPasswordChange(context.Context) error { return errVaultPlatform }
