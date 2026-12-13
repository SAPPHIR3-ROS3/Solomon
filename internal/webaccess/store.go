package webaccess

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/gofrs/flock"
)

func updateGrants(ctx context.Context, edit func([]Grant) ([]Grant, bool)) error {
	path, err := paths.WebApprovalsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	lock := flock.New(path + ".lock")
	defer lock.Close()
	if locked, err := lock.TryLockContext(ctx, 25*time.Millisecond); err != nil || !locked {
		if err == nil {
			err = ctx.Err()
		}
		return err
	}
	grants, err := readGrants()
	if err != nil {
		return err
	}
	if next, changed := edit(grants); changed {
		if err := ctx.Err(); err != nil {
			return err
		}
		return saveGrants(next)
	}
	return nil
}

func readGrants() ([]Grant, error) {
	path, err := paths.WebApprovalsPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var grants []Grant
	err = json.Unmarshal(data, &grants)
	return grants, err
}

func saveGrants(grants []Grant) error {
	path, err := paths.WebApprovalsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".web-approvals-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(grants)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	return os.Rename(file.Name(), path)
}
