package test

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/vaultfile"
)

type fakeTrustStore struct {
	installed [][]byte
	failed    error
}

func (s *fakeTrustStore) Install(cert []byte) error {
	if s.failed != nil {
		return s.failed
	}
	if !slices.ContainsFunc(s.installed, func(c []byte) bool { return bytes.Equal(c, cert) }) {
		s.installed = append(s.installed, cert)
	}
	return nil
}

func (s *fakeTrustStore) Prune(user string, keep [][]byte) error {
	s.installed = slices.DeleteFunc(s.installed, func(c []byte) bool {
		cert, err := x509.ParseCertificate(c)
		return err == nil && proxyca.Owner(cert) == user && !slices.ContainsFunc(keep, func(k []byte) bool { return bytes.Equal(k, c) })
	})
	return nil
}

func TestProxyCAChainVerifiesForServerAuth(t *testing.T) {
	now := time.Now()
	certDER, keyDER, err := proxyca.NewRoot("S-1-5-21-7", now)
	if err != nil {
		t.Fatal(err)
	}
	root, key, err := proxyca.ParseRoot(certDER, keyDER)
	if err != nil {
		t.Fatal(err)
	}
	if proxyca.Owner(root) != "S-1-5-21-7" || root.MaxPathLen != 1 || !near(root.NotAfter.Sub(now), proxyca.RootLifetime) {
		t.Fatalf("root owner %q pathlen %d lifetime %v", proxyca.Owner(root), root.MaxPathLen, root.NotAfter.Sub(now))
	}
	bundle, err := proxyca.Issue(root, key, now)
	if err != nil {
		t.Fatal(err)
	}
	data, err := bundle.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := proxyca.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !decoded.Intermediate.MaxPathLenZero || !near(decoded.Intermediate.NotAfter.Sub(now), proxyca.IntermediateLifetime) {
		t.Fatalf("intermediate pathlen0 %v lifetime %v", decoded.Intermediate.MaxPathLenZero, decoded.Intermediate.NotAfter.Sub(now))
	}
	roots := x509.NewCertPool()
	roots.AddCert(decoded.Root)
	intermediates := x509.NewCertPool()
	intermediates.AddCert(decoded.Intermediate)
	if _, err := decoded.Intermediate.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		t.Fatalf("intermediate does not chain to the root: %v", err)
	}
	// Near the root's end the intermediate never outlives it.
	late, err := proxyca.Issue(root, key, root.NotAfter.Add(-time.Hour))
	if err != nil || !late.Intermediate.NotAfter.Equal(root.NotAfter) {
		t.Fatalf("late intermediate ends %v, root %v (%v)", late.Intermediate.NotAfter, root.NotAfter, err)
	}
	// A bundle whose key does not match is refused.
	other, _ := proxyca.Issue(root, key, now)
	bundle.Key = other.Key
	mismatched, _ := bundle.Encode()
	if _, err := proxyca.Decode(mismatched); err == nil {
		t.Fatal("bundle with a foreign key accepted")
	}
}

func TestVaultProxyCARotationAndTrust(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	service := vaultsvc.NewService()
	vaultsvc.SetClockForTest(service, func() time.Time { return now })
	store := &fakeTrustStore{}
	service.Trust = store
	const user = "S-1-5-21-42"
	client := vaultClient(service, vaultsvc.Caller{User: user, Dir: t.TempDir()})

	issue := func() *proxyca.Bundle {
		t.Helper()
		data, err := client.ProxyCA(ctx)
		if err != nil {
			t.Fatal(err)
		}
		bundle, err := proxyca.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		return bundle
	}
	first := issue()
	if proxyca.Owner(first.Root) != user || len(store.installed) != 1 || !bytes.Equal(store.installed[0], first.Root.Raw) {
		t.Fatalf("root not trusted: owner %q, store %d", proxyca.Owner(first.Root), len(store.installed))
	}
	again := issue()
	if !bytes.Equal(again.Root.Raw, first.Root.Raw) || bytes.Equal(again.Intermediate.Raw, first.Intermediate.Raw) {
		t.Fatal("same root must sign a fresh intermediate")
	}

	now = now.Add(proxyca.RotateAfter + time.Hour)
	rotated := issue()
	if bytes.Equal(rotated.Root.Raw, first.Root.Raw) {
		t.Fatal("root not rotated after 30 days")
	}
	if len(store.installed) != 2 {
		t.Fatalf("old root must stay trusted during the overlap, store has %d", len(store.installed))
	}
	now = now.Add(proxyca.Overlap + time.Hour)
	issue()
	if len(store.installed) != 1 || !bytes.Equal(store.installed[0], rotated.Root.Raw) {
		t.Fatalf("old root not removed after the overlap, store has %d", len(store.installed))
	}

	// Removed from the store by hand (or by an administrator): reinstalled.
	store.installed = nil
	issue()
	if len(store.installed) != 1 {
		t.Fatal("root not reinstalled")
	}
	store.failed = errors.New("access denied")
	if _, err := client.ProxyCA(ctx); err == nil {
		t.Fatal("an untrusted root must be reported")
	}
}

func TestVaultProxyCAKeysAreReserved(t *testing.T) {
	ctx := context.Background()
	service := vaultsvc.NewService()
	service.Trust = &fakeTrustStore{}
	client := vaultClient(service, vaultsvc.Caller{User: "S-1-5-21-9", Dir: t.TempDir()})
	if _, err := client.ProxyCA(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"proxy_ca.key", "proxy_ca.cert", "proxy_ca.previous", "proxy_ca.other"} {
		if _, err := client.Get(ctx, key); !errors.Is(err, vault.ErrDenied) {
			t.Errorf("get %s = %v", key, err)
		}
		if err := client.Set(ctx, key, "planted"); !errors.Is(err, vault.ErrDenied) {
			t.Errorf("set %s = %v", key, err)
		}
		if err := client.Delete(ctx, key); !errors.Is(err, vault.ErrDenied) {
			t.Errorf("delete %s = %v", key, err)
		}
	}
	keys, err := client.List(ctx)
	if err != nil || len(keys) != 0 {
		t.Fatalf("list shows %v (%v)", keys, err)
	}

	// Backups never carry the CA, and an import cannot plant one.
	service.Authorize("S-1-5-21-9")
	if err := client.SetPassword(ctx, "", "master"); err != nil {
		t.Fatal(err)
	}
	if err := client.Set(ctx, "openai.api_key", "sk"); err != nil {
		t.Fatal(err)
	}
	data, err := client.Export(ctx, "master", "backup")
	if err != nil {
		t.Fatal(err)
	}
	other := vaultsvc.NewService()
	other.Trust = &fakeTrustStore{}
	otherClient := vaultClient(other, vaultsvc.Caller{User: "S-1-5-21-10", Dir: t.TempDir()})
	other.Authorize("S-1-5-21-10")
	if err := otherClient.SetPassword(ctx, "", "m2"); err != nil {
		t.Fatal(err)
	}
	if err := otherClient.Import(ctx, data, "m2", "backup"); err != nil {
		t.Fatal(err)
	}
	keys, _ = otherClient.List(ctx)
	if !slices.Equal(keys, []string{"openai.api_key"}) {
		t.Fatalf("imported keys %v", keys)
	}
	planted, err := vaultfile.Export(map[string]string{"proxy_ca.key": "x", "proxy_ca.cert": "y"}, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := otherClient.Import(ctx, planted, "m2", "backup"); err != nil {
		t.Fatal(err)
	}
	if _, err := otherClient.ProxyCA(ctx); err != nil {
		t.Fatalf("planted CA entries broke the proxy CA: %v", err)
	}
}

// near compares certificate lifetimes, which are stored to the second.
func near(got, want time.Duration) bool { return (got - want).Abs() < 2*time.Second }
