package updater

import (
	"context"
	"io"
	"os"
	"os/exec"
)

func registerDesktop(ctx context.Context, tag, cli, target string, progress io.Writer) error {
	// Older desktops use the CLI beside their binary. A symlink keeps it current
	// when go install replaces the CLI; sealDesktop removes it for newer ones.
	link := desktopCLILink(target)
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Symlink(cli, link); err != nil {
		return err
	}
	bundle := desktopBundle(target)
	cmd := exec.CommandContext(ctx, "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", bundle)
	cmd.Stdout, cmd.Stderr = progress, progress
	return cmd.Run()
}
