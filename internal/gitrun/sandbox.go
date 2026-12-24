package gitrun

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

var userKeys = regexp.MustCompile(`(?i)^(filter\..*|commit\.cleanup|i18n\..*|core\.(autocrlf|eol|safecrlf|whitespace|commentchar|commentstring|longpaths|precomposeunicode|quotepath))$`)

type detached struct{ context.Context }

func (detached) Value(any) any { return nil }

func sandboxRoot(dir string) (string, bool) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil || !isolation.InternalAvailable() {
		return "", false
	}
	for {
		if info, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, (info.IsDir() || isolation.LinkedGitDirectory(dir) != "") && !isolation.PrivateWorkspace(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func sandboxed(ctx context.Context, root, dir string, all []setting, args ...string) ([]byte, []byte, error) {
	config, cleanup, err := userConfiguration(all)
	if err != nil {
		return nil, nil, err
	}
	defer cleanup()
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, nil, err
	}
	ctx = usage.WithPolicy(detached{ctx}, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace", Allowed: []string{config}})
	full := []string{"-C", dir}
	for _, override := range requiredFilters(all) {
		full = append(full, "-c", override)
	}
	program, args := "git", append(full, args...)
	if runtime.GOOS != "windows" {
		program, args = "/bin/sh", append([]string{"-c", `exec git "$@"`, "git"}, args...)
	}
	cmd := childproc.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	closeSandbox, err := isolation.Prepare(ctx, cmd, false, map[string]string{"GIT_CONFIG_GLOBAL": config, "GIT_TERMINAL_PROMPT": "0"})
	if err != nil {
		return nil, nil, fmt.Errorf("prepare the Git sandbox: %w", err)
	}
	defer closeSandbox()
	var output, problems bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &problems
	if err := isolation.Start(cmd); err != nil {
		return nil, nil, fmt.Errorf("start the Git sandbox: %w", err)
	}
	err = cmd.Wait()
	return output.Bytes(), problems.Bytes(), err
}

func userConfiguration(all []setting) (string, func(), error) {
	file, err := os.CreateTemp("", "solomon-gitconfig-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	var content strings.Builder
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	for _, item := range all {
		first, last := strings.Index(item.key, "."), strings.LastIndex(item.key, ".")
		if item.scope != "global" || first < 0 || !userKeys.MatchString(item.key) {
			continue
		}
		section := item.key[:first]
		if first != last {
			section += ` "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(item.key[first+1:last]) + `"`
		}
		fmt.Fprintf(&content, "[%s]\n\t%s = \"%s\"\n", section, item.key[last+1:], quote.Replace(item.value))
	}
	_, err = file.WriteString(content.String())
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return file.Name(), cleanup, nil
}
