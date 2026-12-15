package install

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

var ErrNoSignedHelper = errors.New("the current release has no signed helper for this platform")

type Release struct {
	Tag      string
	Revision int
	Asset    string
	Digest   string
	digests  map[string]int
}

func AssetName(tag string, revision int, goos, goarch string) string {
	name := "solomonh-" + tag
	if revision > 1 {
		name += "-r" + strconv.Itoa(revision)
	}
	name += "-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func ParseRelease(tag string, manifest []byte, goos, goarch string) (Release, bool) {
	release := Release{Tag: tag, digests: map[string]int{}}
	prefix := "solomonh-" + tag + "-"
	suffix := goos + "-" + goarch
	if goos == "windows" {
		suffix += ".exe"
	}
	for _, line := range strings.Split(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		rest, found := strings.CutPrefix(name, prefix)
		if !found || !strings.HasSuffix(rest, suffix) {
			continue
		}
		revision := 1
		if marker := strings.TrimSuffix(rest, suffix); marker != "" {
			number, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(marker, "r"), "-"))
			if !strings.HasPrefix(marker, "r") || !strings.HasSuffix(marker, "-") || err != nil || number < 2 {
				continue
			}
			revision = number
		}
		digest := strings.ToLower(fields[0])
		if len(digest) != 64 {
			continue
		}
		if _, seen := release.digests[digest]; !seen {
			release.digests[digest] = revision
		}
		if revision > release.Revision {
			release.Revision, release.Asset, release.Digest = revision, name, digest
		}
	}
	return release, release.Revision > 0
}

func (r Release) RevisionOf(digest string) (int, bool) {
	revision, ok := r.digests[strings.ToLower(digest)]
	return revision, ok
}

func Latest(ctx context.Context) (Release, error) {
	return latestRelease(ctx, "")
}

func latestRelease(ctx context.Context, version string) (Release, error) {
	tag, manifest, err := updater.SignedManifest(ctx, version)
	if err != nil {
		return Release{}, err
	}
	release, ok := ParseRelease(tag, manifest, runtime.GOOS, runtime.GOARCH)
	if !ok {
		return Release{Tag: tag}, ErrNoSignedHelper
	}
	return release, nil
}

func verifyFile(ctx context.Context, path, version string) error {
	release, err := latestRelease(ctx, version)
	if err != nil {
		return err
	}
	digest, err := updater.FileSHA256(path)
	if err != nil {
		return err
	}
	if _, ok := release.RevisionOf(digest); !ok {
		return fmt.Errorf("the helper does not match any signed revision of release %s", release.Tag)
	}
	return nil
}
