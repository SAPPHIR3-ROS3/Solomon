package updater

import (
	"context"
	"net/http"
)

// Signed-release primitives for other executables published with Solomon,
// such as the Agent Permissions helper in cmd/solomonh.

// VerifyRunningExecutable checks that this process's executable is one of the
// named assets of the current signed release.
func VerifyRunningExecutable(ctx context.Context, version string, assetPrefixes ...string) error {
	return verifyCurrentSignedExecutable(ctx, version, assetPrefixes...)
}

// VerifySignedFile checks that path is one of the named assets of the current
// signed release.
func VerifySignedFile(ctx context.Context, path string, assetPrefixes ...string) error {
	return verifySignedReleaseFile(ctx, path, "", assetPrefixes...)
}

// CurrentSignedManifest returns the current release tag and its verified
// checksum manifest.
func CurrentSignedManifest(ctx context.Context) (string, []byte, error) {
	return currentSignedManifest(ctx, "")
}

// ManifestChecksum returns the SHA-256 the manifest records for asset.
func ManifestChecksum(manifest []byte, asset string) (string, bool) {
	return expectedChecksum(string(manifest), asset)
}

// FileSHA256 returns the hex SHA-256 of a file.
func FileSHA256(path string) (string, error) { return fileSHA256Hex(path) }

// DownloadReleaseAsset fetches one asset of a release.
func DownloadReleaseAsset(ctx context.Context, tag, asset string) (*http.Response, error) {
	return httpDownload(ctx, releaseDownloadURL(tag, asset))
}
