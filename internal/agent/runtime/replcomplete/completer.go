package replcomplete

import (
	"os"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"

	readline "github.com/chzyer/readline"
)

type ReplCompleteEnv struct {
	Cfg            *config.Root
	ProjHex        string
	ProjRoot       string
	ReplShellFirst bool
	Session        func() *chatstore.Session
}

type replCompleter struct {
	env ReplCompleteEnv
}

func ReplCompletionDisabled() bool {
	return os.Getenv("SOLOMON_NO_COMPLETE") != ""
}

func NewReplCompleter(env ReplCompleteEnv) readline.AutoCompleter {
	if ReplCompletionDisabled() {
		return nil
	}
	return &replCompleter{env: env}
}

func ReplCompleteDo(env ReplCompleteEnv, line []rune, pos int) ([][]rune, int) {
	c := &replCompleter{env: env}
	return c.Do(line, pos)
}

func (c *replCompleter) Do(line []rune, pos int) ([][]rune, int) {
	if pos < 0 {
		pos = 0
	}
	if pos > len(line) {
		pos = len(line)
	}
	head := line[:pos]
	trimLeft := 0
	for trimLeft < len(head) && (head[trimLeft] == ' ' || head[trimLeft] == '\t') {
		trimLeft++
	}
	if trimLeft >= len(head) {
		return nil, 0
	}
	if ctx, ok := SlashContextAt(line, pos); ok {
		return c.completeSlashCtx(ctx, line, pos)
	}
	if suf, off, ok := c.completeAtMention(head, pos); ok {
		return suf, off
	}
	if suf, off, ok := c.completeShellLine(head, pos, trimLeft); ok {
		return suf, off
	}
	return nil, 0
}

func (c *replCompleter) completeSlashCtx(ctx SlashContext, line []rune, pos int) ([][]rune, int) {
	if ctx.ArgStart < 0 {
		rest := string(line[ctx.CmdStart:pos])
		prefix := strings.ToLower(rest)
		return completeCandidates(line, pos, ctx.CmdStart, prefix, c.slashCommandNames())
	}
	if ctx.Cmd == "reasoning" {
		start, candidates := reasoningCompletionArgs(line, ctx.ArgStart, pos)
		return completeCandidates(line, pos, start, strings.ToLower(string(line[start:pos])), candidates)
	}
	argPrefix := strings.ToLower(string(line[ctx.ArgStart:pos]))
	return c.completeArg(ctx.Cmd, line, pos, ctx.ArgStart, argPrefix)
}

func (c *replCompleter) slashCommandNames() []string {
	return SlashCommandNames(c.env)
}

func (c *replCompleter) completeArg(cmd string, line []rune, pos, argStart int, argPrefix string) ([][]rune, int) {
	candidates := slashStaticArgCandidates(cmd)
	if candidates == nil {
		switch cmd {
		case "resume":
			candidates = c.resumeCandidates()
		case "goto":
			candidates = c.gotoCandidates()
		case "rewind":
			candidates = c.rewindCandidates()
		default:
			return nil, 0
		}
	}
	return completeCandidates(line, pos, argStart, argPrefix, candidates)
}

func (c *replCompleter) resumeCandidates() []string {
	out := []string{"last"}
	if c.env.ProjHex == "" {
		return out
	}
	list, err := chatstore.ListRecent(c.env.ProjHex, 10)
	if err != nil {
		return out
	}
	seen := map[string]struct{}{"last": {}}
	for _, s := range list {
		if s == nil {
			continue
		}
		if s.ID != "" {
			if _, ok := seen[s.ID]; !ok {
				seen[s.ID] = struct{}{}
				out = append(out, s.ID)
			}
		}
		if t := strings.TrimSpace(s.Title); t != "" {
			if _, ok := seen[t]; !ok {
				seen[t] = struct{}{}
				out = append(out, t)
			}
		}
	}
	return out
}

func (c *replCompleter) gotoCandidates() []string {
	sess := c.env.Session()
	if sess == nil {
		return nil
	}
	add, out := checkpointTagCollector(func(int) bool { return true })
	addMessageCheckpoints(add, sess.Messages)
	for _, seg := range sess.Branches {
		for _, m := range seg.Messages {
			addMessageCheckpoints(add, []chatstore.Message{m})
			for _, tc := range m.ToolCalls {
				if tc.CpSeqSet {
					add(tc.CheckpointSeq, tc.CheckpointBranchKey)
				}
			}
		}
	}
	for i := 0; i <= sess.CheckpointLast; i++ {
		add(i, "")
		add(i, sess.CheckpointBranchSuffix)
	}
	return *out
}

func (c *replCompleter) rewindCandidates() []string {
	sess := c.env.Session()
	if sess == nil || sess.CheckpointLast < 0 {
		return nil
	}
	add, out := checkpointTagCollector(func(seq int) bool { return seq < sess.CheckpointLast })
	addMessageCheckpoints(add, sess.Messages)
	return *out
}

func addMessageCheckpoints(add func(int, string), msgs []chatstore.Message) {
	for _, m := range msgs {
		if m.CpSeqSet || m.CheckpointSeq >= 0 {
			add(m.CheckpointSeq, m.CheckpointBranchKey)
		}
	}
}

func checkpointTagCollector(keep func(int) bool) (func(int, string), *[]string) {
	seen := make(map[string]struct{})
	var out []string
	push := func(tag string) {
		if _, ok := seen[tag]; !ok {
			seen[tag] = struct{}{}
			out = append(out, tag)
		}
	}
	return func(seq int, suffix string) {
		tag := strings.Trim(checkpoint.FormatCheckpointTag(seq, suffix), "[]")
		if !keep(seq) || tag == "" {
			return
		}
		if _, ok := seen[tag]; ok {
			return
		}
		push(tag)
		push(strconv.Itoa(seq))
	}, &out
}

func completeCandidates(line []rune, pos, startIdx int, prefix string, candidates []string) ([][]rune, int) {
	if startIdx > pos {
		return nil, 0
	}
	prefix = strings.ToLower(prefix)
	var suffixes [][]rune
	for _, cand := range candidates {
		cl := strings.ToLower(cand)
		if !strings.HasPrefix(cl, prefix) {
			continue
		}
		suffixes = append(suffixes, []rune(cand[len(prefix):]))
	}
	if len(suffixes) == 0 {
		return nil, 0
	}
	return suffixes, completeWordOffset(pos, startIdx)
}

func completeWordOffset(pos, wordStart int) int {
	if wordStart > pos {
		return 0
	}
	return pos - wordStart
}
