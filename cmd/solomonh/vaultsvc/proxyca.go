package vaultsvc

import (
	"encoding/base64"
	"errors"
	"log"
	"maps"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Vault entries that only solomonh reads and writes. A daemon that could set
// them would choose a root trusted machine-wide; one that could read the key
// could sign certificates for any host, so neither is ever served.
const (
	reservedPrefix  = "proxy_ca."
	rootCertKey     = "proxy_ca.cert"
	rootKeyKey      = "proxy_ca.key"
	previousRootKey = "proxy_ca.previous"
)

// TrustStore is where the public roots are trusted (LocalMachine\Root).
type TrustStore interface {
	Install(cert []byte) error
	Prune(user string, keep [][]byte) error
}

func reserved(key string) bool { return strings.HasPrefix(key, reservedPrefix) }

var errReserved = &vault.Error{Code: vault.CodeDenied, Message: "this key is managed by solomonh"}

func withoutReserved(entries map[string]string) map[string]string {
	out := maps.Clone(entries)
	maps.DeleteFunc(out, func(key, _ string) bool { return reserved(key) })
	return out
}

// proxyCA makes sure user has a current root, trusted in store, rotates it
// after proxyca.RotateAfter, removes the previous one after the overlap, and
// returns a fresh intermediate with its key.
func (u *userVault) proxyCA(user string, store TrustStore) (vault.Response, error) {
	if store == nil {
		return vault.Response{}, &vault.Error{Code: vault.CodeInternal, Message: "the proxy CA is not available on this platform"}
	}
	now := u.now()
	certDER, keyDER := decoded(u.vault.Entries[rootCertKey]), decoded(u.vault.Entries[rootKeyKey])
	root, key, err := proxyca.ParseRoot(certDER, keyDER)
	if err == nil && proxyca.Owner(root) != user {
		err = errors.New("root belongs to another user")
	}
	if err == nil && now.Sub(root.NotBefore) >= proxyca.RotateAfter {
		err = errors.New("rotation due")
	}
	if err != nil {
		previous := ""
		if root != nil && proxyca.Owner(root) == user && now.Before(root.NotAfter) {
			previous = u.vault.Entries[rootCertKey]
		}
		certDER, keyDER, err = proxyca.NewRoot(user, now)
		if err != nil {
			return vault.Response{}, err
		}
		if err := u.update(func(entries map[string]string) {
			entries[rootCertKey] = base64.StdEncoding.EncodeToString(certDER)
			entries[rootKeyKey] = base64.StdEncoding.EncodeToString(keyDER)
			if previous != "" {
				entries[previousRootKey] = previous
			} else {
				delete(entries, previousRootKey)
			}
		}); err != nil {
			return vault.Response{}, err
		}
		if root, key, err = proxyca.ParseRoot(certDER, keyDER); err != nil {
			return vault.Response{}, err
		}
	}
	keep := [][]byte{certDER}
	if previousDER := decoded(u.vault.Entries[previousRootKey]); previousDER != nil {
		// Intermediates signed by the previous root live at most
		// proxyca.IntermediateLifetime; keep it trusted that long.
		if now.Sub(root.NotBefore) < proxyca.Overlap {
			keep = append(keep, previousDER)
		} else if err := u.update(func(entries map[string]string) { delete(entries, previousRootKey) }); err != nil {
			return vault.Response{}, err
		}
	}
	if err := store.Install(certDER); err != nil {
		return vault.Response{}, &vault.Error{Code: vault.CodeInternal, Message: "trust the proxy CA: " + err.Error()}
	}
	if err := store.Prune(user, keep); err != nil {
		log.Printf("proxy CA for %s: remove old roots: %v", user, err)
	}
	bundle, err := proxyca.Issue(root, key, now)
	if err != nil {
		return vault.Response{}, err
	}
	data, err := bundle.Encode()
	if err != nil {
		return vault.Response{}, err
	}
	return vault.Response{Data: data}, nil
}

func decoded(value string) []byte {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data) == 0 {
		return nil
	}
	return data
}
