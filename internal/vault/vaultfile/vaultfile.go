// Package vaultfile reads and writes the encrypted secrets.vault file.
//
// The file is JSON: a readable header (format version, optional Argon2id
// parameters) and two AES-256-GCM blobs. A fresh data key (DEK) encrypts the
// entries on every write; the key-encryption key (KEK) wraps the DEK. The KEK
// is either 32 random bytes from a key file or Argon2id(master password).
package vaultfile

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/crypto/argon2"
)

const (
	formatVersion = 1
	keySize       = 32
	maxFileSize   = 16 << 20
)

// ErrWrongKey reports a key that does not open the file: a wrong master
// password, or a damaged file or key file.
var ErrWrongKey = errors.New("the vault key does not match")

// ErrNewerFormat reports a vault written by a newer Solomon. It is not
// damage: the file must be kept as it is.
var ErrNewerFormat = errors.New("the vault was written by a newer Solomon version")

// ErrNotRegular reports a vault or key path that is not a regular file.
var ErrNotRegular = errors.New("not a regular file")

func checkVersion(version int) error {
	if version > formatVersion {
		return ErrNewerFormat
	}
	if version != formatVersion {
		return fmt.Errorf("unsupported vault format %d", version)
	}
	return nil
}

// KDF holds the Argon2id parameters of master password mode.
type KDF struct {
	Name      string `json:"name"`
	Salt      []byte `json:"salt"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
}

// NewKDF returns fresh Argon2id parameters (RFC 9106 second recommendation).
func NewKDF() (*KDF, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return &KDF{Name: "argon2id", Salt: salt, Time: 3, MemoryKiB: 64 * 1024, Threads: 4}, nil
}

// Derive returns the KEK for password.
func (k *KDF) Derive(password string) ([]byte, error) {
	if k == nil || k.Name != "argon2id" || len(k.Salt) < 16 || k.Time == 0 || k.MemoryKiB == 0 || k.Threads == 0 {
		return nil, fmt.Errorf("unsupported vault key derivation")
	}
	if k.Time > 16 || k.MemoryKiB > 1<<20 {
		return nil, fmt.Errorf("vault key derivation parameters are too large")
	}
	return argon2.IDKey([]byte(password), k.Salt, k.Time, k.MemoryKiB, k.Threads, keySize), nil
}

type meta struct {
	Version int  `json:"version"`
	KDF     *KDF `json:"kdf,omitempty"`
}

type file struct {
	meta
	DEK  []byte `json:"dek"`
	Data []byte `json:"data"`
}

// Vault is a decrypted vault: the entries and the KEK that seals them.
type Vault struct {
	Entries map[string]string
	kek     []byte
	kdf     *KDF
}

// New returns an empty vault sealed by kek. kdf is nil in key file mode.
func New(kek []byte, kdf *KDF) (*Vault, error) {
	if len(kek) != keySize {
		return nil, fmt.Errorf("the vault key must be %d bytes", keySize)
	}
	return &Vault{Entries: map[string]string{}, kek: append([]byte(nil), kek...), kdf: kdf}, nil
}

// PasswordMode reports whether a master password seals the vault.
func (v *Vault) PasswordMode() bool { return v.kdf != nil }

// VerifyPassword reports whether password is the master password.
func (v *Vault) VerifyPassword(password string) bool {
	if v.kdf == nil {
		return false
	}
	kek, err := v.kdf.Derive(password)
	return err == nil && subtle.ConstantTimeCompare(kek, v.kek) == 1
}

// Rekey seals the vault with a new KEK from now on.
func (v *Vault) Rekey(kek []byte, kdf *KDF) error {
	if len(kek) != keySize {
		return fmt.Errorf("the vault key must be %d bytes", keySize)
	}
	v.kek, v.kdf = append([]byte(nil), kek...), kdf
	return nil
}

// ReadKDF returns the master password parameters of encoded vault data, or
// nil in key file mode.
func ReadKDF(data []byte) (*KDF, error) {
	var parsed file
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse vault: %w", err)
	}
	if err := checkVersion(parsed.Version); err != nil {
		return nil, err
	}
	return parsed.KDF, nil
}

// Decode opens encoded vault data with kek.
func Decode(data []byte, kek []byte) (*Vault, error) {
	var parsed file
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse vault: %w", err)
	}
	if err := checkVersion(parsed.Version); err != nil {
		return nil, err
	}
	header, err := json.Marshal(parsed.meta)
	if err != nil {
		return nil, err
	}
	dek, err := open(kek, parsed.DEK, header)
	if err != nil {
		return nil, ErrWrongKey
	}
	plain, err := open(dek, parsed.Data, append(header, parsed.DEK...))
	if err != nil {
		return nil, ErrWrongKey
	}
	entries := map[string]string{}
	if err := json.Unmarshal(plain, &entries); err != nil {
		return nil, fmt.Errorf("parse vault entries: %w", err)
	}
	return &Vault{Entries: entries, kek: append([]byte(nil), kek...), kdf: parsed.KDF}, nil
}

// Encode seals the vault with a fresh DEK.
func (v *Vault) Encode() ([]byte, error) {
	header, err := json.Marshal(meta{Version: formatVersion, KDF: v.kdf})
	if err != nil {
		return nil, err
	}
	dek := make([]byte, keySize)
	if _, err := rand.Read(dek); err != nil {
		return nil, err
	}
	wrapped, err := seal(v.kek, dek, header)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(v.Entries)
	if err != nil {
		return nil, err
	}
	data, err := seal(dek, plain, append(header, wrapped...))
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(file{meta: meta{Version: formatVersion, KDF: v.kdf}, DEK: wrapped, Data: data}, "", "  ")
}

// Read returns the content of a vault or key file, refusing oversized files.
func Read(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: %w", path, ErrNotRegular)
	}
	if info.Size() > maxFileSize {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return os.ReadFile(path)
}

// WriteAtomic replaces path with data: temporary file, sync, rename.
func WriteAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// NewKey returns a random KEK for key file mode.
func NewKey() ([]byte, error) {
	key := make([]byte, keySize)
	_, err := rand.Read(key)
	return key, err
}

var validKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,199}$`)

// ValidKey reports whether name is a valid entry key: short, printable,
// without spaces.
func ValidKey(name string) bool { return validKey.MatchString(name) }

func seal(key, plain, additional []byte) ([]byte, error) {
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, additional), nil
}

func open(key, sealed, additional []byte) ([]byte, error) {
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize() {
		return nil, ErrWrongKey
	}
	return aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], additional)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, ErrWrongKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
