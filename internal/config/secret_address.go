package config

import (
	"fmt"
	"maps"
	"net"
	"net/url"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Every secret is stored with the address it was entered for, under
// <key>.address. The address in config.toml or mcp.json is only a copy: when it
// no longer matches, the secret is withheld, so editing those files cannot send
// it elsewhere. Entering the secret again, which only someone who knows it can
// do, stores the new address.

const secretAddressSuffix = ".address"

// Addresses that are not a URL.
const (
	// AddressLocal is a program on this computer, such as a stdio MCP server.
	AddressLocal = "local"
	// addressDefault is the built-in endpoint used when no URL is configured.
	addressDefault = "default"
)

// SecretAddressKey is the vault key of the address of the secret at key.
func SecretAddressKey(key string) string { return key + secretAddressSuffix }

// SecretOfAddress returns the secret key whose address is stored at key.
func SecretOfAddress(key string) (string, bool) {
	secret, ok := strings.CutSuffix(key, secretAddressSuffix)
	// mcp.<server>.address is the variable "address" of a server.
	return secret, ok && (secret == WebSearchSecretKey || strings.Count(secret, ".") == 2)
}

// SecretAddress is the form of a URL that is stored and compared: the scheme,
// host and port. A secret may move between paths of the same server.
func SecretAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return addressDefault
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	port := parsed.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[parsed.Scheme]
	}
	return parsed.Scheme + "://" + net.JoinHostPort(strings.ToLower(strings.TrimSuffix(parsed.Hostname(), ".")), port)
}

// AddressProblem explains why a secret saved for one address is not used for
// another, or returns "". An empty saved address is one not recorded yet.
func AddressProblem(saved, current string) string {
	if saved == "" || saved == current {
		return ""
	}
	return fmt.Sprintf("its secret was saved for %s and is not sent to %s: restore the address or enter the secret again", saved, current)
}

// CheckSecretChanges refuses to change the address of a secret without
// supplying the secret, for changes that come from another process.
func CheckSecretChanges(changes map[string]string) error {
	for key, address := range changes {
		secret, ok := SecretOfAddress(key)
		if !ok {
			continue
		}
		if value, given := changes[secret]; !given || (value == "") != (address == "") {
			return fmt.Errorf("the address of %q can only change together with its value", secret)
		}
	}
	return nil
}

// withAddresses adds to changes the address of every secret in them.
func withAddresses(r *Root, changes map[string]string) map[string]string {
	out := maps.Clone(changes)
	for key, value := range changes {
		if value == "" {
			out[SecretAddressKey(key)] = ""
		}
	}
	for _, field := range secretFields(r) {
		if value := changes[field.key]; value != "" {
			out[SecretAddressKey(field.key)] = field.address
		}
	}
	return out
}

// withhold keeps the stored secret of field out of r.
func (r *Root) withhold(field secretField, problem string) {
	*field.value = ""
	*field.problem = problem
	if r.withheldSecrets == nil {
		r.withheldSecrets = map[string]bool{}
	}
	r.withheldSecrets[field.key] = true
}

// markEntered makes the next save store the credentials of the provider even
// when they equal the stored ones: they were just entered for its address.
func markEntered(r *Root, name string) {
	for _, field := range providerSecretFields(name, r.Providers[name]) {
		if *field.value != "" && !vault.IsPlaceholder(*field.value) {
			delete(r.secretSnapshot, field.key)
			delete(r.secretsInFile, field.key)
		}
	}
}

// HasSecretBackend reports whether this process keeps secrets in the vault.
func HasSecretBackend() bool { return CurrentSecretBackend() != nil }

// WebSearchProblemName is how SecretProblems names the web search key.
const WebSearchProblemName = "Web search"

// SecretProblems lists the secrets that are withheld, by provider or feature.
func SecretProblems(r *Root) map[string]string {
	out := map[string]string{}
	if r == nil {
		return out
	}
	if r.webSearchProblem != "" {
		out[WebSearchProblemName] = r.webSearchProblem
	}
	for name, p := range r.Providers {
		if p != nil && p.SecretProblem != "" {
			out[name] = p.SecretProblem
		}
	}
	return out
}
