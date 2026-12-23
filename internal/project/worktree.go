package project

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/gofrs/flock"
)

type Worktree struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

var worktreeWords = regexp.MustCompile(`[a-z0-9]+`)

func WorktreeSlug(name string) string {
	slug := strings.Join(worktreeWords.FindAllString(strings.ToLower(name), 5), "-")
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}
	switch slug {
	case "", "con", "prn", "aux", "nul", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9", "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
		return "new-worktree"
	default:
		return slug
	}
}

func CreateWorktree(ctx context.Context, projectID, root, name string) (Worktree, error) {
	if projectID == "" {
		return Worktree{}, fmt.Errorf("a project is required")
	}
	directory, err := config.WorktreeDirectory(projectID)
	if err != nil {
		return Worktree{}, err
	}
	directory = filepath.Join(directory, projectID)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Worktree{}, err
	}
	lock := flock.New(filepath.Join(directory, ".create.lock"))
	if locked, err := lock.TryLockContext(ctx, 50*time.Millisecond); err != nil || !locked {
		if err != nil {
			return Worktree{}, err
		}
		return Worktree{}, fmt.Errorf("could not lock the worktree directory")
	}
	defer lock.Unlock()
	base := childproc.CommandContext(ctx, "git", "-C", root, "rev-parse", "--verify", "HEAD^{commit}")
	head, err := base.Output()
	if err != nil {
		return Worktree{}, fmt.Errorf("the project needs a Git commit before creating a worktree: %w", err)
	}
	slug := WorktreeSlug(name)
	for index := 1; index <= 100; index++ {
		branch := slug
		if index > 1 {
			branch += strconv.Itoa(index)
		}
		path := filepath.Join(directory, branch)
		if _, err := os.Lstat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return Worktree{}, err
		}
		if childproc.CommandContext(ctx, "git", "-C", root, "show-ref", "--verify", "--quiet", "refs/heads/"+branch).Run() == nil {
			continue
		}
		cmd := childproc.CommandContext(ctx, "git", "-C", root, "-c", "core.hooksPath="+os.DevNull, "worktree", "add", "-b", branch, "--", path, strings.TrimSpace(string(head)))
		if output, err := cmd.CombinedOutput(); err != nil {
			return Worktree{}, fmt.Errorf("create worktree: %w: %s", err, strings.TrimSpace(string(output)))
		}
		return Worktree{Path: path, Branch: branch}, nil
	}
	return Worktree{}, fmt.Errorf("could not find an available worktree name")
}
