package imagegen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	gptImageName    = "GPT Image"
	cursorImageName = "Grok Imagine"
)

var reportedModelFiles = map[string]string{
	AutoModel:   "image-auto-model",
	CursorModel: "image-cursor-model",
}

var reportedModelRE = regexp.MustCompile(`^(?:chat)?gpt-image(?:-[a-z0-9.]+)*$`)
var modelDateRE = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)
var agentNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{1,39}$`)

// RememberModel records what the provider reported for AutoModel or CursorModel.
func RememberModel(model, reported string) error {
	reported = strings.TrimSpace(reported)
	switch model {
	case AutoModel:
		reported = strings.ToLower(reported)
		if !reportedModelRE.MatchString(reported) {
			return nil
		}
	case CursorModel:
		if reported == CursorModel || !agentNameRE.MatchString(reported) {
			return nil
		}
	default:
		return nil
	}
	path, err := reportedModelPath(model)
	if err != nil {
		return err
	}
	if current, err := os.ReadFile(path); err == nil && string(current) == reported {
		return nil
	}
	return os.WriteFile(path, []byte(reported), 0o600)
}

// ModelName is the display name of AutoModel or CursorModel, following the
// model reported with the latest image. Other models have none.
func ModelName(model string) string {
	if _, ok := reportedModelFiles[model]; !ok {
		return ""
	}
	var reported string
	if path, err := reportedModelPath(model); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			reported = strings.TrimSpace(string(data))
		}
	}
	if model == AutoModel {
		return gptModelName(reported)
	}
	if agentNameRE.MatchString(reported) {
		return reported
	}
	return cursorImageName
}

func gptModelName(reported string) string {
	if !reportedModelRE.MatchString(reported) {
		return gptImageName
	}
	_, version, _ := strings.Cut(reported, "gpt-image")
	version = strings.TrimSuffix(modelDateRE.ReplaceAllString(version, ""), "-codex")
	name := gptImageName
	for _, part := range strings.Split(version, "-") {
		if part != "" {
			name += " " + strings.ToUpper(part[:1]) + part[1:]
		}
	}
	return name
}

func reportedModelPath(model string) (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, reportedModelFiles[model]), nil
}
