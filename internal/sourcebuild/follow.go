package sourcebuild

import (
	"context"
	"io"
	"os"
	"time"
)

// Follow copies the current rebuild's log to w from offset and keeps
// streaming it until that rebuild finishes or ctx ends. It returns the final
// status; a canceled ctx returns the status seen last.
func Follow(ctx context.Context, w io.Writer, offset int64) (Status, error) {
	status, err := LoadStatus()
	if err != nil {
		return status, err
	}
	id, path := status.ID, status.Log
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if path != "" {
			if file, err := os.Open(path); err == nil {
				_, _ = file.Seek(offset, io.SeekStart)
				n, _ := io.Copy(w, file)
				offset += n
				_ = file.Close()
			}
		}
		status, err = LoadStatus()
		if err != nil {
			return status, err
		}
		if status.ID != id || !status.Active() {
			return status, nil
		}
		select {
		case <-ctx.Done():
			return status, nil
		case <-ticker.C:
		}
	}
}
