package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

func worktreeSettingsPath(projectID string) (string, error) {
	root, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	if projectID != "" {
		if filepath.Base(projectID) != projectID || projectID == "." || projectID == ".." || strings.ContainsAny(projectID, "/\\:") {
			return "", fmt.Errorf("invalid project ID")
		}
		root, err = paths.ProjectRoot(projectID)
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(root, "worktrees-directory"), nil
}

func WorktreeDirectory(projectID string) (string, error) {
	path, err := worktreeSettingsPath(projectID)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		return string(data), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if projectID != "" {
		return WorktreeDirectory("")
	}
	return filepath.Join(filepath.Dir(path), "worktrees"), nil
}

func SetWorktreeDirectory(projectID, directory, base string) (string, error) {
	if strings.TrimSpace(directory) == "" || strings.ContainsAny(directory, "\x00\r\n") {
		return "", fmt.Errorf("enter a valid directory path")
	}
	if directory == "~" || strings.HasPrefix(directory, "~/") || strings.HasPrefix(directory, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		directory = filepath.Join(home, strings.TrimLeft(directory[1:], "/\\"))
	}
	if !filepath.IsAbs(directory) && base != "" {
		directory = filepath.Join(base, directory)
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(directory); err == nil && !info.IsDir() {
		return "", fmt.Errorf("path is not a directory")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	path, err := worktreeSettingsPath(projectID)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(parent, ".worktrees-directory-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(directory)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return "", err
	}
	return directory, nil
}
