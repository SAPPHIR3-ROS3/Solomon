package updater

import (
	"context"
	"net/http"
)

// Signed-release primitives for other executables published with Solomon,
// such as the Agent Permissions helper in cmd/solomonh.

// SignedManifest returns the verified checksum manifest of the current
// release. A non-empty version must name that release.
func SignedManifest(ctx context.Context, version string) (string, []byte, error) {
	return currentSignedManifest(ctx, version)
}

// CurrentSignedManifest returns the current release tag and its verified
// checksum manifest.
func CurrentSignedManifest(ctx context.Context) (string, []byte, error) {
	return currentSignedManifest(ctx, "")
}

// FileSHA256 returns the hex SHA-256 of a file.
func FileSHA256(path string) (string, error) { return fileSHA256Hex(path) }

// DownloadReleaseAsset fetches one asset of a release.
func DownloadReleaseAsset(ctx context.Context, tag, asset string) (*http.Response, error) {
	return httpDownload(ctx, releaseDownloadURL(tag, asset))
}
