package tools

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type protectedConfig struct {
	path     string
	location string
	info     os.FileInfo
}

func currentProtectedConfig() protectedConfig {
	path, err := paths.ConfigPath()
	if err != nil {
		return protectedConfig{}
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return protectedConfig{}
	}
	location, _ := existingRealPath(path)
	info, _ := os.Stat(path)
	return protectedConfig{path: path, location: location, info: info}
}

func (config protectedConfig) matches(path string, info os.FileInfo) bool {
	return path == config.path || path == config.location ||
		(config.info != nil && info != nil && os.SameFile(config.info, info))
}

func (config protectedConfig) check(path string, protectAncestors bool) error {
	if config.path == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	location, _ := existingRealPath(abs)
	info, _ := os.Stat(abs)
	if config.matches(abs, info) || pathInside(abs, config.path) ||
		(config.location != "" && location != "" && pathInside(location, config.location)) ||
		(protectAncestors && (pathInside(config.path, abs) ||
			(config.location != "" && location != "" && pathInside(config.location, location)))) {
		return config.denied()
	}
	return nil
}

func (config protectedConfig) denied() error {
	return fmt.Errorf("direct access to Solomon configuration is restricted; use settings for supported preferences")
}

func checkedMutationPath(env *Env, path string) (string, error) {
	location, err := jailedPath(env, path)
	if err != nil {
		return "", err
	}
	if err := currentProtectedConfig().check(location, true); err != nil {
		return "", err
	}
	return location, nil
}
