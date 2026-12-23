package isolation

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const containerImage = "solomon-sandbox:local"

var imageMutex sync.Mutex

func ensureImage(ctx context.Context, engine string) error {
	imageMutex.Lock()
	defer imageMutex.Unlock()
	if err := childproc.CommandContext(ctx, engine, "image", "inspect", containerImage).Run(); err == nil {
		return nil
	}
	var archive bytes.Buffer
	if err := tar.NewWriter(&archive).Close(); err != nil {
		return err
	}
	cmd := childproc.CommandContext(ctx, engine, "import", "-", containerImage)
	cmd.Stdin = &archive
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("prepare local sandbox image: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
