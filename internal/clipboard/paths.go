package clipboard

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const maxPastedPathBytes = 16 << 10

const darwinFilesScript = `ObjC.import("AppKit");
var items = $.NSPasteboard.generalPasteboard.pasteboardItems, paths = [];
for (var i = 0; i < items.count; i++) {
  var address = items.objectAtIndex(i).stringForType("public.file-url");
  if (!address.isNil()) paths.push(ObjC.unwrap($.NSURL.URLWithString(address).path));
}
paths.join("\n");`

const windowsFilesScript = psLoadWinForms + `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; [System.Windows.Forms.Clipboard]::GetFileDropList()`

func Files(ctx context.Context) ([]string, error) {
	var paths []string
	var output []byte
	var err error
	switch runtime.GOOS {
	case "linux":
		paths, err = readLinuxFiles(ctx)
	case "darwin":
		output, err = childproc.Command("osascript", "-l", "JavaScript", "-e", darwinFilesScript).Output()
	case "windows":
		output, err = clipboardPowerShell(windowsFilesScript).Output()
	default:
		err = ErrUnavailable
	}
	if err != nil {
		return nil, err
	}
	if paths == nil {
		paths = pathLines(string(output))
	}
	return existingFiles(paths), nil
}

func FilesInText(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxPastedPathBytes {
		return nil
	}
	for _, paths := range [][]string{{text}, parseURIList(text), pathLines(text), splitPaths(text)} {
		if found := existingFiles(paths); len(found) > 0 && len(found) == len(paths) {
			return found
		}
	}
	return nil
}

func existingFiles(paths []string) []string {
	var found []string
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			found = append(found, filepath.Clean(path))
		}
	}
	return found
}

func pathLines(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
}

func parseURIList(text string) []string {
	var paths []string
	for _, line := range pathLines(text) {
		address, err := url.Parse(strings.TrimSpace(line))
		if err != nil || address.Scheme != "file" || (address.Host != "" && address.Host != "localhost") {
			continue
		}
		path := address.Path
		if runtime.GOOS == "windows" {
			path = strings.TrimPrefix(path, "/")
		}
		paths = append(paths, filepath.FromSlash(path))
	}
	return paths
}

func splitPaths(text string) []string {
	var paths []string
	var current strings.Builder
	quote, escaped, started := rune(0), false, false
	for _, r := range text {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'' && runtime.GOOS != "windows":
			escaped, started = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, started = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if started {
				paths = append(paths, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if started {
		paths = append(paths, current.String())
	}
	return paths
}
