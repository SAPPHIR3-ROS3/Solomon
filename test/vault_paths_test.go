package test

import (
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
)

func TestVaultManifestAcceptsOnlySignedCLIBinaries(t *testing.T) {
	digest := "aa11"
	manifest := []byte("# comment\n" +
		"aa11  solomon-v1.2.3-windows-amd64.exe\n" +
		"bb22 *solomon-standalone-v1.2.3-windows-amd64.exe\n" +
		"cc33  solomonh-v1.2.3-windows-amd64.exe\n")
	if !vaultsvc.ManifestAllowsForTest(manifest, "v1.2.3", "windows", "amd64", digest) {
		t.Fatal("signed CLI rejected")
	}
	if !vaultsvc.ManifestAllowsForTest(manifest, "v1.2.3", "windows", "amd64", "BB22") {
		t.Fatal("signed standalone CLI rejected")
	}
	for _, rejected := range []struct{ tag, arch, digest string }{
		{"v1.2.3", "amd64", "cc33"}, // the helper, not the CLI
		{"v1.2.4", "amd64", "aa11"}, // another release's name
		{"v1.2.3", "arm64", "aa11"}, // another architecture
		{"v1.2.3", "amd64", "dd44"}, // unknown binary
	} {
		if vaultsvc.ManifestAllowsForTest(manifest, rejected.tag, "windows", rejected.arch, rejected.digest) {
			t.Errorf("accepted %+v", rejected)
		}
	}
}
