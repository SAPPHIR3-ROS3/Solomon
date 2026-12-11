package isolation

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

const containerImage = "solomon-sandbox:local"

var imageMutex sync.Mutex

func ensureImage(ctx context.Context, engine string) error {
	imageMutex.Lock()
	defer imageMutex.Unlock()
	if err := exec.CommandContext(ctx, engine, "image", "inspect", containerImage).Run(); err == nil {
		return nil
	}
	var archive bytes.Buffer
	if err := tar.NewWriter(&archive).Close(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, engine, "import", "-", containerImage)
	cmd.Stdin = &archive
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("prepare local sandbox image: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
