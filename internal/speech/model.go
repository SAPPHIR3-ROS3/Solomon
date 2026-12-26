package speech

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
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	ModelEnv = "SOLOMON_SPEECH_MODEL"

	modelName       = "ggml-base-q5_1.bin"
	modelURL        = "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/" + modelName
	modelBytes      = 59707625
	modelHash       = "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898"
	downloadTimeout = 30 * time.Minute
)

type Source struct {
	URL   string
	Name  string
	Bytes int64
	Hash  string
}

var defaultSource = Source{URL: modelURL, Name: modelName, Bytes: modelBytes, Hash: modelHash}

var downloadClient = &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: downloadTimeout}

func modelPath(ctx context.Context) (string, error) {
	if path := strings.TrimSpace(os.Getenv(ModelEnv)); path != "" {
		return path, nil
	}
	dir, err := paths.SpeechModelDir()
	if err != nil {
		return "", err
	}
	return Fetch(ctx, defaultSource, dir)
}

func Fetch(ctx context.Context, source Source, dir string) (string, error) {
	target := filepath.Join(dir, source.Name)
	if stat, err := os.Stat(target); err == nil && stat.Size() == source.Bytes {
		return target, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := download(ctx, source, dir, target); err != nil {
		return "", fmt.Errorf("download the speech model: %w", err)
	}
	return target, nil
}

func download(ctx context.Context, source Source, dir, target string) error {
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
	file, err := os.CreateTemp(dir, source.Name+".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, source.Bytes+1))
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if size != source.Bytes || hex.EncodeToString(hash.Sum(nil)) != source.Hash {
		return errors.New("the file does not match its checksum")
	}
	return os.Rename(file.Name(), target)
}
