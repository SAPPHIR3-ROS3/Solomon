package config

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/vaultfile"
	"github.com/gofrs/flock"
)

// SecretBackend keeps the secrets that config.toml must not hold. The daemon
// solomonh launched uses the vault itself; other Solomon processes reach it
// through the daemon and see placeholders (see vault.Placeholder).
type SecretBackend interface {
	// Entries returns every stored secret by vault key: real values in the
	// daemon, placeholders elsewhere.
	Entries(ctx context.Context) (map[string]string, error)
	// Apply sets each key; an empty value deletes it.
	Apply(ctx context.Context, changes map[string]string) error
}

// ErrDaemonOff is the error of a backend that needs a daemon that is not running.
var ErrDaemonOff = errors.New("the Solomon daemon is not running")

var secretBackend struct {
	sync.Mutex
	backend SecretBackend
}

// SetSecretBackend selects where secrets live; nil keeps them in config.toml.
func SetSecretBackend(backend SecretBackend) {
	secretBackend.Lock()
	secretBackend.backend = backend
	secretBackend.Unlock()
}

// CurrentSecretBackend returns the backend SetSecretBackend chose, or nil.
func CurrentSecretBackend() SecretBackend {
	secretBackend.Lock()
	defer secretBackend.Unlock()
	return secretBackend.backend
}

// Provider secret fields, also the last part of their vault key.
const (
	SecretAPIKey       = "api_key"
	SecretOAuthAccess  = "oauth_access"
	SecretOAuthRefresh = "oauth_refresh"
	SecretOAuthAccount = "oauth_account"
	// WebSearchSecretKey is the vault key of the web search API key.
	WebSearchSecretKey = "web_search.api_key"
)

// ProviderSecretKey is the vault key of one provider secret. Characters a
// key may not hold (spaces, dots) become "_", followed by a short hash of the
// real name so two providers never share a key.
func ProviderSecretKey(provider, field string) string {
	return "provider." + keySegment(provider) + "." + field
}

// MCPSecretKey is the vault key of an environment variable, header or other
// credential of an MCP server. Each configuration file has its own space:
// "mcp" for ~/.solomon/mcp.json, "mcp-<file>-<id>" for the others.
func MCPSecretKey(space, server, name string) string {
	return space + "." + MCPServerSegment(server) + "." + keySegment(name)
}

// MCPServerSegment is the part of an MCP secret key that names the server.
func MCPServerSegment(server string) string { return keySegment(server) }

// IsMCPKey reports whether key belongs to an MCP configuration file.
func IsMCPKey(key string) bool {
	return strings.HasPrefix(key, "mcp.") || strings.HasPrefix(key, "mcp-")
}

func keySegment(name string) string {
	segment := invalidKeyChars.ReplaceAllString(name, "_")
	if len(segment) > maxKeySegment {
		segment = segment[:maxKeySegment]
	}
	if segment != name || segment == "" {
		sum := sha256.Sum256([]byte(name))
		segment += "-" + hex.EncodeToString(sum[:4])
	}
	return segment
}

// maxKeySegment keeps a whole key under the vault's 200 characters.
const maxKeySegment = 60

// SecretEntries returns the stored secrets; see SecretBackend.
func SecretEntries(ctx context.Context) (map[string]string, error) {
	backend := CurrentSecretBackend()
	if backend == nil {
		return nil, errors.New("this process has no access to the vault")
	}
	return backend.Entries(ctx)
}

// ApplySecrets stores each secret; an empty value deletes it.
func ApplySecrets(ctx context.Context, changes map[string]string) error {
	backend := CurrentSecretBackend()
	if backend == nil {
		return errors.New("this process has no access to the vault")
	}
	return backend.Apply(ctx, changes)
}

var invalidKeyChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

type secretField struct {
	key     string
	value   *string
	address string
	problem *string
}

func secretFields(r *Root) []secretField {
	if r == nil {
		return nil
	}
	fields := []secretField{{WebSearchSecretKey, &r.WebSearchAPIKey, SecretAddress(r.WebSearchBaseURL), &r.webSearchProblem}}
	for name, p := range r.Providers {
		fields = append(fields, providerSecretFields(name, p)...)
	}
	return fields
}

func providerSecretFields(name string, p *Provider) []secretField {
	if p == nil {
		return nil
	}
	address := SecretAddress(p.BaseURL)
	return []secretField{
		{ProviderSecretKey(name, SecretAPIKey), &p.APIKey, address, &p.SecretProblem},
		{ProviderSecretKey(name, SecretOAuthAccess), &p.OAuthAccessToken, address, &p.SecretProblem},
		{ProviderSecretKey(name, SecretOAuthRefresh), &p.OAuthRefreshToken, address, &p.SecretProblem},
		{ProviderSecretKey(name, SecretOAuthAccount), &p.OAuthAccountID, address, &p.SecretProblem},
	}
}

func secretContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 15*time.Second)
}

// hydrateSecrets fills r from the backend. The vault is authoritative: a value
// in config.toml is copied there only when the vault lacks the key, and is
// then removed from config.toml. The exception is a key listed in
// pending_vault_secrets: it changed while the vault was unavailable, so
// config.toml holds the newer value. A secret whose address changed is withheld
// (secret_address.go), unless config.toml holds it again. It reports whether
// config.toml must be rewritten because its secrets now live in the backend.
func hydrateSecrets(r *Root) bool {
	backend := CurrentSecretBackend()
	if backend == nil || r == nil {
		return false
	}
	if keepingVault() {
		forgetFileSecrets(r)
		defer recallExpiries(r)
	}
	ctx, cancel := secretContext()
	defer cancel()
	entries, err := backend.Entries(ctx)
	if err != nil {
		// Loads are frequent; report each new reason once. A daemon that is off,
		// as during an installation, is not a fault.
		last, _ := lastSecretError.Swap(secretFailure{err}).(secretFailure)
		if last.err == nil || last.err.Error() != err.Error() {
			level := logging.WARNING_LOG_LEVEL
			if errors.Is(err, ErrDaemonOff) {
				level = logging.DEBUG_LOG_LEVEL
			}
			logging.Log(level, "secrets unavailable; using config.toml only", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
		return false
	}
	lastSecretError.Store(secretFailure{})
	pending := pendingSecrets(r)
	rewrite := len(r.PendingVaultSecrets) > 0
	changes := map[string]string{}
	known := map[string]string{}
	addresses := map[string]string{}
	// entered marks, by its problem field, a provider whose credentials
	// config.toml holds again for the new address.
	entered := map[*string]bool{}
	for _, p := range r.Providers {
		// Applied before each request as well; the address must be final here.
		EnsureChatGPTSubBaseURL(p)
	}
	for _, field := range secretFields(r) {
		local := *field.value
		if vault.IsPlaceholder(local) {
			local = ""
		}
		if local != "" {
			rewrite = true
		}
		stored, ok := entries[field.key]
		saved := entries[SecretAddressKey(field.key)]
		_, newer := pending[field.key]
		problem := ""
		if ok {
			problem = AddressProblem(saved, field.address)
		}
		if problem != "" && !newer && local == "" {
			r.withhold(field, problem)
			continue
		}
		if ok {
			known[field.key] = stored
			// Only the process that holds the vault records a missing address.
			if saved == "" && !vault.IsPlaceholder(stored) {
				addresses[SecretAddressKey(field.key)] = field.address
			}
		}
		if newer {
			delete(pending, field.key)
			if local != stored || problem != "" {
				changes[field.key] = local
			}
		} else if problem != "" {
			changes[field.key] = local
			entered[field.problem] = true
		} else if ok {
			local = stored
		} else if local != "" {
			changes[field.key] = local
		}
		*field.value = local
	}
	for _, field := range secretFields(r) {
		if entered[field.problem] {
			*field.problem = ""
			if r.withheldSecrets[field.key] {
				delete(r.withheldSecrets, field.key)
				changes[field.key] = ""
			}
		}
	}
	// What is left belongs to providers removed while the vault was away.
	for key := range pending {
		if stored, ok := entries[key]; ok {
			known[key] = stored
			changes[key] = ""
		}
	}
	maps.Copy(addresses, withAddresses(r, changes))
	if len(addresses) > 0 {
		if err := backend.Apply(ctx, addresses); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "moving secrets from config.toml to the vault failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			r.secretSnapshot = known
			return false
		}
	}
	if len(changes) > 0 {
		logging.Log(logging.INFO_LOG_LEVEL, "moved secrets from config.toml to the vault", logging.LogOptions{Params: map[string]any{"count": len(changes)}})
	}
	r.PendingVaultSecrets = nil
	r.secretSnapshot = snapshotSecrets(r)
	return rewrite
}

func configSecretKey(key string) bool {
	return vaultfile.ValidKey(key) && (key == WebSearchSecretKey || strings.HasPrefix(key, "provider."))
}

func snapshotSecrets(r *Root) map[string]string {
	out := map[string]string{}
	for _, field := range secretFields(r) {
		if *field.value != "" {
			out[field.key] = *field.value
		}
	}
	return out
}

// pendingSecrets returns the pending keys of r with their config.toml values,
// empty for a removed secret. Names that are not config secrets are ignored.
func pendingSecrets(r *Root) map[string]string {
	if len(r.PendingVaultSecrets) == 0 {
		return nil
	}
	values := snapshotSecrets(r)
	out := map[string]string{}
	for _, key := range r.PendingVaultSecrets {
		if configSecretKey(key) {
			out[key] = values[key]
		}
	}
	return out
}

// pendingSecretsOnDisk reads the pending secrets config.toml holds now; r may
// have been loaded before another save left them there.
func pendingSecretsOnDisk() map[string]string {
	values, pending := secretsOnDisk()
	out := map[string]string{}
	for _, key := range pending {
		if configSecretKey(key) {
			out[key] = values[key]
		}
	}
	return out
}

// storeSecrets sends the secrets of r that changed to the backend and returns
// the ones config.toml may hold: none once the backend has them. While the
// vault is unavailable a new secret is refused, config.toml keeps only what it
// already held, and r.PendingVaultSecrets names what the vault must still
// learn, such as a removed provider. Where no vault can exist config.toml is
// the store. The caller holds the config lock.
func storeSecrets(r *Root) (map[string]string, error) {
	if r == nil || !vaultRequired() {
		return snapshotSecrets(r), nil
	}
	backend := CurrentSecretBackend()
	known := r.secretSnapshot
	if known == nil {
		known = r.secretsInFile
	}
	current := snapshotSecrets(r)
	changes := map[string]string{}
	for key, value := range current {
		if !vault.IsPlaceholder(value) && known[key] != value {
			changes[key] = value
		}
	}
	for key := range known {
		if _, ok := current[key]; !ok {
			changes[key] = ""
		}
	}
	waiting := map[string]bool{}
	for _, field := range secretFields(r) {
		waiting[field.key] = *field.problem != ""
	}
	for key := range r.withheldSecrets {
		if waiting[key] {
			continue
		}
		// Its provider was removed or set up again.
		if current[key] == "" {
			changes[key] = ""
		}
		delete(r.withheldSecrets, key)
	}
	carried := map[string]string{}
	for key, value := range pendingSecretsOnDisk() {
		if _, ok := changes[key]; !ok {
			carried[key], changes[key] = value, value
		}
	}
	setSecrets(r, carried)
	var failed error
	if backend != nil {
		if failed = applySecrets(r, backend, changes); failed == nil {
			r.PendingVaultSecrets = nil
			r.secretSnapshot = snapshotSecrets(r)
			return nil, nil
		}
	} else {
		ctx, cancel := secretContext()
		defer cancel()
		failed = vaultUsable(ctx)
	}
	if len(changes) > 0 {
		logging.Log(logging.WARNING_LOG_LEVEL, "saving secrets to the vault failed", logging.LogOptions{Params: map[string]any{"err": failed.Error()}})
	}
	allowed, _ := secretsOnDisk()
	for key, value := range changes {
		if value != "" && allowed[key] != value {
			return nil, vaultUnavailable(failed)
		}
	}
	for key, value := range changes {
		if value == "" {
			delete(allowed, key)
			delete(known, key)
		}
	}
	r.PendingVaultSecrets = slices.Sorted(maps.Keys(changes))
	return allowed, nil
}

func applySecrets(r *Root, backend SecretBackend, changes map[string]string) error {
	ctx, cancel := secretContext()
	defer cancel()
	refreshed := map[string]string{}
	if r.secretSnapshot == nil && r.secretsInFile != nil {
		// The backend was unavailable when r was loaded: apart from the
		// changes, the vault wins as in hydrateSecrets.
		entries, err := backend.Entries(ctx)
		if err != nil {
			return err
		}
		changes = maps.Clone(changes)
		for _, field := range secretFields(r) {
			if _, ok := changes[field.key]; ok {
				continue
			}
			if stored, ok := entries[field.key]; ok {
				if problem := AddressProblem(entries[SecretAddressKey(field.key)], field.address); problem != "" {
					r.withhold(field, problem)
					continue
				}
				refreshed[field.key] = stored
			} else if *field.value != "" && !vault.IsPlaceholder(*field.value) {
				changes[field.key] = *field.value
			}
		}
	}
	if len(changes) > 0 {
		if err := backend.Apply(ctx, withAddresses(r, changes)); err != nil {
			return err
		}
	}
	setSecrets(r, refreshed)
	return nil
}

func setSecrets(r *Root, values map[string]string) {
	for _, field := range secretFields(r) {
		if value, ok := values[field.key]; ok && *field.value != value {
			*field.value = value
		}
	}
}

// removePlaintextSecrets rewrites config.toml without secrets after
// hydrateSecrets moved them, and scrubs older backups. It skips the rewrite
// when another process holds the config lock; the next load retries.
func removePlaintextSecrets(r *Root) {
	cfgPath, err := paths.ConfigPath()
	if err != nil {
		return
	}
	lock := flock.New(filepath.Join(filepath.Dir(cfgPath), "config.lock"))
	locked, err := lock.TryLock()
	if err != nil || !locked {
		return
	}
	defer lock.Unlock()
	if err := saveUnlocked(r); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "removing secrets from config.toml failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return
	}
	scrubConfigBackups(filepath.Dir(cfgPath))
}

var backupSecretLine = regexp.MustCompile(`(?m)^[ \t]*(api_key|oauth_access_token|oauth_refresh_token|oauth_account_id|web_search_api_key)[ \t]*=.*(\r?\n|$)`)

// scrubConfigBackups removes secret lines from config backups written before
// the secrets moved to the vault.
func scrubConfigBackups(configDir string) {
	home, err := paths.SolomonHome()
	if err != nil {
		return
	}
	for _, dir := range []string{filepath.Join(home, "backup"), configDir} {
		matches, _ := filepath.Glob(filepath.Join(dir, "config.toml.*.bak"))
		for _, path := range matches {
			data, err := os.ReadFile(path)
			if err != nil || !backupSecretLine.Match(data) {
				continue
			}
			if err := os.WriteFile(path, backupSecretLine.ReplaceAll(data, nil), 0o600); err != nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "removing secrets from a config backup failed", logging.LogOptions{Params: map[string]any{"path": path, "err": err.Error()}})
			}
		}
	}
}

// relayBearer is the OAuth bearer of a provider whose secrets are
// placeholders: the daemon resolves it, refreshing the token when needed,
// as it relays the request. Such a process never refreshes tokens itself.
func relayBearer(p *Provider) (string, bool) {
	if p == nil || !(vault.IsPlaceholder(p.OAuthAccessToken) || vault.IsPlaceholder(p.OAuthRefreshToken) || vault.IsPlaceholder(p.APIKey)) {
		return "", false
	}
	return vault.Placeholder(ProviderSecretKey(p.Name, SecretOAuthAccess), ""), true
}
