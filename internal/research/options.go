package research

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

const maxOptionsPerFinding = 15

func parseOptions(raw []byte) []string {
	var items []any
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range items {
		name := claimText(item)
		key := strings.Join(optionTokens(name), " ")
		if key == "" || seen[key] || len([]rune(name)) > 80 {
			continue
		}
		seen[key] = true
		out = append(out, name)
		if len(out) == maxOptionsPerFinding {
			break
		}
	}
	return out
}

type optionRank struct {
	name     string
	mentions int
	data     int
}

func (o optionRank) score() int { return o.mentions + 2*o.data }

func (o optionRank) label() string {
	var notes []string
	if o.mentions > 1 {
		notes = append(notes, fmt.Sprintf("mentioned by %d sources", o.mentions))
	}
	if o.data > 0 {
		notes = append(notes, fmt.Sprintf("in %d data point%s", o.data, plural(o.data)))
	}
	if len(notes) == 0 {
		return o.name
	}
	return o.name + " (" + strings.Join(notes, ", ") + ")"
}

// rankOptions lists options that sources mention but that no claim subject or query has covered
// yet. Options that sources attach data to (scores, sizes, rankings) or that many sources name come
// first, so the limited rounds go to the strongest overlooked candidates.
func rankOptions(findings []Finding, queries map[string]struct{}) []optionRank {
	var covered, data [][]string
	for _, f := range findings {
		for _, c := range f.Claims {
			covered = append(covered, optionTokens(c.Subject))
			data = append(data, optionTokens(c.Attribute+" "+c.Value))
		}
	}
	for q := range queries {
		covered = append(covered, optionTokens(q))
	}
	index := map[string]*optionRank{}
	var order []*optionRank
	for _, f := range findings {
		seen := map[string]bool{}
		for _, name := range f.Options {
			tokens := optionTokens(name)
			key := strings.Join(tokens, " ")
			if key == "" || seen[key] || containsName(covered, tokens) {
				continue
			}
			seen[key] = true
			rank, ok := index[key]
			if !ok {
				rank = &optionRank{name: name, data: countName(data, tokens)}
				index[key] = rank
				order = append(order, rank)
			}
			rank.mentions++
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].score() > order[j].score() })
	out := make([]optionRank, len(order))
	for i, rank := range order {
		out[i] = *rank
	}
	return out
}

func uninvestigatedOptions(findings []Finding, queries map[string]struct{}) []string {
	ranks := rankOptions(findings, queries)
	out := make([]string, len(ranks))
	for i, rank := range ranks {
		out[i] = rank.label()
	}
	return out
}

// optionTokens splits a name into lowercase letter and digit runs, so "Qwen3.8-Flash-Next"
// and "qwen 3.8 flash next" compare equal.
func optionTokens(name string) []string {
	var tokens []string
	var cur []rune
	kind := 0
	flush := func() {
		if len(cur) > 0 {
			tokens = append(tokens, string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range strings.ToLower(name) {
		k := 0
		switch {
		case unicode.IsLetter(r):
			k = 1
		case unicode.IsDigit(r):
			k = 2
		}
		if k != kind {
			flush()
			kind = k
		}
		if k != 0 {
			cur = append(cur, r)
		}
	}
	flush()
	return tokens
}

// containsName reports whether the name appears whole inside any text; "GLM-5" does not match
// "GLM-5.1" because a version number follows the match.
func containsName(texts [][]string, name []string) bool {
	if len(name) == 0 {
		return true
	}
	return countName(texts, name) > 0
}

func countName(texts [][]string, name []string) int {
	n := 0
	for _, text := range texts {
		if hasName(text, name) {
			n++
		}
	}
	return n
}

func hasName(text, name []string) bool {
	for start := 0; start+len(name) <= len(text); start++ {
		if !tokensEqual(text[start:start+len(name)], name) {
			continue
		}
		end := start + len(name)
		if end == len(text) || !isNumberToken(text[end]) || !isNumberToken(name[len(name)-1]) {
			return true
		}
	}
	return false
}

func tokensEqual(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isNumberToken(t string) bool {
	return t != "" && unicode.IsDigit([]rune(t)[0])
}

func (e *Engine) evidenceGaps(maxItems int) string {
	gaps := FormatLedgerGaps(BuildLedger(e.findings), maxItems)
	options := uninvestigatedOptions(e.findings, e.queriesUsed)
	if len(options) == 0 {
		return gaps
	}
	var b strings.Builder
	writeList(&b, "Mentioned by sources but not investigated yet (high priority: search these by name, they are often newer or overlooked options)", options, maxItems)
	return strings.TrimSpace(b.String()) + "\n" + gaps
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
