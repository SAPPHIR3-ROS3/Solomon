package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const maxHelperSize = 128 << 20

type Elevation int

const (
	TerminalElevation Elevation = iota
	GraphicalElevation
)

type Status struct {
	Installed       bool    `json:"installed"`
	LocalTest       bool    `json:"local_test,omitempty"`
	Tag             string  `json:"tag,omitempty"`
	CurrentRevision int     `json:"current_revision,omitempty"`
	LatestRevision  int     `json:"latest_revision,omitempty"`
	UpdateAvailable bool    `json:"update_available"`
	Release         Release `json:"-"`
}

func Check(ctx context.Context) (Status, error) {
	path, err := agentpermissions.InstalledHelper()
	if err != nil {
		return Status{}, nil
	}
	status := Status{Installed: true}
	if agentpermissions.IsLocalTestHelper(path) {
		status.LocalTest = true
		return status, nil
	}
	release, err := latestRelease(ctx, "")
	if errors.Is(err, ErrNoSignedHelper) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	digest, err := updater.FileSHA256(path)
	if err != nil {
		return status, err
	}
	status.Tag, status.LatestRevision, status.Release = release.Tag, release.Revision, release
	status.CurrentRevision, _ = release.RevisionOf(digest)
	status.UpdateAvailable = digest != release.Digest
	return status, nil
}

func Download(ctx context.Context, release Release, progress func(done, total int64)) (string, error) {
	response, err := updater.DownloadReleaseAsset(ctx, release.Tag, release.Asset)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: HTTP %d", release.Asset, response.StatusCode)
	}
	staged, err := os.CreateTemp("", "solomonh-*")
	if err != nil {
		return "", err
	}
	reader := io.Reader(io.LimitReader(response.Body, maxHelperSize+1))
	if progress != nil {
		reader = &progressReader{reader: reader, total: response.ContentLength, report: progress}
	}
	size, writeErr := io.Copy(staged, reader)
	closeErr := staged.Close()
	fail := func(err error) (string, error) {
		_ = os.Remove(staged.Name())
		return "", err
	}
	if writeErr != nil {
		return fail(writeErr)
	}
	if closeErr != nil {
		return fail(closeErr)
	}
	if size > maxHelperSize {
		return fail(fmt.Errorf("permission helper exceeds the download size limit"))
	}
	if actual, err := updater.FileSHA256(staged.Name()); err != nil || actual != release.Digest {
		return fail(fmt.Errorf("permission helper download does not match the signed release"))
	}
	return staged.Name(), nil
}

func InstallStaged(ctx context.Context, staged string, release Release, elevation Elevation, output io.Writer) error {
	if actual, err := updater.FileSHA256(staged); err != nil || actual != release.Digest {
		return fmt.Errorf("staged permission helper does not match the signed release")
	}
	if err := installProtected(ctx, staged, release.Digest, false, elevation, output); err != nil {
		return err
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if digest, err := updater.FileSHA256(installed); err != nil || digest != release.Digest {
		return fmt.Errorf("installed permission helper does not match the signed release")
	}
	return nil
}

type progressReader struct {
	reader io.Reader
	done   int64
	total  int64
	report func(done, total int64)
}

func (p *progressReader) Read(data []byte) (int, error) {
	n, err := p.reader.Read(data)
	p.done += int64(n)
	p.report(p.done, p.total)
	return n, err
}
