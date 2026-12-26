package tools

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/pathglob"
)

func execFindText(ctx context.Context, env *Env, root string, a *findArgs) (any, error) {
	cctx, cancel := findRunContext(ctx, a)
	defer cancel()

	pat := a.Pattern
	if a.CaseInsensitive && !strings.HasPrefix(pat, "(?i)") {
		pat = "(?i)" + pat
	}
	if a.Multiline && !strings.HasPrefix(pat, "(?s)") {
		pat = "(?s)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, fmt.Errorf("find: invalid pattern: %w", err)
	}
	mode := strings.TrimSpace(a.OutputMode)
	if mode != "files_with_matches" && mode != "count" {
		mode = "content"
	}
	var filterGlob string
	if strings.TrimSpace(a.PathGlob) != "" {
		filterGlob = pathglob.NormalizePattern(a.PathGlob)
	}
	head := 0
	if a.HeadLimit != nil {
		head = *a.HeadLimit
	}
	candidates, err := parallelFileWalk(cctx, fileWalkOpts{
		Root:             root,
		RespectGitignore: true,
		SkipHidden:       true,
		SkipBinary:       true,
	})
	if err != nil {
		return nil, err
	}
	ctxBefore, ctxAfter := 0, 0
	if a.Context != nil && *a.Context > 0 {
		ctxBefore, ctxAfter = *a.Context, *a.Context
	}
	if a.ContextBefore != nil {
		ctxBefore = *a.ContextBefore
	}
	if a.ContextAfter != nil {
		ctxAfter = *a.ContextAfter
	}
	scan := &textScan{re: re, mode: mode, multiline: a.Multiline, before: ctxBefore, after: ctxAfter, limit: newHeadLimiter(head), counts: map[string]int{}, files: map[string]struct{}{}}
	forEachCandidate(cctx, candidates, func(c fileCandidate) bool {
		if filterGlob != "" {
			if okG, err := pathglob.Match(c.RelPath, filterGlob); err != nil || !okG {
				return true
			}
		}
		if env.ActivateInstructionsFromAbsPath != nil {
			env.ActivateInstructionsFromAbsPath(c.AbsPath)
		}
		scan.file(cctx, c)
		return true
	})
	if cctx.Err() != nil && len(scan.lines) == 0 && len(scan.counts) == 0 {
		return nil, cctx.Err()
	}
	switch mode {
	case "files_with_matches":
		matches := make([]string, 0, len(scan.files))
		for p := range scan.files {
			matches = append(matches, p)
		}
		sort.Strings(matches)
		return map[string]any{
			"files":      false,
			"outputMode": mode,
			"pattern":    a.Pattern,
			"path":       relPathOrDot(env.ProjRoot, root),
			"matches":    matches,
			"count":      len(matches),
		}, nil
	case "count":
		var b strings.Builder
		keys := make([]string, 0, len(scan.counts))
		for p := range scan.counts {
			keys = append(keys, p)
		}
		sort.Strings(keys)
		for _, p := range keys {
			fmt.Fprintf(&b, "%s:%d\n", p, scan.counts[p])
		}
		return map[string]any{
			"files":      false,
			"outputMode": mode,
			"pattern":    a.Pattern,
			"path":       relPathOrDot(env.ProjRoot, root),
			"output":     strings.TrimSuffix(b.String(), "\n"),
			"exit":       0,
		}, nil
	default:
		return map[string]any{
			"files":      false,
			"outputMode": "content",
			"pattern":    a.Pattern,
			"path":       relPathOrDot(env.ProjRoot, root),
			"output":     scan.output(),
			"exit":       0,
		}, nil
	}
}
