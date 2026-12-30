package tools

import (
	"bytes"
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const formatMemoryTTL = 30 * time.Second
const maxFormatSource = 4 << 20

type formatScope struct{ chat, root string }

var formatMemory = struct {
	sync.Mutex
	entries map[formatScope]time.Time
}{entries: make(map[formatScope]time.Time)}

func (s formatScope) unavailable(now time.Time, remember bool) bool {
	if s.chat == "" {
		return false
	}
	formatMemory.Lock()
	defer formatMemory.Unlock()
	for key, until := range formatMemory.entries {
		if !now.Before(until) {
			delete(formatMemory.entries, key)
		}
	}
	if remember && len(formatMemory.entries) < 1024 {
		formatMemory.entries[s] = now.Add(formatMemoryTTL)
	}
	_, found := formatMemory.entries[s]
	return found
}

func (q *languageQuery) runSourceAction(ctx context.Context, id, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if q.args.mutates() {
		if _, err := checkedMutationPath(q.env, path); err != nil {
			return err
		}
	}
	fallback := q.args.Action == "format" && id == "go" && filepath.Ext(path) == ".go" && q.args.Line == 0 && q.args.Column == 0 && q.args.EndLine == 0 && q.args.EndColumn == 0 && q.args.Symbol == ""
	scope := formatScope{q.env.ChatID, q.root}
	if fallback && scope.unavailable(time.Now(), false) {
		return q.recoverGoFormat(ctx, path)
	}
	response, err := q.ask(ctx, id, path)
	if err == nil {
		return q.apply(ctx, response.Operations)
	}
	if fallback && !q.denied && ctx.Err() == nil && response.ErrorCode == broker.ServerUnavailable {
		scope.unavailable(time.Now(), true)
		return q.recoverGoFormat(ctx, path)
	}
	return q.unanswered(ctx, path, id, response, err)
}

func (q *languageQuery) recoverGoFormat(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFormatSource {
		return fmt.Errorf("built-in Go formatter requires a regular file of at most %d bytes", maxFormatSource)
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	before, err := io.ReadAll(io.LimitReader(file, maxFormatSource+1))
	if err != nil {
		return err
	}
	if len(before) > maxFormatSource {
		return fmt.Errorf("Go source exceeds %d bytes", maxFormatSource)
	}
	after, err := format.Source(before)
	if err != nil {
		return fmt.Errorf("built-in Go formatter: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	q.notes = append(q.notes, "The Go language server is unavailable; used the built-in Go formatter on the saved file.")
	if bytes.Equal(before, after) {
		return nil
	}
	q.items = append(q.items, session.Item{Path: path, Kind: "edit", NewText: string(after)})
	return q.apply(ctx, []session.Operation{{Kind: "edit", Path: path, Before: string(before), After: string(after)}})
}
