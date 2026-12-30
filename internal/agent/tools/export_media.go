package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const exportMediaDescription = "Save copies of this conversation's widgets, generated images or videos as files. Give either Widget, a widget ID (a gallery or video widget exports every item, an HTML widget exports a page that opens on its own in a browser, without network access: solomon.fetch fails there, so live data does not update), or Paths, a list of chat:// paths. " +
	"Destination is a folder, or a file path when exactly one file is exported; it defaults to the project folder. The Files access level decides where it can be: the project folder, the home directory with user, anywhere with system. A path ending with an extension is a file path unless it ends with /. Missing folders are created and existing files are never overwritten: names in a folder get a number, an existing file path fails. " +
	"Widgets and generated media are shown without exporting them, so use this only when the user asks for the files or the task needs them outside the conversation. ExportRequest fields: Widget, Paths []string, Destination. ExportResult fields: Files []ExportedFile{Path, SizeBytes}, Count."

type exportMediaArgs struct {
	Widget      string   `json:"widget"`
	Paths       []string `json:"paths"`
	Destination string   `json:"destination"`
}

type exportItem struct {
	name   string
	data   []byte
	target string
}

func execExportMedia(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args exportMediaArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	items, err := exportItems(env, args)
	if err != nil {
		return nil, fmt.Errorf("exportMedia: %w", err)
	}
	if err := exportTargets(env, items, args.Destination); err != nil {
		return nil, fmt.Errorf("exportMedia: %w", err)
	}
	targets := make([]string, 0, len(items))
	for _, item := range items {
		targets = append(targets, item.target)
	}
	return withFileEdit(ctx, env, targets, func() (any, error) {
		files := make([]map[string]any, 0, len(items))
		names := make([]string, 0, len(items))
		for _, item := range items {
			stageBeforeEdit(env, item.target)
			if err := imagegen.WriteNew(item.target, item.data); err != nil {
				return nil, fmt.Errorf("exportMedia: saved %d of %d files: %w", len(files), len(items), err)
			}
			stageAfterEdit(env, "create", item.target, "")
			stageProjectPath(env, item.target)
			path := displayPath(env, item.target)
			files = append(files, map[string]any{"path": path, "size_bytes": len(item.data)})
			names = append(names, path)
		}
		return map[string]any{"files": files, "count": len(files), "content": "Saved " + strings.Join(names, ", ")}, nil
	})
}

func exportItems(env *Env, args exportMediaArgs) ([]exportItem, error) {
	id := strings.TrimSpace(args.Widget)
	if (id == "") == (len(args.Paths) == 0) {
		return nil, errors.New("give either widget or paths")
	}
	if id != "" {
		return widgetExportItems(env, id)
	}
	if len(args.Paths) > widgets.MaxItems {
		return nil, fmt.Errorf("at most %d paths are allowed", widgets.MaxItems)
	}
	items := make([]exportItem, 0, len(args.Paths))
	for _, path := range args.Paths {
		if name, ok := widgets.MediaName(path); !ok || name == "" {
			return nil, fmt.Errorf("%q is not a chat:// file; use copyFile for other files", path)
		}
		source, err := chatMediaPath(env, path)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(source)
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s does not exist in this conversation", path)
		}
		if err != nil {
			return nil, err
		}
		items = append(items, exportItem{name: filepath.Base(source), data: data})
	}
	return items, nil
}

func widgetExportItems(env *Env, id string) ([]exportItem, error) {
	projectHex, chatID, err := widgetChat(env)
	if err != nil {
		return nil, err
	}
	widget, err := widgets.Get(projectHex, chatID, id)
	if err != nil {
		return nil, fmt.Errorf("widget %s: %w", id, err)
	}
	items := make([]exportItem, 0, len(widget.Items))
	for _, item := range widget.Items {
		data, err := widgets.ReadItem(projectHex, chatID, item)
		if err != nil {
			return nil, fmt.Errorf("widget %s: %w", id, err)
		}
		name, data := widgets.ExportItem(widget, item, data)
		items = append(items, exportItem{name: name, data: data})
	}
	return items, nil
}

func exportTargets(env *Env, items []exportItem, destination string) error {
	destination = strings.TrimSpace(destination)
	path, err := checkedMutationPath(env, destination)
	if err != nil {
		return err
	}
	info, statErr := os.Stat(path)
	folder := statErr == nil && info.IsDir()
	if !folder && filepath.Ext(path) != "" && !strings.HasSuffix(destination, "/") {
		if len(items) != 1 {
			return fmt.Errorf("%s is a file path but %d files are exported; give a folder", destination, len(items))
		}
		if statErr == nil {
			return fmt.Errorf("%s already exists", destination)
		}
		if want := filepath.Ext(items[0].name); !sameExtension(filepath.Ext(path), want) {
			return fmt.Errorf("%s has the wrong extension: this file is %s (end a folder path with /)", destination, want)
		}
		items[0].target = path
		return nil
	}
	taken := make(map[string]bool, len(items))
	for i := range items {
		target, err := freeTarget(filepath.Join(path, items[i].name), taken)
		if err != nil {
			return err
		}
		if err := currentProtectedConfig().check(target, true); err != nil {
			return err
		}
		items[i].target = target
		taken[target] = true
	}
	return nil
}

func freeTarget(path string, taken map[string]bool) (string, error) {
	for attempt := 1; attempt <= maxNameAttempts; attempt++ {
		candidate := numberedPath(path, attempt)
		if taken[candidate] {
			continue
		}
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no free file name for %s", filepath.Base(path))
}

func sameExtension(a, b string) bool {
	normalize := func(ext string) string {
		switch ext = strings.ToLower(ext); ext {
		case ".jpeg":
			return ".jpg"
		case ".htm":
			return ".html"
		}
		return ext
	}
	return normalize(a) == normalize(b)
}
