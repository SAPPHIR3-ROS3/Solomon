package main

import (
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/licenses"
)

const textDirectory = "scripts/licenses/texts/"

type component struct {
	name, license, link string
	files               []string
}

var bundled = []component{
	{"Headroom", "Apache-2.0", "https://github.com/headroomlabs-ai/headroom", []string{"internal/compression/NOTICE", "internal/compression/LICENSE"}},
	{"Cursor Agent protocol", "MIT", "https://github.com/can1357/oh-my-pi", []string{"internal/auth/cursor/agentproto/NOTICE", "internal/auth/cursor/agentproto/LICENSE"}},
	{"go-gitignore", "MIT", "https://github.com/monochromegane/go-gitignore", []string{"internal/gitignore/LICENSE"}},
	{"whisper.cpp", "MIT", "https://github.com/ggml-org/whisper.cpp", []string{"internal/whisper/NOTICE", "internal/whisper/LICENSE"}},
	{"VSCode Icons", "MIT", "https://github.com/vscode-icons/vscode-icons", []string{"gui/public/vscode-icons/LICENSE.txt"}},
	{"VS Code grammars", "MIT", "https://github.com/microsoft/vscode", []string{textDirectory + "vscode.txt"}},
	{"models.dev logos", "MIT", "https://github.com/anomalyco/models.dev", []string{textDirectory + "models-dev.txt"}},
}

func components() ([]source, error) {
	result := make([]source, 0, len(bundled))
	for _, item := range bundled {
		text, err := readTexts(item.files)
		if err != nil {
			return nil, err
		}
		result = append(result, source{item.name, licenses.GroupComponent, item.license, item.link, text})
	}
	return result, nil
}

func readTexts(paths []string) (string, error) {
	var texts []string
	for _, path := range paths {
		data, err := os.ReadFile(filepath.FromSlash(path))
		if err != nil {
			return "", err
		}
		texts = append(texts, cleanText(string(data)))
	}
	return joinTexts(texts), nil
}
