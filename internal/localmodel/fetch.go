package localmodel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

const downloadTimeout = 30 * time.Minute

type Source struct {
	URL   string
	Name  string
	Bytes int64
	Hash  string
}

var downloadClient = &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: downloadTimeout}

func Installed(source Source, dir string) (string, bool) {
	path := filepath.Join(dir, source.Name)
	stat, err := os.Stat(path)
	return path, err == nil && stat.Size() == source.Bytes
}

func Fetch(ctx context.Context, source Source, dir string, progress func(percent int)) (string, error) {
	target, installed := Installed(source, dir)
	if installed {
		return target, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	removeAbandoned(filepath.Join(dir, source.Name+".tmp-*"))
	if err := download(ctx, source, dir, target, progress); err != nil {
		return "", fmt.Errorf("download %s: %w", source.Name, err)
	}
	return target, nil
}

func removeAbandoned(pattern string) {
	files, _ := filepath.Glob(pattern)
	for _, path := range files {
		if stat, err := os.Stat(path); err == nil && time.Since(stat.ModTime()) > downloadTimeout {
			_ = os.Remove(path)
		}
	}
}

func download(ctx context.Context, source Source, dir, target string, progress func(percent int)) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source.URL, nil)
	if err != nil {
		return err
	}
	response, err := downloadClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	if progress != nil {
		progress(0)
	}
	file, err := os.CreateTemp(dir, source.Name+".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash, &meter{total: source.Bytes, report: progress}), io.LimitReader(response.Body, source.Bytes+1))
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if size != source.Bytes || hex.EncodeToString(hash.Sum(nil)) != source.Hash {
		return errors.New("the file does not match its checksum")
	}
	return os.Rename(file.Name(), target)
}

type meter struct {
	total, done int64
	percent     int
	report      func(percent int)
}

func (m *meter) Write(data []byte) (int, error) {
	m.done += int64(len(data))
	if percent := int(m.done * 100 / m.total); m.report != nil && percent > m.percent {
		m.percent = percent
		m.report(percent)
	}
	return len(data), nil
}
