package shellscope

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

type Scope struct {
	Unknown bool
	Commits bool
	Paths   []string
}

func (s Scope) ReadOnly() bool {
	return !s.Unknown && !s.Commits && len(s.Paths) == 0
}

const (
	tempRoot = "/\x00temp"
	maxDepth = 8
)

var assignmentRE = regexp.MustCompile(`(?s)^([A-Za-z_][A-Za-z_0-9]*)=(.*)$`)

type analyzer struct {
	root     string
	cwd      string
	cwdKnown bool
	vars     map[string]string
	scope    *Scope
	depth    int
}

func Analyze(root, script string) Scope {
	if runtime.GOOS == "windows" {
		return Scope{Unknown: true}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	scope := Scope{}
	a := &analyzer{root: root, cwd: root, cwdKnown: true, vars: map[string]string{}, scope: &scope}
	if home, err := os.UserHomeDir(); err == nil {
		a.vars["HOME"] = home
	}
	a.parse(script)
	if scope.Unknown {
		scope.Paths = nil
	}
	return scope
}

func (a *analyzer) child() *analyzer {
	next := *a
	next.depth++
	next.vars = make(map[string]string, len(a.vars))
	for name, value := range a.vars {
		next.vars[name] = value
	}
	return &next
}

func (a *analyzer) nested(script string) {
	if a.depth >= maxDepth {
		a.scope.Unknown = true
		return
	}
	a.child().parse(script)
}

func (a *analyzer) lookup(name string) (string, bool) {
	if name == "PWD" {
		return a.cwd, a.cwdKnown
	}
	value, ok := a.vars[name]
	return value, ok
}

func (a *analyzer) substitute(script string) (string, bool) {
	a.nested(script)
	fields := strings.Fields(script)
	if len(fields) == 0 {
		return "", true
	}
	switch fields[0] {
	case "pwd":
		return a.cwd, a.cwdKnown && len(fields) == 1
	case "mktemp":
		for _, field := range fields[1:] {
			if !strings.HasPrefix(field, "-") && !strings.HasPrefix(strings.Trim(field, `"'`), "/tmp/") {
				return "", false
			}
		}
		return tempRoot, !strings.ContainsAny(script, ";|&\n")
	}
	return "", false
}

func (a *analyzer) resolve(w word) (string, bool) {
	text := w.text
	if w.cut >= 0 {
		index := strings.LastIndex(text[:w.cut], "/")
		if index < 0 && w.dynamic {
			return "", false
		}
		text = text[:index+1]
		if text == "" {
			text = "."
		}
	}
	if !filepath.IsAbs(text) {
		if !a.cwdKnown {
			return "", false
		}
		text = filepath.Join(a.cwd, text)
	}
	return filepath.Clean(text), true
}

func (a *analyzer) write(w word) {
	path, ok := a.resolve(w)
	switch {
	case !ok || Inside(a.root, path):
		a.scope.Unknown = true
	case Inside(path, tempRoot) || Inside(path, "/dev"):
	default:
		a.scope.Paths = append(a.scope.Paths, path)
	}
}

func (a *analyzer) unknown(words []word) {
	if a.cwdKnown && Inside(a.cwd, tempRoot) {
		for _, w := range words[1:] {
			if path, ok := a.resolve(w); !ok || Inside(path, a.root) || Inside(a.root, path) {
				a.scope.Unknown = true
			}
		}
		return
	}
	a.scope.Unknown = true
}

func (a *analyzer) assign(text string, dynamic bool) bool {
	match := assignmentRE.FindStringSubmatch(text)
	if match == nil {
		return false
	}
	if dynamic {
		delete(a.vars, match[1])
	} else {
		a.vars[match[1]] = match[2]
	}
	return true
}

func (a *analyzer) changeDirectory(words []word) {
	args := operands(words[1:])
	if len(args) == 0 {
		a.cwd, a.cwdKnown = a.vars["HOME"], a.vars["HOME"] != ""
		return
	}
	path, ok := a.resolve(args[0])
	a.cwdKnown = ok && args[0].cut < 0 && args[0].text != "-"
	if a.cwdKnown {
		a.cwd = path
	}
}

func Inside(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, string(filepath.Separator))+string(filepath.Separator))
}
