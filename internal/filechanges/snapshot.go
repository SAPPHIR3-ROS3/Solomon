package filechanges

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Snapshots are private and outside the project: no index or worktree mutations.
type Snapshot struct {
	root, dir string
	files     map[string]bool
	locations map[string]string
	digests   map[string][sha256.Size]byte
}

func (s *Snapshot) Close()                          { _ = os.RemoveAll(s.dir) }
func (s *Snapshot) HasFileForTest(name string) bool { return s != nil && s.files[name] }
func Capture(root string) (*Snapshot, error)        { return CapturePaths(root, nil) }

// CapturePaths snapshots explicit tool targets, including ignored files and
// files outside the project. No file is ever copied through a ../ temp path.
func CapturePaths(root string, targets []string) (*Snapshot, error) {
	return capturePaths(root, targets, nil)
}

func (s *Snapshot) CaptureAfter(targets []string) (*Snapshot, error) {
	return capturePaths(s.root, targets, s.files)
}

func capturePaths(root string, targets []string, previous map[string]bool) (*Snapshot, error) {
	dir, err := os.MkdirTemp("", "solomon-changes-")
	if err != nil {
		return nil, err
	}
	s := &Snapshot{root: root, dir: dir, files: map[string]bool{}, locations: map[string]string{}, digests: map[string][sha256.Size]byte{}}
	paths := map[string]bool{}
	if len(targets) == 0 {
		names, err := projectChangePaths(root)
		if err != nil {
			s.Close()
			return nil, err
		}
		for _, name := range names {
			paths[filepath.Join(root, name)] = true
		}
	} else {
		for _, target := range targets {
			if !filepath.IsAbs(target) {
				target = filepath.Join(root, target)
			}
			if IsInternalSnapshotPath(target) {
				continue
			}
			info, err := os.Stat(target)
			if err == nil && info.IsDir() {
				names, err := projectChangePaths(target)
				if err != nil {
					s.Close()
					return nil, err
				}
				for _, name := range names {
					paths[filepath.Join(target, name)] = true
				}
			} else {
				paths[filepath.Clean(target)] = true
			}
		}
	}
	for name := range previous {
		source := name
		if !filepath.IsAbs(source) {
			source = filepath.Join(root, source)
		}
		paths[source] = true
	}
	for source := range paths {
		if IsInternalSnapshotPath(source) {
			continue
		}
		info, err := os.Stat(source)
		if os.IsNotExist(err) || errors.Is(err, os.ErrPermission) {
			continue
		}
		if err != nil {
			s.Close()
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		abs, err := filepath.Abs(source)
		if err != nil {
			s.Close()
			return nil, err
		}
		name, err := filepath.Rel(root, abs)
		if err != nil || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			name = abs
		}
		digest := sha256.Sum256([]byte(abs))
		target := filepath.Join(dir, hex.EncodeToString(digest[:]))
		content, err := copyChangeFile(source, target)
		if err != nil {
			if errors.Is(err, os.ErrPermission) || os.IsNotExist(err) {
				continue
			}
			s.Close()
			return nil, err
		}
		s.files[name] = true
		s.locations[name] = target
		s.digests[name] = content
	}
	return s, nil
}
func copyChangeFile(source, target string) ([sha256.Size]byte, error) {
	var digest [sha256.Size]byte
	in, err := os.Open(source)
	if err != nil {
		return digest, err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return digest, err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, hash), in)
	closeErr := out.Close()
	if err != nil {
		return digest, err
	}
	hash.Sum(digest[:0])
	return digest, closeErr
}
func projectChangePaths(root string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", ".")
	started := time.Now()
	output, commandErr := cmd.Output()
	logging.ProcessFinished(ctx, cmd, "filechanges.list", started, commandErr)
	if commandErr == nil {
		var names []string
		for _, name := range strings.Split(string(output), "\x00") {
			if name != "" && !IsInternalSnapshotPath(filepath.Join(root, name)) {
				names = append(names, filepath.FromSlash(name))
			}
		}
		return names, nil
	}
	logging.Diagnostic("file change tracking filesystem fallback", map[string]any{"reason": "git_failed"})
	var names []string
	home, _ := os.UserHomeDir()
	shallow := filepath.Clean(root) == filepath.Clean(home) || filepath.Clean(root) == string(filepath.Separator)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return err
		}
		if d.IsDir() {
			if (shallow && path != root) || skipSnapshotDirectory(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			names = append(names, rel)
		}
		return nil
	})
	return names, err
}

type Change struct {
	AddedLines, RemovedLines  map[string]int
	Name                      string
	Added, Removed            int
	Binary                    bool
	Lines                     map[string]int
	BeforeExists, AfterExists bool
}

// Commit describes the paths committed by the current chat's own tool.
type Commit struct {
	Name  string
	Lines map[string]int
	Clean bool
}

func ParsePatch(name string, output []byte) Change {
	c := Change{Name: name, Lines: map[string]int{}, AddedLines: map[string]int{}, RemovedLines: map[string]int{}}
	inHunk := false
	for _, line := range strings.Split(string(output), "\n") {
		if strings.HasPrefix(line, "Binary files ") {
			c.Binary = true
		}
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			continue
		}
		if !inHunk || len(line) == 0 {
			continue
		}
		switch line[0] {
		case '+':
			c.Added++
			c.AddedLines[line[1:]]++
			c.Lines[line[1:]]++
		case '-':
			c.Removed++
			c.RemovedLines[line[1:]]++
			c.Lines[line[1:]]--
		}
	}
	return c
}

func skipSnapshotDirectory(name string) bool {
	if strings.HasPrefix(name, "solomon-changes-") {
		return true
	}
	switch name {
	case ".git", ".solomon", ".cache", ".local", "node_modules", ".venv", "venv":
		return true
	}
	return false
}

// sparseLogText accepts UTF-8 text with zero-filled holes, not arbitrary binary
// data or UTF-16. Requiring a long zero run and line breaks avoids treating
// short binary payloads as logs simply because their other bytes are printable.
func sparseLogText(data []byte) ([]byte, bool) {
	text := data
	if bytes.IndexByte(data, 0) >= 0 {
		if !bytes.Contains(data, make([]byte, 8)) || !bytes.ContainsAny(data, "\r\n") {
			return nil, false
		}
		text = bytes.ReplaceAll(data, []byte{0}, nil)
	}
	if !utf8.Valid(text) {
		return nil, false
	}
	for _, c := range text {
		if c < 32 && c != '\n' && c != '\r' && c != '\t' && c != 27 {
			return nil, false
		}
	}
	return text, true
}
