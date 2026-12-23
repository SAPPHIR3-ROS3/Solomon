package test

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/vaultfile"
)

func TestVaultFileRoundTripUsesFreshDataKey(t *testing.T) {
	key, err := vaultfile.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	v, err := vaultfile.New(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	v.Entries["openai.api_key"] = "sk-secret"
	first, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	second, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if string(first) == string(second) {
		t.Fatal("two encodings are identical; the data key is not fresh")
	}
	if strings.Contains(string(first), "sk-secret") || strings.Contains(string(first), "openai") {
		t.Fatal("encoded vault leaks plaintext")
	}
	opened, err := vaultfile.Decode(second, key)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Entries["openai.api_key"] != "sk-secret" {
		t.Fatalf("entries = %v", opened.Entries)
	}
	other, _ := vaultfile.NewKey()
	if _, err := vaultfile.Decode(second, other); !errors.Is(err, vaultfile.ErrWrongKey) {
		t.Fatalf("wrong key error = %v", err)
	}
	tampered := []byte(strings.Replace(string(second), `"version": 1`, `"version": 1, "kdf": null`, 1))
	if _, err := vaultfile.Decode(tampered, key); err != nil {
		t.Fatalf("equivalent header rejected: %v", err)
	}
}

func TestVaultFileExportImport(t *testing.T) {
	data, err := vaultfile.Export(map[string]string{"web_search.api_key": "abc"}, "backup-pass")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vaultfile.Import(data, "wrong"); !errors.Is(err, vaultfile.ErrWrongKey) {
		t.Fatalf("wrong password error = %v", err)
	}
	entries, err := vaultfile.Import(data, "backup-pass")
	if err != nil || entries["web_search.api_key"] != "abc" {
		t.Fatalf("import = %v, %v", entries, err)
	}
}

func TestVaultFileKeyNames(t *testing.T) {
	for _, key := range []string{"openai.api_key", "mcp.github.token", "proxy_ca.key", "claude-sub.oauth_refresh"} {
		if !vaultfile.ValidKey(key) {
			t.Errorf("%q rejected", key)
		}
	}
	for _, key := range []string{"", " x", "a b", ".hidden", strings.Repeat("a", 201), "a\nb"} {
		if vaultfile.ValidKey(key) {
			t.Errorf("%q accepted", key)
		}
	}
}

// vaultClient serves requests in memory through vaultsvc, as the platform
// pipe server does for an authenticated caller.
func vaultClient(service *vaultsvc.Service, caller vaultsvc.Caller) *vault.Client {
	return &vault.Client{Dial: func(context.Context) (io.ReadWriteCloser, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			var request vault.Request
			if err := vault.ReadMessage(server, &request); err != nil {
				return
			}
			_ = vault.WriteMessage(server, service.Handle(caller, request))
		}()
		return client, nil
	}}
}

func TestVaultServiceKeyFileMode(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	service := vaultsvc.NewService()
	client := vaultClient(service, vaultsvc.Caller{User: "S-1-5-21-1", Dir: dir})
	if _, err := client.Get(ctx, "openai.api_key"); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("missing key error = %v", err)
	}
	if err := client.Set(ctx, "openai.api_key", "sk-1"); err != nil {
		t.Fatal(err)
	}
	if err := client.Set(ctx, "bad key", "x"); err == nil {
		t.Fatal("invalid key accepted")
	}
	// A new service instance (restart) reopens the vault from the key file.
	restarted := vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "S-1-5-21-1", Dir: dir})
	if value, err := restarted.Get(ctx, "openai.api_key"); err != nil || value != "sk-1" {
		t.Fatalf("after restart = %q, %v", value, err)
	}
	keys, err := restarted.List(ctx)
	if err != nil || !slices.Equal(keys, []string{"openai.api_key"}) {
		t.Fatalf("list = %v, %v", keys, err)
	}
	if err := restarted.Delete(ctx, "openai.api_key"); err != nil {
		t.Fatal(err)
	}
	if keys, _ := restarted.List(ctx); len(keys) != 0 {
		t.Fatalf("after delete = %v", keys)
	}
}

func TestVaultServiceMasterPassword(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	caller := vaultsvc.Caller{User: "S-1-5-21-2", Dir: dir}
	service := vaultsvc.NewService()
	client := vaultClient(service, caller)
	if err := client.Set(ctx, "a.key", "1"); err != nil {
		t.Fatal(err)
	}
	if err := client.SetPassword(ctx, "", "pw"); !errors.Is(err, vault.ErrUnauthorized) {
		t.Fatalf("password change without authorization = %v", err)
	}
	service.Authorize(caller.User)
	if err := client.SetPassword(ctx, "", "pw"); err != nil {
		t.Fatal(err)
	}
	if err := client.SetPassword(ctx, "pw", "other"); !errors.Is(err, vault.ErrUnauthorized) {
		t.Fatalf("authorization reused: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("key file kept in password mode: %v", err)
	}
	if value, err := client.Get(ctx, "a.key"); err != nil || value != "1" {
		t.Fatalf("still unlocked = %q, %v", value, err)
	}
	restartedService := vaultsvc.NewService()
	restarted := vaultClient(restartedService, caller)
	if _, err := restarted.Get(ctx, "a.key"); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("locked error = %v", err)
	}
	if status, err := restarted.Status(ctx); err != nil || !status.Locked || !status.Password {
		t.Fatalf("status = %+v, %v", status, err)
	}
	if err := restarted.Unlock(ctx, "nope"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("wrong password error = %v", err)
	}
	if err := restarted.Unlock(ctx, "pw"); err != nil {
		t.Fatal(err)
	}
	if value, err := restarted.Get(ctx, "a.key"); err != nil || value != "1" {
		t.Fatalf("after unlock = %q, %v", value, err)
	}
	if err := restarted.Lock(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.Get(ctx, "a.key"); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("after lock = %v", err)
	}
	_ = restarted.Unlock(ctx, "pw")
	restartedService.Authorize(caller.User)
	if err := restarted.SetPassword(ctx, "wrong", ""); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("change with wrong current password = %v", err)
	}
	restartedService.Authorize(caller.User)
	if err := restarted.SetPassword(ctx, "pw", ""); err != nil {
		t.Fatal(err)
	}
	again := vaultClient(vaultsvc.NewService(), caller)
	if value, err := again.Get(ctx, "a.key"); err != nil || value != "1" {
		t.Fatalf("back to key file mode = %q, %v", value, err)
	}
}

func TestVaultServiceRecreatesUnreadableVault(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	caller := vaultsvc.Caller{User: "S-1-5-21-3", Dir: dir}
	if err := vaultClient(vaultsvc.NewService(), caller).Set(ctx, "a.key", "1"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "key"), make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	client := vaultClient(vaultsvc.NewService(), caller)
	if keys, err := client.List(ctx); err != nil || len(keys) != 0 {
		t.Fatalf("recreated vault = %v, %v", keys, err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "secrets.vault.unreadable-*"))
	if len(matches) != 1 {
		t.Fatalf("unreadable vault not kept aside: %v", matches)
	}
}

func TestVaultServiceExportImportNeedMasterPassword(t *testing.T) {
	ctx := context.Background()
	service := vaultsvc.NewService()
	source := vaultsvc.Caller{User: "u1", Dir: t.TempDir()}
	client := vaultClient(service, source)
	_ = client.Set(ctx, "x.key", "secret")
	if _, err := client.Export(ctx, "", "bk"); !errors.Is(err, vault.ErrNoPassword) {
		t.Fatalf("export in key file mode = %v", err)
	}
	service.Authorize(source.User)
	if err := client.SetPassword(ctx, "", "master"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Export(ctx, "guess", "bk"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("export with wrong master = %v", err)
	}
	backup, err := client.Export(ctx, "master", "bk")
	if err != nil {
		t.Fatal(err)
	}
	target := vaultsvc.Caller{User: "u2", Dir: t.TempDir()}
	other := vaultClient(service, target)
	if err := other.Import(ctx, backup, "", "bk"); !errors.Is(err, vault.ErrNoPassword) {
		t.Fatalf("import in key file mode = %v", err)
	}
	service.Authorize(target.User)
	if err := other.SetPassword(ctx, "", "m2"); err != nil {
		t.Fatal(err)
	}
	if err := other.Import(ctx, backup, "m2", "bad"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("wrong backup password = %v", err)
	}
	if err := other.Import(ctx, backup, "m2", "bk"); err != nil {
		t.Fatal(err)
	}
	if value, _ := other.Get(ctx, "x.key"); value != "secret" {
		t.Fatalf("imported = %q", value)
	}
	if response := service.Handle(vaultsvc.Caller{User: "u1"}, vault.Request{Protocol: 99, Op: vault.OpList}); response.OK || response.Code != vault.CodeProtocol {
		t.Fatalf("protocol mismatch response = %+v", response)
	}
}
