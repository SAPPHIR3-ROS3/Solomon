package tools

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type protectedPath struct {
	path     string
	location string
	info     os.FileInfo
}
type protectedConfig []protectedPath

func currentProtectedConfig() protectedConfig {
	var files protectedConfig
	for _, getPath := range []func() (string, error){paths.ConfigPath, paths.WebApprovalsPath, paths.WebApprovalClientPath} {
		path, err := getPath()
		if err != nil {
			continue
		}
		path, err = filepath.Abs(path)
		if err != nil {
			continue
		}
		location, _ := existingRealPath(path)
		info, _ := os.Stat(path)
		files = append(files, protectedPath{path, location, info})
	}
	return files
}

func (config protectedConfig) matches(path string, info os.FileInfo) bool {
	for _, file := range config {
		if file.matches(path, info) {
			return true
		}
	}
	return false
}

func (config protectedPath) matches(path string, info os.FileInfo) bool {
	return path == config.path || path == config.location ||
		(config.info != nil && info != nil && os.SameFile(config.info, info))
}

func (config protectedConfig) check(path string, protectAncestors bool) error {
	if len(config) == 0 {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	location, _ := existingRealPath(abs)
	info, _ := os.Stat(abs)
	for _, file := range config {
		if file.matches(abs, info) || pathInside(abs, file.path) ||
			(file.location != "" && location != "" && pathInside(location, file.location)) ||
			(protectAncestors && (pathInside(file.path, abs) ||
				(file.location != "" && location != "" && pathInside(file.location, location)))) {
			return config.denied()
		}
	}
	return nil
}

func (config protectedConfig) denied() error {
	return fmt.Errorf("direct access to Solomon configuration is restricted; use settings for supported preferences")
}

func checkedMutationPath(env *Env, path string) (string, error) {
	if isChatMedia(path) {
		return "", errChatMediaReadOnly
	}
	location, err := jailedPath(env, path)
	if err != nil {
		return "", err
	}
	if err := currentProtectedConfig().check(location, true); err != nil {
		return "", err
	}
	return location, nil
}
