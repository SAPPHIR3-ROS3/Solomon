package filechanges

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func Compare(before, after *Snapshot) ([]Change, error) {
	var names []string
	for name := range before.files {
		if !after.files[name] || before.digests[name] != after.digests[name] {
			names = append(names, name)
		}
	}
	for name := range after.files {
		if !before.files[name] {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	sort.Strings(names)

	dir, err := os.MkdirTemp("", "solomon-changes-batch-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, side := range []string{"before", "after"} {
		if err := os.Mkdir(filepath.Join(dir, side), 0700); err != nil {
			return nil, err
		}
	}
	for i, name := range names {
		if err := stageBatchFile(dir, strconv.Itoa(i), name, before, after); err != nil {
			return nil, err
		}
	}

	changes, err := runBatchDiff(dir, names)
	if err != nil {
		return nil, err
	}
	for i, name := range names {
		changes[i].BeforeExists = before.files[name]
		changes[i].AfterExists = after.files[name]
	}
	return changes, nil
}

func stageBatchFile(dir, id, name string, before, after *Snapshot) error {
	oldPath, newPath := before.locations[name], after.locations[name]
	old, err := readDiffInput(oldPath)
	if err != nil {
		return err
	}
	next, err := readDiffInput(newPath)
	if err != nil {
		return err
	}
	// Sparse logs use normalized private text. Missing sides stay missing,
	// including when normalization leaves the other side empty.
	var oldText, newText []byte
	normalize := false
	if bytes.IndexByte(old, 0) >= 0 || bytes.IndexByte(next, 0) >= 0 {
		var oldOK, newOK bool
		oldText, oldOK = sparseLogText(old)
		newText, newOK = sparseLogText(next)
		normalize = oldOK && newOK
	}
	if err := stageDiffInput(oldPath, filepath.Join(dir, "before", id), old, oldText, normalize); err != nil {
		return err
	}
	return stageDiffInput(newPath, filepath.Join(dir, "after", id), next, newText, normalize)
}

func readDiffInput(source string) ([]byte, error) {
	if source == "" {
		return nil, nil
	}
	return os.ReadFile(source)
}

func stageDiffInput(source, target string, original, normalized []byte, normalize bool) error {
	if source == "" {
		return nil
	}
	if normalize && !bytes.Equal(original, normalized) {
		return os.WriteFile(target, normalized, 0600)
	}
	// Link immutable snapshot copies so staging normally writes no file data.
	if err := os.Link(source, target); err == nil {
		return nil
	}
	return os.WriteFile(target, original, 0600)
}

func runBatchDiff(dir string, names []string) ([]Change, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := childproc.CommandContext(ctx, "git", "diff", "--no-index", "--no-renames", "--no-color",
		"--no-prefix", "--no-ext-diff", "--no-textconv", "--unified=0", "--", "before", "after")
	cmd.Dir = dir
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	started := time.Now()
	if err := cmd.Start(); err != nil {
		logging.ProcessFinished(ctx, cmd, "filechanges.diff", started, err)
		return nil, err
	}
	changes, readErr := readBatchDiff(output, names)
	if readErr != nil {
		cancel()
	}
	err = cmd.Wait()
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		err = nil // git diff --no-index returns 1 for differences.
	}
	logging.ProcessFinished(ctx, cmd, "filechanges.diff", started, err)
	if readErr != nil {
		return nil, readErr
	}
	if err != nil {
		return nil, fmt.Errorf("compare file changes: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return changes, nil
}

func readBatchDiff(input io.Reader, names []string) ([]Change, error) {
	changes := make([]Change, len(names))
	reader := bufio.NewReader(input)
	var patch bytes.Buffer
	index := -1
	flush := func() {
		if index >= 0 {
			changes[index] = ParsePatch(filepath.ToSlash(names[index]), patch.Bytes())
			patch.Reset()
		}
	}
	for {
		line, err := reader.ReadBytes('\n')
		if bytes.HasPrefix(line, []byte("diff --git ")) {
			flush()
			fields := bytes.Fields(line)
			if len(fields) != 4 {
				return nil, fmt.Errorf("invalid file change diff header %q", bytes.TrimSpace(line))
			}
			// Both Git path fields end with the same numeric ID, even for
			// deleted and added files where the directory prefixes can differ.
			id := path.Base(string(fields[3]))
			parsed, parseErr := strconv.Atoi(id)
			if parseErr != nil || parsed < 0 || parsed >= len(names) || path.Base(string(fields[2])) != id {
				return nil, fmt.Errorf("invalid file change diff path %q", fields[3])
			}
			index = parsed
		} else if index >= 0 {
			patch.Write(line)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	flush()
	for i, name := range names {
		if changes[i].Name == "" {
			changes[i] = ParsePatch(filepath.ToSlash(name), nil)
		}
	}
	return changes, nil
}
