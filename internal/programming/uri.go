package programming

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

func DocumentURI(path string) string {
	path = filepath.ToSlash(path)
	if strings.HasPrefix(path, "//") {
		host, tail, _ := strings.Cut(strings.TrimPrefix(path, "//"), "/")
		return (&url.URL{Scheme: "file", Host: host, Path: "/" + tail}).String()
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func DocumentPath(uri string) (string, bool) {
	parsed, err := url.Parse(uri)
	if err != nil || !strings.EqualFold(parsed.Scheme, "file") {
		return "", false
	}
	path := parsed.Path
	if runtime.GOOS == "windows" {
		if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
			return filepath.Clean(`\\` + parsed.Host + filepath.FromSlash(path)), true
		}
		path = strings.TrimPrefix(path, "/")
		if len(path) > 1 && path[1] == ':' {
			path = strings.ToUpper(path[:1]) + path[1:]
		}
	}
	if path == "" {
		return "", false
	}
	return filepath.Clean(filepath.FromSlash(path)), true
}
