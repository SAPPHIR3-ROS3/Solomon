package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	FileAccessNone      = "none"
	FileAccessWorkspace = "workspace"
	FileAccessUser      = "user"
	FileAccessSystem    = "system"
)

func jailedPath(env *Env, p string) (string, error) {
	return checkedPath(env, p, true)
}

func checkedPath(env *Env, p string, checkLinkTarget bool) (string, error) {
	if env == nil {
		return "", boundaryError(p, "")
	}
	if isChatMedia(p) {
		return chatMediaPath(env, p)
	}
	abs, err := absoluteProjectPath(env.ProjRoot, p)
	if err != nil {
		return "", err
	}
	access := env.FileAccess
	if access == "" {
		access = FileAccessWorkspace
	}
	parent, err := existingRealPath(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	location := filepath.Join(parent, filepath.Base(abs))
	if err := currentProtectedConfig().check(location, false); err != nil {
		return "", err
	}
	if access == FileAccessSystem || pathMatchesAny(location, env.AllowedPaths) {
		return location, nil
	}
	info, statErr := os.Lstat(location)
	if checkLinkTarget && statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		target, evalErr := filepath.EvalSymlinks(location)
		if evalErr != nil {
			return "", evalErr
		}
		if pathMatchesAny(target, env.AllowedPaths) || pathAllowed(env, access, target) {
			return location, nil
		}
		return "", boundaryError(p, access)
	}
	if pathAllowed(env, access, location) {
		return location, nil
	}
	return "", boundaryError(p, access)
}

func boundaryError(p, access string) error {
	switch access {
	case FileAccessNone:
		return fmt.Errorf("path %q is outside the attached files: Files is none, so only files attached to this chat are available. Ask the user to attach the file or raise Files to workspace, user or system", p)
	case FileAccessWorkspace:
		return fmt.Errorf("path %q is outside the file access boundary: Files is workspace, so only the project folder and files attached to this chat are available. Ask the user to attach the file or raise Files to user (home directory and user configuration) or system", p)
	case FileAccessUser:
		return fmt.Errorf("path %q is outside the file access boundary: Files is user, so only the project folder, the home directory and files attached to this chat are available. Ask the user to attach the file or raise Files to system", p)
	default:
		return fmt.Errorf("path %q is outside the file access boundary", p)
	}
}

func pathAllowed(env *Env, access, path string) bool {
	if access == FileAccessNone {
		return pathMatchesAny(path, env.AllowedPaths)
	}
	roots := []string{env.ProjRoot}
	if access == FileAccessUser {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			roots = append(roots, home)
		}
	}
	for _, root := range roots {
		real, err := existingRealPath(root)
		if err != nil || real == "" {
			continue
		}
		if pathInside(path, real) {
			return true
		}
	}
	return false
}

func absoluteProjectPath(root, p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		p = "."
	}
	abs := resolveProjectPath(root, p)
	if !filepath.IsAbs(abs) {
		var err error
		abs, err = filepath.Abs(abs)
		if err != nil {
			return "", err
		}
	}
	return filepath.Clean(abs), nil
}

func storedPath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == "." || !filepath.IsLocal(relative) {
		return path
	}
	current := root
	for name := range strings.SplitSeq(relative, string(filepath.Separator)) {
		entries, err := os.ReadDir(current)
		if err != nil {
			return path
		}
		current = filepath.Join(current, storedName(current, name, entries))
	}
	return current
}

func storedName(directory, name string, entries []os.DirEntry) string {
	if slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return entry.Name() == name }) {
		return name
	}
	wanted, err := os.Lstat(filepath.Join(directory, name))
	if err != nil {
		return name
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && os.SameFile(wanted, info) {
			return entry.Name()
		}
	}
	return name
}

func existingRealPath(abs string) (string, error) {
	abs = filepath.Clean(abs)
	if abs == "" {
		return "", nil
	}
	current := abs
	var pending []string
	for {
		_, err := os.Lstat(current)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs, nil
		}
		pending = append([]string{filepath.Base(current)}, pending...)
		current = parent
	}
	resolved, err := filepath.EvalSymlinks(current)
	if err != nil {
		return "", err
	}
	for _, name := range pending {
		resolved = filepath.Join(resolved, name)
	}
	return filepath.Clean(resolved), nil
}

func pathInside(path, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	if path == "" || root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func pathMatchesAny(path string, allowed []string) bool {
	for _, item := range allowed {
		if item == "" {
			continue
		}
		if !filepath.IsAbs(item) {
			absolute, err := filepath.Abs(item)
			if err != nil {
				continue
			}
			item = absolute
		}
		real, err := existingRealPath(item)
		if err != nil || real == "" {
			continue
		}
		if path == real || path == filepath.Clean(item) {
			return true
		}
	}
	return false
}
