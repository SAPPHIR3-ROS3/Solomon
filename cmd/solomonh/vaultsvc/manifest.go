package vaultsvc

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

// keptManifests bounds the cache: one release per manifest.
const keptManifests = 5

// Manifests answers whether a binary belongs to a signed release, of any age.
// Manifests are kept in Dir, so a known release is checked without a network;
// the signature is verified on every read.
type Manifests struct {
	Dir    string
	Fetch  func(ctx context.Context, tag string) (manifest, signature []byte, err error)
	Verify func(manifest, signature []byte) error
	MkDir  func(dir string) error
}

// Allows reports whether digest is a Solomon CLI binary of release tag. A
// digest the kept manifest does not list is looked up online again.
func (m *Manifests) Allows(ctx context.Context, tag, goos, goarch, digest string) (bool, error) {
	if !updater.IsReleaseTag(tag) {
		return false, fmt.Errorf("%q is not a published Solomon release", tag)
	}
	path := filepath.Join(m.Dir, tag)
	if manifest, err := os.ReadFile(path); err == nil {
		signature, err := os.ReadFile(path + ".sig")
		if err == nil && m.Verify(manifest, signature) == nil && manifestAllows(manifest, tag, goos, goarch, digest) {
			return true, nil
		}
	}
	manifest, signature, err := m.Fetch(ctx, tag)
	if err != nil {
		return false, err
	}
	if err := m.Verify(manifest, signature); err != nil {
		return false, err
	}
	if err := m.keep(path, manifest, signature); err != nil {
		log.Printf("keep manifest of %s: %v", tag, err)
	}
	return manifestAllows(manifest, tag, goos, goarch, digest), nil
}

func (m *Manifests) keep(path string, manifest, signature []byte) error {
	if err := m.MkDir(m.Dir); err != nil {
		return err
	}
	if err := os.WriteFile(path, manifest, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(path+".sig", signature, 0o644); err != nil {
		return err
	}
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return err
	}
	type kept struct {
		name string
		age  int64
	}
	var old []kept
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || strings.HasSuffix(entry.Name(), ".sig") || entry.Name() == filepath.Base(path) {
			continue
		}
		old = append(old, kept{entry.Name(), info.ModTime().UnixNano()})
	}
	sort.Slice(old, func(i, j int) bool { return old[i].age > old[j].age })
	for i := keptManifests - 1; i < len(old); i++ {
		_ = os.Remove(filepath.Join(m.Dir, old[i].name))
		_ = os.Remove(filepath.Join(m.Dir, old[i].name+".sig"))
	}
	return nil
}

// manifestAllows reports whether digest is a Solomon CLI binary of release
// tag for goos/goarch in a verified checksum manifest. The daemon runs from
// the CLI binary, in either install layout.
func manifestAllows(manifest []byte, tag, goos, goarch, digest string) bool {
	suffix := ""
	if goos == "windows" {
		suffix = ".exe"
	}
	allowed := map[string]bool{}
	for _, name := range []string{"solomon", "solomon-standalone"} {
		allowed[fmt.Sprintf("%s-%s-%s-%s%s", name, tag, goos, goarch, suffix)] = true
	}
	digest = strings.ToLower(digest)
	for _, line := range strings.Split(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if strings.ToLower(fields[0]) == digest && allowed[strings.TrimPrefix(fields[1], "*")] {
			return true
		}
	}
	return false
}
