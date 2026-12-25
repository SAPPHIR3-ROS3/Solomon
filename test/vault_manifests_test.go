package test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
)

func TestVaultManifestsKeepSignedReleases(t *testing.T) {
	digest := strings.Repeat("a", 64)
	fetched, offline := []string{}, false
	manifests := &vaultsvc.Manifests{
		Dir: filepath.Join(t.TempDir(), "manifests"),
		Fetch: func(_ context.Context, tag string) ([]byte, []byte, error) {
			if offline {
				return nil, nil, errors.New("offline")
			}
			fetched = append(fetched, tag)
			return []byte(digest + "  solomon-" + tag + "-windows-amd64.exe\n"), []byte("signed"), nil
		},
		Verify: func(_, signature []byte) error {
			if !bytes.Equal(signature, []byte("signed")) {
				return errors.New("bad signature")
			}
			return nil
		},
		MkDir: func(dir string) error { return os.MkdirAll(dir, 0o755) },
	}
	allows := func(tag, digest string) (bool, error) {
		return manifests.Allows(context.Background(), tag, "windows", "amd64", digest)
	}
	// Any signed release, not only the current one.
	for _, tag := range []string{"v2026.1.0", "v2026.2.0"} {
		if ok, err := allows(tag, digest); !ok || err != nil {
			t.Fatalf("%s: %t %v", tag, ok, err)
		}
	}
	// A foreign binary is looked up again, then refused.
	if ok, err := allows("v2026.2.0", strings.Repeat("b", 64)); ok || err != nil || len(fetched) != 3 {
		t.Fatalf("foreign binary: %t %v %v", ok, err, fetched)
	}
	offline = true
	if ok, err := allows("v2026.1.0", digest); !ok || err != nil {
		t.Fatalf("known release offline: %t %v", ok, err)
	}
	if ok, err := allows("v2026.3.0", digest); ok || err == nil {
		t.Fatalf("unknown release offline: %t %v", ok, err)
	}
	// A kept manifest that lost its signature is worth nothing.
	if err := os.WriteFile(filepath.Join(manifests.Dir, "v2026.1.0.sig"), []byte("forged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := allows("v2026.1.0", digest); ok || err == nil {
		t.Fatalf("forged signature: %t %v", ok, err)
	}
	offline = false
	for _, tag := range []string{"", "..", `v1.2.3\..\x`, "v2026.1.0-dev"} {
		if ok, err := allows(tag, digest); ok || err == nil {
			t.Fatalf("tag %q accepted", tag)
		}
	}
	for _, tag := range []string{"v2026.3.0", "v2026.4.0", "v2026.5.0", "v2026.6.0", "nightly-2026-12-25"} {
		if ok, err := allows(tag, digest); !ok || err != nil {
			t.Fatalf("%s: %t %v", tag, ok, err)
		}
	}
	entries, err := os.ReadDir(manifests.Dir)
	if err != nil || len(entries) != 10 {
		t.Fatalf("kept %d files, want 5 manifests with signatures: %v", len(entries), err)
	}
}
