package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	cacheSuffix  = ".frames"
	cacheIndex   = "index.json"
	cacheVersion = 2
)

type Sheets struct {
	Version     int      `json:"version"`
	Description string   `json:"description"`
	Files       []string `json:"files"`
	Error       string   `json:"error,omitempty"`
}

var buildMu sync.Mutex

func CachedSheets(ctx context.Context, path string) (Sheets, error) {
	if sheets, ok := readSheets(path); ok {
		return sheets.result()
	}
	buildMu.Lock()
	defer buildMu.Unlock()
	if sheets, ok := readSheets(path); ok {
		return sheets.result()
	}
	board, err := Build(ctx, path, 0, 0)
	if err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			_ = writeSheets(path, Sheets{Version: cacheVersion, Error: err.Error()}, nil)
		}
		return Sheets{}, err
	}
	sheets := Sheets{Version: cacheVersion, Description: board.Describe()}
	for i := range board.Sheets {
		sheets.Files = append(sheets.Files, fmt.Sprintf("%d.jpg", i+1))
	}
	if err := writeSheets(path, sheets, board.Sheets); err != nil {
		return Sheets{}, err
	}
	return absolute(path, sheets), nil
}

func (s Sheets) result() (Sheets, error) {
	if s.Error != "" {
		return Sheets{}, errors.New(s.Error)
	}
	return s, nil
}

func readSheets(path string) (Sheets, bool) {
	data, err := os.ReadFile(filepath.Join(path+cacheSuffix, cacheIndex))
	if err != nil {
		return Sheets{}, false
	}
	var sheets Sheets
	if json.Unmarshal(data, &sheets) != nil || sheets.Version != cacheVersion {
		return Sheets{}, false
	}
	return absolute(path, sheets), true
}

func absolute(path string, sheets Sheets) Sheets {
	files := make([]string, len(sheets.Files))
	for i, name := range sheets.Files {
		files[i] = filepath.Join(path+cacheSuffix, filepath.Base(name))
	}
	sheets.Files = files
	return sheets
}

func writeSheets(path string, sheets Sheets, data [][]byte) error {
	index, err := json.Marshal(sheets)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for i, sheet := range data {
		if err := os.WriteFile(filepath.Join(dir, sheets.Files[i]), sheet, 0o600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, cacheIndex), index, 0o600); err != nil {
		return err
	}
	target := path + cacheSuffix
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	return os.Rename(dir, target)
}

func RemoveSheets(path string) error {
	if path == "" {
		return nil
	}
	forgetTranscript(path)
	return errors.Join(os.RemoveAll(path+cacheSuffix), os.RemoveAll(path+transcriptSuffix))
}

func Move(from, to string) error {
	transcripts.mu.Lock()
	defer transcripts.mu.Unlock()
	if err := os.Rename(from, to); err != nil {
		return err
	}
	if job := transcripts.jobs[from]; job != nil {
		delete(transcripts.jobs, from)
		job.path = to
		transcripts.jobs[to] = job
	}
	for _, suffix := range []string{cacheSuffix, transcriptSuffix} {
		if err := os.Rename(from+suffix, to+suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
