package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/licenses"
)

var npmProjects = []string{"gui", "integrations/claude", "integrations/cursor"}

var npmTexts = map[string]string{
	"@connectrpc/connect-node": textDirectory + "connect.txt",
	"rehype-katex":             textDirectory + "remark-math.txt",
	"remark-math":              textDirectory + "remark-math.txt",
}

var npmTerms = map[string]string{
	"@anthropic-ai/claude-agent-sdk": "Anthropic commercial terms",
	"@cursor/sdk":                    "Cursor SDK terms",
}

func goModules() ([]source, error) {
	command := exec.Command("go", "list", "-m", "-f", "{{if not (or .Main .Indirect)}}{{.Path}}\t{{.Dir}}{{end}}", "all")
	command.Stderr = os.Stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list Go modules: %w", err)
	}
	var result []source
	for line := range strings.Lines(string(output)) {
		name, directory, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		texts, err := directoryTexts(directory)
		if err != nil {
			return nil, err
		}
		result = append(result, source{name: name, group: licenses.GroupGo, link: "https://pkg.go.dev/" + name, text: joinTexts(texts)})
	}
	return result, nil
}

func npmPackages() ([]source, error) {
	found := map[string]source{}
	for _, project := range npmProjects {
		var manifest struct {
			Dependencies map[string]string `json:"dependencies"`
		}
		if err := readJSON(filepath.Join(filepath.FromSlash(project), "package.json"), &manifest); err != nil {
			return nil, err
		}
		for name := range manifest.Dependencies {
			item, err := npmPackage(project, name)
			if err != nil {
				return nil, fmt.Errorf("%s: install its dependencies first: %w", project, err)
			}
			found[name] = item
		}
	}
	return slices.Collect(maps.Values(found)), nil
}

func npmPackage(project, name string) (source, error) {
	directory := filepath.Join(filepath.FromSlash(project), "node_modules", filepath.FromSlash(name))
	var manifest struct {
		License string `json:"license"`
	}
	if err := readJSON(filepath.Join(directory, "package.json"), &manifest); err != nil {
		return source{}, err
	}
	texts, err := directoryTexts(directory)
	if err != nil {
		return source{}, err
	}
	if path := npmTexts[name]; len(texts) == 0 && path != "" {
		text, err := readTexts([]string{path})
		if err != nil {
			return source{}, err
		}
		texts = []string{text}
	}
	license := manifest.License
	if terms := npmTerms[name]; terms != "" {
		license = terms
	}
	return source{name: name, group: licenses.GroupNPM, license: license, link: "https://www.npmjs.com/package/" + name, text: joinTexts(texts)}, nil
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
