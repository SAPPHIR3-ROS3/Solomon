package memory

import (
	"context"
	"database/sql"
	"fmt"
	"gopkg.in/yaml.v3"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type note struct {
	ID, Kind, Keywords, Project, Wing, Room, Updated string
	Origin                                           []string
}

func folder(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_", r) {
			return r
		}
		return '_'
	}, s)
	s = strings.TrimSpace(s)
	if !filepath.IsLocal(s) {
		return "_" + s
	}
	return s
}

const related = "\n\n<!-- solomon-links -->"

func Obsidian(ctx context.Context, mode, dir string) (int, error) {
	if !filepath.IsAbs(dir) {
		return 0, fmt.Errorf("enter an absolute folder path")
	}
	switch mode {
	case "export":
		return ExportObsidian(ctx, dir)
	case "import":
		return ImportObsidian(ctx, dir)
	}
	return 0, fmt.Errorf("expected export or import")
}

func ExportObsidian(ctx context.Context, dir string) (int, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return 0, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	count := 0
	err = read(ctx, func(tx *sql.Tx) error {
		list, err := queryDrawers(tx, "ORDER BY d.id")
		if err != nil {
			return err
		}
		for _, d := range list {
			if err := ctx.Err(); err != nil {
				return err
			}
			meta := note{d.ID, d.Kind, d.Keywords, d.Project, d.Wing, d.Room, d.UpdatedAt, d.Chats}
			header, err := yaml.Marshal(meta)
			if err != nil {
				return err
			}
			body := "---\n" + string(header) + "---\n\n" + d.Text + related
			links, err := linksOf(tx, d)
			if err != nil {
				return err
			}
			for _, l := range links {
				if l.From == d.ID && strings.HasPrefix(l.To, "d") {
					body += "\n- [[" + l.To + "]] " + l.Text
				}
			}
			if HasSecret(body) {
				continue
			}
			path := filepath.Join(folder(d.Wing), folder(d.Room))
			if err := root.MkdirAll(path, 0700); err != nil {
				return err
			}
			name := filepath.Join(path, d.ID+".md")
			f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = f.WriteString(body + "\n")
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			count++
		}
		return nil
	})
	return count, err
}
func ImportObsidian(ctx context.Context, dir string) (int, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	count := 0
	err = write(ctx, func(tx *sql.Tx) error {
		return fs.WalkDir(root.FS(), ".", func(path string, file fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !file.Type().IsRegular() || !strings.HasSuffix(path, ".md") {
				return nil
			}
			info, err := file.Info()
			if err != nil {
				return err
			}
			if info.Size() > 1<<20 {
				return nil
			}
			data, err := root.ReadFile(path)
			if err != nil {
				return err
			}
			s := strings.ReplaceAll(string(data), "\r\n", "\n")
			head, body, ok := strings.Cut(strings.TrimPrefix(s, "---\n"), "\n---\n")
			if !ok || !strings.Contains(body, related) {
				return nil
			}
			var m note
			if err := yaml.Unmarshal([]byte(head), &m); err != nil {
				return err
			}
			id, err := drawerNumber(m.ID)
			if err != nil {
				return err
			}
			d, err := loadDrawer(tx, id)
			if err != nil {
				return err
			}
			text, _, _ := strings.Cut(body, related)
			next := Entry{Kind: m.Kind, Keywords: m.Keywords, Text: strings.TrimSpace(text), Wing: m.Wing, Room: m.Room, Quote: d.Quote}
			if err := next.clean(); err != nil {
				return err
			}
			if d.Text == next.Text && d.Kind == next.Kind && d.Keywords == next.Keywords && d.Wing == next.Wing && d.Room == next.Room {
				return nil
			}
			if m.Project != d.Project || m.Updated != d.UpdatedAt || HasSecret(s) {
				return fmt.Errorf("cannot safely import %s", path)
			}
			if err := replaceDrawer(tx, id, d, d.Project, next, time.Now().UnixNano()); err != nil {
				return err
			}
			count++
			return setPending(tx, id, next.Kind == "rule")
		})
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
