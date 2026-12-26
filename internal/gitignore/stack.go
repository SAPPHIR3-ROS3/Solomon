package gitignore

import (
	"path/filepath"
	"strings"
)

type layer struct {
	base string
	m    *gitIgnore
}

type Stack struct {
	root   string
	layers []layer
}

func NewStack(root string) *Stack {
	s := &Stack{root: filepath.Clean(root)}
	s.PushDir(s.root)
	return s
}

func (s *Stack) PushDir(absDir string) {
	absDir = filepath.Clean(absDir)
	gi := filepath.Join(absDir, ".gitignore")
	m, _ := loadMatcher(gi, absDir)
	s.layers = append(s.layers, layer{base: absDir, m: m})
}

func (s *Stack) PopDir() {
	if len(s.layers) <= 1 {
		return
	}
	s.layers = s.layers[:len(s.layers)-1]
}

func (s *Stack) Ignored(absPath string, isDir bool) bool {
	absPath = filepath.Clean(absPath)
	for i := len(s.layers) - 1; i >= 0; i-- {
		l := s.layers[i]
		if l.m == nil || !underBase(absPath, l.base) {
			continue
		}
		if ignored, matched := l.m.decision(absPath, isDir); matched {
			return ignored
		}
	}
	return false
}

func underBase(path, base string) bool {
	if path == base {
		return true
	}
	prefix := strings.TrimSuffix(base, string(filepath.Separator)) + string(filepath.Separator)
	return strings.HasPrefix(path, prefix)
}
