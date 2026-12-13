package attachments

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"solomon-tui-prototypes/daemon"
)

const MaxBytes = 5 << 20
const MaxTotalBytes = 20 << 20

func Image(data []byte, name string) (daemon.Image, error) {
	if len(data) > MaxBytes {
		return daemon.Image{}, errors.New("image exceeds the 5 MiB limit")
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return daemon.Image{}, errors.New("unsupported image: use PNG, JPEG, GIF or WebP")
	}
	return daemon.Image{Data: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), Name: filepath.Base(name)}, nil
}

func ReadPaths(text string) ([]daemon.Image, bool, error) {
	paths, ok := Paths(text)
	if !ok {
		return nil, false, nil
	}
	var result []daemon.Image
	total := 0
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			return nil, true, err
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			file.Close()
			return nil, true, fmt.Errorf("not a regular file: %s", path)
		}
		data, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
		file.Close()
		if err != nil {
			return nil, true, err
		}
		total += len(data)
		if total > MaxTotalBytes {
			return nil, true, errors.New("images exceed the 20 MiB total limit")
		}
		image, err := Image(data, path)
		if err != nil {
			if len(data) > MaxBytes {
				return nil, true, err
			}
			image = daemon.Image{Kind: "file", Name: filepath.Base(path), Data: "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(data)}
		}
		result = append(result, image)
	}
	return result, true, nil
}

func Paths(text string) ([]string, bool) {
	var paths []string
	var word strings.Builder
	var quote rune
	escaped := false
	flush := func() {
		if word.Len() > 0 {
			paths = append(paths, word.String())
			word.Reset()
		}
	}
	for _, r := range strings.TrimSpace(text) {
		if escaped {
			word.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' && runtime.GOOS != "windows" {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			flush()
		} else {
			word.WriteRune(r)
		}
	}
	if escaped || quote != 0 {
		return nil, false
	}
	flush()
	if len(paths) == 0 {
		return nil, false
	}
	for i, path := range paths {
		if strings.HasPrefix(path, "file:") {
			u, err := url.Parse(path)
			if err != nil || u.Host != "" && u.Host != "localhost" {
				return nil, false
			}
			path, err = url.PathUnescape(u.EscapedPath())
			if err != nil {
				return nil, false
			}
		}
		if strings.HasPrefix(path, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, false
			}
			path = filepath.Join(home, path[2:])
		}
		if filepath.Dir(path) == string(filepath.Separator) {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				return nil, false
			}
		}
		if !filepath.IsAbs(path) {
			return nil, false
		}
		paths[i] = path
	}
	return paths, true
}

func Clipboard() (daemon.Image, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var commands [][]string
	switch runtime.GOOS {
	case "linux":
		for _, mime := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
			commands = append(commands, []string{"wl-paste", "--no-newline", "--type", mime}, []string{"xclip", "-selection", "clipboard", "-t", mime, "-o"})
		}
	default:
		return desktopClipboard(ctx)
	}
	for _, args := range commands {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			continue
		}
		if err = cmd.Start(); err != nil {
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(pipe, MaxBytes+1))
		if len(data) > MaxBytes {
			cmd.Process.Kill()
		}
		err = cmd.Wait()
		if readErr == nil && err == nil {
			if image, imageErr := Image(data, "clipboard.png"); imageErr == nil {
				return image, nil
			}
		}
	}
	return daemon.Image{}, errors.New("no clipboard image available; on Linux use wl-paste or xclip, or drop an image file")
}
