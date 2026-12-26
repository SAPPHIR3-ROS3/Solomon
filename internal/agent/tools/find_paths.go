package tools

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/pathglob"
)

const maxFindPathResults = 2000

type pathHit struct {
	rel   string
	mtime int64
}

func execFindPaths(ctx context.Context, env *Env, root string, a *findArgs) (any, error) {
	cctx, cancel := findRunContext(ctx, a)
	defer cancel()

	pattern := pathglob.NormalizePattern(a.Pattern)
	head := maxFindPathResults
	if a.HeadLimit != nil && *a.HeadLimit > 0 && *a.HeadLimit < head {
		head = *a.HeadLimit
	}
	candidates, err := parallelFileWalk(cctx, fileWalkOpts{
		Root:             root,
		RespectGitignore: true,
		IgnoreRoot:       env.ProjRoot,
		SkipBinary:       false,
	})
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	hits := make([]pathHit, 0, 64)
	lim := newHeadLimiter(head)
	forEachCandidate(cctx, candidates, func(c fileCandidate) bool {
		if okMatch, err := pathglob.Match(c.RelPath, pattern); err != nil || !okMatch {
			return true
		}
		if !lim.allow() {
			return false
		}
		if st, err := os.Stat(c.AbsPath); err == nil {
			mu.Lock()
			hits = append(hits, pathHit{rel: c.RelPath, mtime: st.ModTime().UnixNano()})
			mu.Unlock()
		}
		return true
	})
	if cctx.Err() != nil && len(hits) == 0 {
		return nil, cctx.Err()
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].mtime > hits[j].mtime })
	matches := make([]string, len(hits))
	for i, h := range hits {
		matches[i] = h.rel
	}
	return map[string]any{
		"files":   true,
		"pattern": pattern,
		"path":    relPathOrDot(env.ProjRoot, root),
		"matches": matches,
		"count":   len(matches),
	}, nil
}

func relPathOrDot(projRoot, abs string) string {
	rel, err := filepath.Rel(projRoot, abs)
	if err != nil {
		return "."
	}
	if rel == "" || rel == "." {
		return "."
	}
	return filepath.ToSlash(rel)
}
