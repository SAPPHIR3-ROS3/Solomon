package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"solomon/internal/npmdeps"
)

func TestNpmDependenciesFollowTheWholeLockfile(t *testing.T) {
	npm, err := exec.LookPath("npm")
	if err != nil {
		t.Skip("npm is not installed")
	}
	const (
		manifest  = `{"name":"app","version":"1.0.0","dependencies":{"direct":"1.0.0"}}`
		direct    = `"node_modules/direct":{"version":"1.0.0","dependencies":{"indirect":"^1.0.0"}}`
		indirect  = `"node_modules/indirect":{"version":"1.0.0"}`
		updated   = `"node_modules/indirect":{"version":"1.1.0"}`
		optional  = `"node_modules/other-platform":{"version":"1.0.0","optional":true}`
		leftover  = `"node_modules/removed":{"version":"1.0.0"}`
		rootEntry = `"":{"name":"app","version":"1.0.0","dependencies":{"direct":"1.0.0"}},`
	)
	lock := func(packages string) string {
		return `{"name":"app","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{` + packages + `}}`
	}
	for name, test := range map[string]struct {
		locked, installed string
		ready             bool
	}{
		"up to date":                 {direct + "," + indirect, direct + "," + indirect, true},
		"package for other platform": {direct + "," + indirect + "," + optional, direct + "," + indirect, true},
		"indirect package updated":   {direct + "," + updated, direct + "," + indirect, false},
		"indirect package missing":   {direct + "," + indirect, direct, false},
		"package removed from lock":  {direct + "," + indirect, direct + "," + indirect + "," + leftover, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for path, content := range map[string]string{
				"package.json":                       manifest,
				"package-lock.json":                  lock(rootEntry + test.locked),
				"node_modules/.package-lock.json":    lock(test.installed),
				"node_modules/direct/package.json":   `{"name":"direct","version":"1.0.0","dependencies":{"indirect":"^1.0.0"}}`,
				"node_modules/indirect/package.json": `{"name":"indirect","version":"1.0.0"}`,
			} {
				path = filepath.Join(dir, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if ready := npmdeps.Ready(t.Context(), npm, dir); ready != test.ready {
				t.Fatalf("ready = %v, want %v", ready, test.ready)
			}
		})
	}
	if npmdeps.Ready(t.Context(), npm, t.TempDir()) {
		t.Fatal("an empty directory is ready")
	}
}
