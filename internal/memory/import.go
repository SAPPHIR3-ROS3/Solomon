package memory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const ExportPrompt = "List only saved memories, one per line as kind: text (fact, preference, decision or rule). Mark all instructions as rule. No secrets, headings or commentary. Maximum 500 characters per line."

type ImportRequest struct{ App, Text, Confirm string }
type Preview struct {
	Items          []Entry
	Token          string
	Saved, Skipped int
}

func Import(ctx context.Context, req ImportRequest) (Preview, error) {
	p := Preview{Items: []Entry{}}
	seen := map[string]bool{}
	add := func(kind, text, source string) {
		e := Entry{Wing: req.App, Room: "Imported", Text: text, Kind: kind, Quote: source, Everywhere: true}
		if e.clean() != nil || HasSecret(text) || HasSecret(source) {
			p.Skipped++
			return
		}
		key := strings.ToLower(e.Text)
		if !seen[key] {
			p.Items = append(p.Items, e)
			seen[key] = true
		}
	}
	switch req.App {
	case "chatgpt", "claude":
		for _, line := range strings.Split(req.Text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "\x60\x60\x60") {
				continue
			}
			if strings.HasPrefix(line, "[") {
				if _, rest, ok := strings.Cut(line, "] - "); ok {
					line = rest
				}
			}
			line = strings.TrimPrefix(line, "- ")
			kind, text, ok := strings.Cut(line, ": ")
			if !ok {
				kind, text = "rule", line
			}
			add(strings.ToLower(kind), text, req.App)
		}
	case "claude-code", "codex":
		if err := localNotes(ctx, req.App, add); err != nil {
			return Preview{}, err
		}
	default:
		return Preview{}, fmt.Errorf("unknown memory source")
	}
	data, err := json.Marshal(p.Items)
	if err != nil {
		return Preview{}, err
	}
	p.Token = fmt.Sprintf("%x", sha256.Sum256(data))
	if req.Confirm == "" {
		return p, nil
	}
	if req.Confirm != p.Token {
		return Preview{}, fmt.Errorf("preview changed; review again")
	}
	err = write(ctx, func(tx *sql.Tx) error {
		for _, entry := range p.Items {
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM drawer WHERE project='' AND text=? COLLATE NOCASE)", entry.Text).Scan(&exists); err != nil {
				return err
			}
			if exists {
				continue
			}
			if _, err := insertDrawer(tx, "", entry, time.Now().UnixNano()); err != nil {
				return err
			}
			p.Saved++
		}
		return nil
	})
	if err != nil {
		return Preview{}, err
	}
	return p, nil
}
func localNotes(ctx context.Context, app string, add func(string, string, string)) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := os.Getenv("CODEX_HOME")
	if dir == "" {
		dir = filepath.Join(home, ".codex")
	}
	patterns := []string{"memories/MEMORY.md", "memories/memory_summary.md", "memories_v2/*.md"}
	if app == "claude-code" {
		dir = os.Getenv("CLAUDE_CONFIG_DIR")
		if dir == "" {
			dir = filepath.Join(home, ".claude")
		}
		patterns = []string{"projects/*/memory/*.md"}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, pattern := range patterns {
		paths, err := fs.Glob(root.FS(), pattern)
		if err != nil {
			return err
		}
		for _, path := range paths {
			if err := ctx.Err(); err != nil {
				return err
			}
			if app == "claude-code" && filepath.Base(path) == "MEMORY.md" || filepath.Base(path) == "raw_memories.md" {
				continue
			}
			info, err := fs.Stat(root.FS(), path)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() > 4<<20 {
				continue
			}
			data, err := fs.ReadFile(root.FS(), path)
			if err != nil {
				return err
			}
			s := strings.ReplaceAll(string(data), "\r\n", "\n")
			if app == "codex" {
				include := filepath.Base(path) != "MEMORY.md"
				for _, line := range strings.Split(s, "\n") {
					if strings.HasPrefix(line, "#") {
						title := strings.ToLower(line)
						include = strings.Contains(title, "learning") || strings.Contains(title, "tips") || strings.Contains(title, "preference") || strings.Contains(title, "user profile")
					}
					if include && strings.HasPrefix(line, "- ") {
						add("rule", line[2:], path)
					}
				}
				continue
			}
			var meta struct {
				Type, Description string
				Metadata          struct{ Type string }
			}
			if head, body, ok := strings.Cut(strings.TrimPrefix(s, "---\n"), "\n---\n"); ok {
				if err := yaml.Unmarshal([]byte(head), &meta); err != nil {
					return err
				}
				s = body
			}
			kind := "rule"
			if meta.Metadata.Type != "" {
				meta.Type = meta.Metadata.Type
			}
			switch meta.Type {
			case "project", "reference":
				kind = "fact"
			case "user":
				kind = "preference"
			}
			text, _, _ := strings.Cut(strings.TrimSpace(s), "\n\n")
			if text == "" {
				text = meta.Description
			}
			add(kind, text, path)
		}
	}
	return nil
}
