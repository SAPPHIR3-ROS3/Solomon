//go:build !windows

package server

import (
	"context"
	"errors"
	"net/http"
)

var errVaultPlatform = errors.New("the vault is not available on this platform yet")

func vaultPeerIsCurrentUser(*http.Request) error { return errVaultPlatform }

func authorizeVaultPasswordChange(context.Context) error { return errVaultPlatform }
