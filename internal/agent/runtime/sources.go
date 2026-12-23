package agentruntime

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	solomonmcp "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
)

type researchCandidate struct {
	id, title, keywords string
	read                func() string
}

func (r *Runtime) researchSources(manager *solomonmcp.Manager) research.SourceLoader {
	root, access := r.ProjRoot, r.FileAccess
	return func(ctx context.Context, question string, limit int, yield func(research.Source) bool) {
		if root != "" && access != agenttools.FileAccessNone {
			loadProjectResearch(ctx, root, question, limit, yield)
		}
		if manager != nil && manager.WaitReady(ctx) == nil {
			loadMCPResearch(ctx, manager, question, limit, yield)
		}
	}
}

func loadProjectResearch(ctx context.Context, project, question string, limit int, yield func(research.Source) bool) {
	root, err := os.OpenRoot(project)
	if err != nil {
		return
	}
	defer root.Close()
	cmd := childproc.CommandContext(ctx, "git", "ls-files", "-z", "--", ".")
	cmd.Dir = project
	paths, err := cmd.Output()
	if err != nil {
		return
	}
	var candidates []researchCandidate
	for _, path := range strings.Split(string(paths), "\x00") {
		if path == "" || !filepath.IsLocal(filepath.FromSlash(path)) {
			continue
		}
		name := strings.ToLower(filepath.Base(path))
		if name != "readme" && !strings.Contains("|.md|.mdx|.txt|.rst|.adoc|.go|.ts|.tsx|.js|.jsx|.py|.rs|.java|.c|.cpp|.h|.css|.html|.swift|.kt|.cs|", "|"+filepath.Ext(name)+"|") {
			continue
		}
		if strings.HasPrefix(name, ".") || strings.Contains(name, "secret") || strings.Contains(name, "credential") {
			continue
		}
		id := (&url.URL{Scheme: "workspace", Path: "/" + path}).String()
		candidates = append(candidates, researchCandidate{id, path, path, func() string {
			info, err := root.Lstat(filepath.FromSlash(path))
			if err != nil || !info.Mode().IsRegular() {
				return ""
			}
			file, err := root.Open(filepath.FromSlash(path))
			if err != nil {
				return ""
			}
			defer file.Close()
			data, err := io.ReadAll(io.LimitReader(file, int64(limit)))
			if err != nil || strings.ContainsRune(string(data), 0) {
				return ""
			}
			return string(data)
		}})
	}
	yieldResearchCandidates(ctx, question, limit, candidates, yield)
}

func loadMCPResearch(ctx context.Context, manager *solomonmcp.Manager, question string, limit int, yield func(research.Source) bool) {
	var candidates []researchCandidate
	for _, server := range manager.Servers() {
		if server.Capabilities == nil || server.Capabilities.Resources == nil {
			continue
		}
		resources, err := manager.ListResources(ctx, server.Name)
		if err != nil {
			continue
		}
		for _, resource := range resources {
			id := (&url.URL{Scheme: "mcp", Path: "/" + server.Name, RawQuery: url.Values{"uri": {resource.URI}}.Encode()}).String()
			candidates = append(candidates, researchCandidate{id, server.Name + " / " + resource.Name, resource.URI + " " + resource.Name + " " + resource.Description, func() string {
				result, err := manager.ReadResource(ctx, server.Name, resource.URI)
				if err != nil {
					return ""
				}
				var body strings.Builder
				for _, item := range result.Contents {
					remaining := limit - body.Len()
					if remaining <= 0 {
						break
					}
					body.WriteString(item.Text[:min(len(item.Text), remaining)])
					if body.Len() < limit {
						body.WriteByte('\n')
					}
				}
				return body.String()
			}})
		}
	}
	yieldResearchCandidates(ctx, question, limit, candidates, yield)
}

func yieldResearchCandidates(ctx context.Context, question string, limit int, candidates []researchCandidate, yield func(research.Source) bool) {
	terms := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	scores := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		keywords := strings.ToLower(candidate.keywords)
		for _, term := range terms {
			if len(term) >= 3 && strings.Contains(keywords, term) {
				scores[candidate.id]++
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		if scores[left.id] != scores[right.id] {
			return scores[left.id] > scores[right.id]
		}
		return left.id < right.id
	})
	count := 0
	for _, candidate := range candidates[:min(30, len(candidates))] {
		if ctx.Err() != nil || count == 5 {
			break
		}
		body := candidate.read()
		if len(body) > limit {
			body = body[:limit]
		}
		body = strings.TrimSpace(strings.ToValidUTF8(body, ""))
		if body == "" || utf8.RuneCountInString(body) < 10 {
			continue
		}
		count++
		if !yield(research.Source{ID: candidate.id, Title: candidate.title, Text: body}) {
			break
		}
	}
}
