package test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/vaultfile"
)

func newVaultForTest(t *testing.T) (*vaultsvc.Service, vaultsvc.Caller, *vault.Client) {
	t.Helper()
	service := vaultsvc.NewService()
	caller := vaultsvc.Caller{User: "S-1-5-21-edge", Dir: t.TempDir()}
	return service, caller, vaultClient(service, caller)
}

func seededVault(t *testing.T) (vaultsvc.Caller, string) {
	t.Helper()
	_, caller, client := newVaultForTest(t)
	if err := client.Set(context.Background(), "keep.me", "v1"); err != nil {
		t.Fatal(err)
	}
	return caller, filepath.Join(caller.Dir, "secrets.vault")
}

func asideFiles(t *testing.T, dir, name string) []string {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(dir, name+".unreadable-*"))
	return matches
}

func TestVaultDamagedFilesAreSetAsideAndRecreated(t *testing.T) {
	for name, damage := range map[string]func(path string) error{
		"garbage": func(path string) error { return os.WriteFile(path, []byte("not json"), 0o600) },
		"empty":   func(path string) error { return os.WriteFile(path, nil, 0o600) },
		"truncated": func(path string) error {
			data, _ := os.ReadFile(path)
			return os.WriteFile(path, data[:len(data)/2], 0o600)
		},
		"tampered": func(path string) error {
			data, _ := os.ReadFile(path)
			index := bytes.LastIndex(data, []byte(`"data": "`)) + 12
			data[index] ^= 1
			return os.WriteFile(path, data, 0o600)
		},
		"directory": func(path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Mkdir(path, 0o700)
		},
		"old format": func(path string) error {
			data, _ := os.ReadFile(path)
			return os.WriteFile(path, bytes.Replace(data, []byte(`"version": 1`), []byte(`"version": 0`), 1), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			caller, path := seededVault(t)
			if err := damage(path); err != nil {
				t.Fatal(err)
			}
			client := vaultClient(vaultsvc.NewService(), caller)
			keys, err := client.List(context.Background())
			if err != nil || len(keys) != 0 {
				t.Fatalf("recreated vault = %v, %v", keys, err)
			}
			if aside := asideFiles(t, caller.Dir, "secrets.vault"); len(aside) != 1 {
				t.Fatalf("damaged vault not kept aside: %v", aside)
			}
			if err := client.Set(context.Background(), "new.key", "x"); err != nil {
				t.Fatalf("new vault not writable: %v", err)
			}
		})
	}
}

func TestVaultMissingKeyFileRecreates(t *testing.T) {
	caller, _ := seededVault(t)
	if err := os.Remove(filepath.Join(caller.Dir, "key")); err != nil {
		t.Fatal(err)
	}
	keys, err := vaultClient(vaultsvc.NewService(), caller).List(context.Background())
	if err != nil || len(keys) != 0 {
		t.Fatalf("vault without key = %v, %v", keys, err)
	}
	if len(asideFiles(t, caller.Dir, "secrets.vault")) != 1 {
		t.Fatal("vault without key not kept aside")
	}
}

func TestVaultNewerFormatIsNeverReplaced(t *testing.T) {
	caller, path := seededVault(t)
	data, _ := os.ReadFile(path)
	newer := bytes.Replace(data, []byte(`"version": 1`), []byte(`"version": 2`), 1)
	if err := os.WriteFile(path, newer, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := vaultClient(vaultsvc.NewService(), caller).List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "newer Solomon") {
		t.Fatalf("newer format error = %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, newer) || len(asideFiles(t, caller.Dir, "secrets.vault")) != 0 {
		t.Fatal("a vault from a newer version was modified or set aside")
	}
}

// writeKeyFileVault writes a key file mode vault sealed by key.
func writeKeyFileVault(t *testing.T, dir string, key []byte, entries map[string]string) {
	t.Helper()
	v, err := vaultfile.New(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	v.Entries = entries
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets.vault"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestVaultInterruptedKeyRotation(t *testing.T) {
	oldKey, _ := vaultfile.NewKey()
	newKey, _ := vaultfile.NewKey()
	t.Run("stopped before the vault was rewritten", func(t *testing.T) {
		dir := t.TempDir()
		writeKeyFileVault(t, dir, oldKey, map[string]string{"a.key": "1"})
		_ = os.WriteFile(filepath.Join(dir, "key"), oldKey, 0o600)
		_ = os.WriteFile(filepath.Join(dir, "key.next"), newKey, 0o600)
		value, err := vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "u", Dir: dir}).Get(context.Background(), "a.key")
		if err != nil || value != "1" {
			t.Fatalf("get = %q, %v", value, err)
		}
	})
	t.Run("stopped after the vault was rewritten", func(t *testing.T) {
		dir := t.TempDir()
		writeKeyFileVault(t, dir, newKey, map[string]string{"a.key": "1"})
		_ = os.WriteFile(filepath.Join(dir, "key"), oldKey, 0o600)
		_ = os.WriteFile(filepath.Join(dir, "key.next"), newKey, 0o600)
		value, err := vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "u", Dir: dir}).Get(context.Background(), "a.key")
		if err != nil || value != "1" {
			t.Fatalf("get = %q, %v", value, err)
		}
		if key, _ := os.ReadFile(filepath.Join(dir, "key")); !bytes.Equal(key, newKey) {
			t.Fatal("rotation not finished: key file still holds the old key")
		}
		if _, err := os.Stat(filepath.Join(dir, "key.next")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("key.next left behind: %v", err)
		}
	})
}

func TestVaultFailedWriteKeepsPreviousValue(t *testing.T) {
	ctx := context.Background()
	_, caller, client := newVaultForTest(t)
	if err := client.Set(ctx, "a.key", "old"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(caller.Dir, "secrets.vault")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "blocker"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := client.Set(ctx, "a.key", "new"); err == nil {
		t.Fatal("write over a directory succeeded")
	}
	if value, err := client.Get(ctx, "a.key"); err != nil || value != "old" {
		t.Fatalf("after failed write = %q, %v", value, err)
	}
}

func TestVaultConcurrentWritesAllPersist(t *testing.T) {
	ctx := context.Background()
	_, caller, client := newVaultForTest(t)
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for index := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- client.Set(ctx, fmt.Sprintf("k.%02d", index), strings.Repeat("x", index))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	keys, err := vaultClient(vaultsvc.NewService(), caller).List(ctx)
	if err != nil || len(keys) != 40 {
		t.Fatalf("after restart %d keys, %v", len(keys), err)
	}
}

func TestVaultValues(t *testing.T) {
	ctx := context.Background()
	_, caller, client := newVaultForTest(t)
	values := map[string]string{"empty.v": "", "unicode.v": "pässwörd 🔑\n\x00tab\t", "big.v": strings.Repeat("y", 512<<10)}
	for key, value := range values {
		if err := client.Set(ctx, key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	restarted := vaultClient(vaultsvc.NewService(), caller)
	for key, value := range values {
		if got, err := restarted.Get(ctx, key); err != nil || got != value {
			t.Fatalf("%s = %d bytes, %v", key, len(got), err)
		}
	}
	if err := client.Set(ctx, "huge.v", strings.Repeat("z", 2<<20)); err == nil {
		t.Fatal("a value above the message limit was accepted")
	}
	for _, key := range []string{"../escape", "/abs", "a b", ""} {
		if err := client.Set(ctx, key, "x"); err == nil {
			t.Errorf("key %q accepted", key)
		}
	}
	if err := client.Delete(ctx, "missing.key"); err != nil {
		t.Fatalf("deleting a missing key = %v", err)
	}
}

func TestVaultLockAndUnlockInKeyFileMode(t *testing.T) {
	ctx := context.Background()
	_, _, client := newVaultForTest(t)
	_ = client.Set(ctx, "a.key", "1")
	if err := client.Lock(ctx); err != nil {
		t.Fatal(err)
	}
	if value, err := client.Get(ctx, "a.key"); err != nil || value != "1" {
		t.Fatalf("key file vault after lock = %q, %v", value, err)
	}
	if err := client.Unlock(ctx, "anything"); err != nil {
		t.Fatalf("unlock without master password = %v", err)
	}
}

func TestVaultPasswordModeEdges(t *testing.T) {
	ctx := context.Background()
	service, caller, client := newVaultForTest(t)
	_ = client.Set(ctx, "a.key", "1")
	service.Authorize(caller.User)
	if err := client.SetPassword(ctx, "", "first"); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := client.Unlock(ctx, "wrong"); err != nil {
			t.Fatalf("unlock of an unlocked vault = %v", err)
		}
	}
	service.Authorize(caller.User)
	if err := client.SetPassword(ctx, "first", "second"); err != nil {
		t.Fatal(err)
	}
	restartedService := vaultsvc.NewService()
	restarted := vaultClient(restartedService, caller)
	for range 5 {
		if err := restarted.Unlock(ctx, "first"); !errors.Is(err, vault.ErrWrongPassword) {
			t.Fatalf("old password = %v", err)
		}
	}
	if err := restarted.Unlock(ctx, "second"); err != nil {
		t.Fatalf("new password after failures = %v", err)
	}
	if _, err := restarted.Export(ctx, "second", ""); err == nil {
		t.Fatal("export with an empty backup password accepted")
	}
	_ = restarted.Lock(ctx)
	restartedService.Authorize(caller.User)
	if err := restarted.SetPassword(ctx, "second", "third"); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("password change while locked = %v", err)
	}
	if err := restarted.Unlock(ctx, "second"); err != nil {
		t.Fatal(err)
	}
	if err := restarted.SetPassword(ctx, "second", "third"); !errors.Is(err, vault.ErrUnauthorized) {
		t.Fatalf("authorization survived a failed change: %v", err)
	}
}

func TestVaultAuthorizationExpires(t *testing.T) {
	ctx := context.Background()
	service, caller, client := newVaultForTest(t)
	now := time.Now()
	vaultsvc.SetClockForTest(service, func() time.Time { return now })
	service.Authorize(caller.User)
	now = now.Add(3 * time.Minute)
	if err := client.SetPassword(ctx, "", "pw"); !errors.Is(err, vault.ErrUnauthorized) {
		t.Fatalf("expired authorization = %v", err)
	}
	service.Authorize("someone-else")
	if err := client.SetPassword(ctx, "", "pw"); !errors.Is(err, vault.ErrUnauthorized) {
		t.Fatalf("another user's authorization = %v", err)
	}
}

func TestVaultPasswordModeTampering(t *testing.T) {
	ctx := context.Background()
	service, caller, client := newVaultForTest(t)
	service.Authorize(caller.User)
	if err := client.SetPassword(ctx, "", "pw"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(caller.Dir, "secrets.vault")
	original, _ := os.ReadFile(path)
	huge := bytes.Replace(original, []byte(`"memory_kib": 65536`), []byte(`"memory_kib": 4194304`), 1)
	_ = os.WriteFile(path, huge, 0o600)
	if err := vaultClient(vaultsvc.NewService(), caller).Unlock(ctx, "pw"); err == nil {
		t.Fatal("oversized key derivation parameters accepted")
	}
	weakened := bytes.Replace(original, []byte(`"time": 3`), []byte(`"time": 1`), 1)
	_ = os.WriteFile(path, weakened, 0o600)
	if err := vaultClient(vaultsvc.NewService(), caller).Unlock(ctx, "pw"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("changed key derivation parameters = %v", err)
	}
}

func TestVaultImportEdges(t *testing.T) {
	ctx := context.Background()
	service, caller, client := newVaultForTest(t)
	_ = client.Set(ctx, "shared.key", "mine")
	service.Authorize(caller.User)
	_ = client.SetPassword(ctx, "", "m")
	keyFileVault, _ := os.ReadFile(filepath.Join(t.TempDir(), "none"))
	if err := client.Import(ctx, keyFileVault, "m", "b"); err == nil {
		t.Fatal("empty backup accepted")
	}
	plainKey, _ := vaultfile.NewKey()
	plain, _ := vaultfile.New(plainKey, nil)
	plainData, _ := plain.Encode()
	if err := client.Import(ctx, plainData, "m", "b"); err == nil {
		t.Fatal("backup without password accepted")
	}
	invalid, _ := vaultfile.Export(map[string]string{"bad key": "x"}, "b")
	if err := client.Import(ctx, invalid, "m", "b"); err == nil {
		t.Fatal("backup with an invalid key accepted")
	}
	backup, _ := vaultfile.Export(map[string]string{"shared.key": "theirs", "other.key": "o"}, "b")
	if err := client.Import(ctx, backup, "m", "b"); err != nil {
		t.Fatal(err)
	}
	if value, _ := client.Get(ctx, "shared.key"); value != "theirs" {
		t.Fatalf("imported value did not replace the existing one: %q", value)
	}
}

func TestVaultProtocolFraming(t *testing.T) {
	var request vault.Request
	for name, frame := range map[string][]byte{
		"zero length": {0, 0, 0, 0},
		"too long":    binary.BigEndian.AppendUint32(nil, 2<<20),
		"truncated":   append(binary.BigEndian.AppendUint32(nil, 10), '{'),
		"not json":    append(binary.BigEndian.AppendUint32(nil, 3), "abc"...),
	} {
		if err := vault.ReadMessage(bytes.NewReader(frame), &request); err == nil {
			t.Errorf("%s frame accepted", name)
		}
	}
	if err := vault.WriteMessage(&bytes.Buffer{}, vault.Request{Value: strings.Repeat("x", 2<<20)}); err == nil {
		t.Error("oversized message written")
	}
	response := vaultsvc.NewService().Handle(vaultsvc.Caller{User: "u", Dir: t.TempDir()}, vault.Request{Protocol: vault.ProtocolVersion, Op: "explode"})
	if response.OK || response.Code != vault.CodeInvalid {
		t.Errorf("unknown operation = %+v", response)
	}
}

func TestVaultPrunesOldUnreadableFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-31 * 24 * time.Hour).UnixNano()
	recent := now.Add(-24 * time.Hour).UnixNano()
	names := map[string]bool{
		fmt.Sprintf("secrets.vault.unreadable-%d", old):    false,
		fmt.Sprintf("key.unreadable-%d", old):              false,
		fmt.Sprintf("secrets.vault.unreadable-%d", recent): true,
		fmt.Sprintf("notes.unreadable-%d", old):            true,
		"secrets.vault.unreadable-not-a-time":              true,
	}
	for name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	service := vaultsvc.NewService()
	vaultsvc.SetClockForTest(service, func() time.Time { return now })
	if _, err := vaultClient(service, vaultsvc.Caller{User: "u", Dir: dir}).List(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, kept := range names {
		_, err := os.Stat(filepath.Join(dir, name))
		if kept != (err == nil) {
			t.Errorf("%s kept=%v, want %v", name, err == nil, kept)
		}
	}
}
