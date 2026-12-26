package gitignore

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Matcher interface {
	Match(path string, isDir bool) bool
}

type gitIgnore struct {
	ignorePatterns scanStrategy
	acceptPatterns scanStrategy
	path           string
}

func NewFromFile(gitignore string, base ...string) (Matcher, error) {
	return NewGitIgnore(gitignore, base...)
}

func NewGitIgnore(gitignore string, base ...string) (Matcher, error) {
	matcher, err := loadMatcher(gitignore, base...)
	if err != nil {
		return nil, err
	}
	return matcher, nil
}

func loadMatcher(gitignore string, base ...string) (*gitIgnore, error) {
	var path string
	if len(base) > 0 {
		path = base[0]
	} else {
		path = filepath.Dir(gitignore)
	}
	file, err := os.Open(gitignore)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readMatcher(path, file), nil
}

func NewGitIgnoreFromReader(path string, r io.Reader) Matcher {
	return readMatcher(path, r)
}

func readMatcher(path string, r io.Reader) *gitIgnore {
	g := &gitIgnore{
		ignorePatterns: newIndexScanPatterns(),
		acceptPatterns: newIndexScanPatterns(),
		path:           path,
	}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.Trim(scanner.Text(), " ")
		if len(line) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, `\#`) {
			line = strings.TrimPrefix(line, `\`)
		}
		if strings.HasPrefix(line, "!") {
			g.acceptPatterns.add(strings.TrimPrefix(line, "!"))
		} else {
			g.ignorePatterns.add(line)
		}
	}
	return g
}

func (g gitIgnore) Match(path string, isDir bool) bool {
	ignored, _ := g.decision(path, isDir)
	return ignored
}

func (g gitIgnore) decision(path string, isDir bool) (ignored, matched bool) {
	relativePath, err := filepath.Rel(g.path, path)
	if err != nil {
		return false, false
	}
	relativePath = filepath.ToSlash(relativePath)
	if relativePath == "." || relativePath == "" {
		return false, false
	}
	if g.acceptPatterns.match(relativePath, isDir) {
		return false, true
	}
	ignored = g.ignorePatterns.match(relativePath, isDir)
	return ignored, ignored
}
