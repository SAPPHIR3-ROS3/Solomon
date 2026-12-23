// Package vaultsvc is the solomonh side of the secrets vault: one encrypted
// vault per OS user, served over the platform channel to verified Solomon
// daemons. The platform layer authenticates the caller and resolves its vault
// directory; this file holds the platform independent request handling.
package vaultsvc

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/vaultfile"
)

const (
	vaultName   = "secrets.vault"
	keyName     = "key"
	nextKeyName = "key.next"
)

// Caller is an authenticated vault client: its OS user and the vault
// directory the platform layer resolved and secured for that user.
type Caller struct {
	User string
	Dir  string
}

// authorizationWindow is how long an administrator authorization lets a user
// change its master password.
const authorizationWindow = 2 * time.Minute

// Service keeps the unlocked vaults in memory until lock or restart.
type Service struct {
	mu         sync.Mutex
	users      map[string]*userVault
	authorized map[string]time.Time
	now        func() time.Time
	// Trust receives the proxy CA roots; nil where the platform has none.
	Trust TrustStore
}

type userVault struct {
	mu    sync.Mutex
	dir   string
	vault *vaultfile.Vault
	now   func() time.Time
}

func NewService() *Service {
	return &Service{users: map[string]*userVault{}, authorized: map[string]time.Time{}, now: time.Now, Trust: defaultTrust()}
}

// Authorize lets user change its master password once within the window.
// The platform layer calls it only for an elevated administrator request.
func (s *Service) Authorize(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authorized[user] = s.now().Add(authorizationWindow)
}

func (s *Service) consumeAuthorization(user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.authorized[user]
	delete(s.authorized, user)
	return ok && s.now().Before(until)
}

// Handle answers one request of caller.
func (s *Service) Handle(caller Caller, request vault.Request) vault.Response {
	if request.Protocol != vault.ProtocolVersion {
		return failure(vault.CodeProtocol, fmt.Sprintf("solomonh speaks vault protocol %d, the request uses %d", vault.ProtocolVersion, request.Protocol))
	}
	s.mu.Lock()
	user := s.users[caller.User]
	if user == nil || user.dir != caller.Dir {
		user = &userVault{dir: caller.Dir, now: func() time.Time { return s.now() }}
		s.users[caller.User] = user
	}
	s.mu.Unlock()
	user.mu.Lock()
	defer user.mu.Unlock()
	if request.Op == vault.OpSetPassword && !s.consumeAuthorization(caller.User) {
		return failure(vault.ErrUnauthorized.Code, vault.ErrUnauthorized.Message)
	}
	var response vault.Response
	var err error
	if request.Op == vault.OpProxyCA {
		if err = user.open(); err == nil {
			response, err = user.proxyCA(caller.User, s.Trust)
		}
	} else {
		response, err = user.handle(request)
	}
	if err != nil {
		var coded *vault.Error
		if errors.As(err, &coded) {
			return failure(coded.Code, coded.Message)
		}
		return failure(vault.CodeInternal, err.Error())
	}
	response.Protocol, response.OK = vault.ProtocolVersion, true
	return response
}

func failure(code, message string) vault.Response {
	return vault.Response{Protocol: vault.ProtocolVersion, Code: code, Error: message}
}

func invalid(format string, args ...any) error {
	return &vault.Error{Code: vault.CodeInvalid, Message: fmt.Sprintf(format, args...)}
}

func (u *userVault) handle(request vault.Request) (vault.Response, error) {
	switch request.Op {
	case vault.OpStatus:
		err := u.open()
		if errors.Is(err, vault.ErrLocked) {
			return vault.Response{Locked: true, Password: true}, nil
		}
		return vault.Response{Password: u.vault != nil && u.vault.PasswordMode()}, err
	case vault.OpUnlock:
		return vault.Response{}, u.unlock(request.Password)
	case vault.OpLock:
		u.vault = nil
		return vault.Response{}, nil
	}
	if err := u.open(); err != nil {
		return vault.Response{}, err
	}
	switch request.Op {
	case vault.OpGet:
		if !vaultfile.ValidKey(request.Key) {
			return vault.Response{}, invalid("invalid key %q", request.Key)
		}
		if reserved(request.Key) {
			return vault.Response{}, errReserved
		}
		value, ok := u.vault.Entries[request.Key]
		if !ok {
			return vault.Response{}, vault.ErrNotFound
		}
		return vault.Response{Value: value}, nil
	case vault.OpList:
		return vault.Response{Keys: slices.Sorted(maps.Keys(withoutReserved(u.vault.Entries)))}, nil
	case vault.OpSet, vault.OpDelete:
		if !vaultfile.ValidKey(request.Key) {
			return vault.Response{}, invalid("invalid key %q", request.Key)
		}
		if reserved(request.Key) {
			return vault.Response{}, errReserved
		}
		return vault.Response{}, u.update(func(entries map[string]string) {
			if request.Op == vault.OpSet {
				entries[request.Key] = request.Value
			} else {
				delete(entries, request.Key)
			}
		})
	case vault.OpImport:
		if err := u.requireMaster(request.Password); err != nil {
			return vault.Response{}, err
		}
		imported, err := vaultfile.Import(request.Data, request.Value)
		if errors.Is(err, vaultfile.ErrWrongKey) {
			return vault.Response{}, &vault.Error{Code: vault.CodeWrongPassword, Message: "wrong backup password"}
		}
		if err != nil {
			return vault.Response{}, invalid("%v", err)
		}
		// The proxy CA belongs to this machine and user: never taken from a backup.
		return vault.Response{}, u.update(func(entries map[string]string) { maps.Copy(entries, withoutReserved(imported)) })
	case vault.OpExport:
		if err := u.requireMaster(request.Password); err != nil {
			return vault.Response{}, err
		}
		data, err := vaultfile.Export(withoutReserved(u.vault.Entries), request.Value)
		if err != nil {
			return vault.Response{}, invalid("%v", err)
		}
		return vault.Response{Data: data}, nil
	case vault.OpSetPassword:
		if u.vault.PasswordMode() && !u.vault.VerifyPassword(request.Password) {
			return vault.Response{}, vault.ErrWrongPassword
		}
		return vault.Response{}, u.setPassword(request.Value)
	}
	return vault.Response{}, invalid("unknown operation %q", request.Op)
}

// requireMaster accepts only the correct master password: in key file mode
// any process of the user could ask for the operation, so it is refused.
func (u *userVault) requireMaster(password string) error {
	if !u.vault.PasswordMode() {
		return vault.ErrNoPassword
	}
	if !u.vault.VerifyPassword(password) {
		return vault.ErrWrongPassword
	}
	return nil
}

// open loads the vault in key file mode. A missing vault is created; a vault
// that cannot be opened is set aside and recreated empty. Master password
// mode reports ErrLocked until unlock.
func (u *userVault) open() error {
	if u.vault != nil {
		return nil
	}
	u.pruneUnreadable()
	data, err := vaultfile.Read(u.path(vaultName))
	if errors.Is(err, fs.ErrNotExist) {
		return u.create()
	}
	if errors.Is(err, vaultfile.ErrNotRegular) {
		return u.recreate(err)
	}
	if err != nil {
		// A transient I/O failure (a scanner holding the file, for example)
		// is not damage: never replace the vault because of it.
		return fmt.Errorf("read vault: %w", err)
	}
	kdf, err := vaultfile.ReadKDF(data)
	if errors.Is(err, vaultfile.ErrNewerFormat) {
		return &vault.Error{Code: vault.CodeInternal, Message: "the vault was written by a newer Solomon version; update Solomon and solomonh"}
	}
	if err != nil {
		return u.recreate(err)
	}
	if kdf != nil {
		return vault.ErrLocked
	}
	cause := error(nil)
	for _, name := range []string{keyName, nextKeyName} {
		key, err := vaultfile.Read(u.path(name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, vaultfile.ErrNotRegular) {
			return fmt.Errorf("read key file: %w", err)
		}
		if err != nil {
			cause = cmp.Or(cause, fmt.Errorf("read key file: %w", err))
			continue
		}
		opened, err := vaultfile.Decode(data, key)
		if err != nil {
			cause = cmp.Or(cause, err)
			continue
		}
		u.vault = opened
		if name == nextKeyName {
			// A key rotation stopped after the vault was rewritten: finish it.
			if err := os.Rename(u.path(nextKeyName), u.path(keyName)); err != nil {
				log.Printf("vault for %s: finish key rotation: %v", u.dir, err)
			}
		}
		return nil
	}
	return u.recreate(cause)
}

func (u *userVault) unlock(password string) error {
	if u.vault != nil {
		return nil
	}
	data, err := vaultfile.Read(u.path(vaultName))
	if err != nil {
		return u.open()
	}
	kdf, err := vaultfile.ReadKDF(data)
	if err != nil || kdf == nil {
		return u.open()
	}
	kek, err := kdf.Derive(password)
	if err != nil {
		return err
	}
	opened, err := vaultfile.Decode(data, kek)
	if errors.Is(err, vaultfile.ErrWrongKey) {
		return vault.ErrWrongPassword
	}
	if err != nil {
		return err
	}
	u.vault = opened
	return nil
}

func (u *userVault) create() error {
	key, err := vaultfile.NewKey()
	if err != nil {
		return err
	}
	created, err := vaultfile.New(key, nil)
	if err != nil {
		return err
	}
	if err := vaultfile.WriteAtomic(u.path(keyName), key); err != nil {
		return err
	}
	if err := u.save(created); err != nil {
		return err
	}
	u.vault = created
	return nil
}

// recreate keeps the unreadable files next to the new vault, renamed, so a
// damaged vault is never silently destroyed.
func (u *userVault) recreate(cause error) error {
	suffix := unreadableMarker + strconv.FormatInt(u.now().UnixNano(), 10)
	for _, name := range []string{vaultName, keyName, nextKeyName} {
		if err := os.Rename(u.path(name), u.path(name+suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	log.Printf("vault for %s could not be opened (%v); created a new empty vault", u.dir, cause)
	return u.create()
}

// unreadableRetention is how long damaged vault files set aside by recreate
// are kept for manual recovery.
const unreadableRetention = 30 * 24 * time.Hour

const unreadableMarker = ".unreadable-"

// pruneUnreadable removes set-aside files older than unreadableRetention.
// Only names recreate produces are touched.
func (u *userVault) pruneUnreadable() {
	entries, err := os.ReadDir(u.dir)
	if err != nil {
		return
	}
	cutoff := u.now().Add(-unreadableRetention)
	for _, entry := range entries {
		base, stamp, found := strings.Cut(entry.Name(), unreadableMarker)
		if !found || (base != vaultName && base != keyName && base != nextKeyName) {
			continue
		}
		nanos, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || !time.Unix(0, nanos).Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(u.path(entry.Name())); err != nil {
			log.Printf("vault for %s: remove old unreadable file: %v", u.dir, err)
		}
	}
}

func (u *userVault) update(change func(map[string]string)) error {
	previous := maps.Clone(u.vault.Entries)
	change(u.vault.Entries)
	if err := u.save(u.vault); err != nil {
		u.vault.Entries = previous
		return err
	}
	return nil
}

func (u *userVault) setPassword(password string) error {
	if password == "" {
		key, err := vaultfile.NewKey()
		if err != nil {
			return err
		}
		// The new key is staged first: open falls back to it, so a crash
		// between the two writes never leaves a vault without its key.
		if err := vaultfile.WriteAtomic(u.path(nextKeyName), key); err != nil {
			return err
		}
		if err := u.rekey(key, nil); err != nil {
			return err
		}
		return os.Rename(u.path(nextKeyName), u.path(keyName))
	}
	kdf, err := vaultfile.NewKDF()
	if err != nil {
		return err
	}
	kek, err := kdf.Derive(password)
	if err != nil {
		return err
	}
	if err := u.rekey(kek, kdf); err != nil {
		return err
	}
	for _, name := range []string{keyName, nextKeyName} {
		if err := os.Remove(u.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (u *userVault) rekey(kek []byte, kdf *vaultfile.KDF) error {
	next, err := vaultfile.New(kek, kdf)
	if err != nil {
		return err
	}
	next.Entries = maps.Clone(u.vault.Entries)
	if err := u.save(next); err != nil {
		return err
	}
	u.vault = next
	return nil
}

func (u *userVault) save(v *vaultfile.Vault) error {
	data, err := v.Encode()
	if err != nil {
		return err
	}
	return vaultfile.WriteAtomic(u.path(vaultName), data)
}

func (u *userVault) path(name string) string { return filepath.Join(u.dir, name) }
