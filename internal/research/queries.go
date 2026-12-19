package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

const (
	maxQueryWords = 14
	maxQueryChars = 160
)

var queryStopwords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true, "what": true, "which": true, "who": true,
	"how": true, "are": true, "is": true, "was": true, "were": true, "from": true, "into": true, "about": true, "should": true,
	"would": true, "could": true, "can": true, "does": true, "do": true, "please": true, "you": true, "your": true, "use": true,
	"il": true, "lo": true, "la": true, "gli": true, "le": true, "un": true, "una": true, "uno": true, "di": true, "da": true,
	"in": true, "con": true, "su": true, "per": true, "tra": true, "fra": true, "che": true, "chi": true, "cosa": true,
	"come": true, "quali": true, "quale": true, "sono": true, "del": true, "della": true, "dei": true, "delle": true,
	"nel": true, "nella": true, "nei": true, "alla": true, "alle": true, "agli": true, "dal": true, "dalla": true,
	"anche": true, "poi": true, "fai": true, "dimmi": true, "indica": true, "usa": true, "cita": true, "non": true, "più": true,
}

func (e *Engine) generateQueries(ctx context.Context, question string, round int) []string {
	num := 3
	options := rankOptions(e.findings, e.queriesUsed)
	if round > 1 {
		num += min(2, len(options))
	}
	instruction := "Target the gaps, in this order: options mentioned by sources but not investigated yet (one option per query, by exact name), sub-questions or perspectives from the plan that the evidence does not cover yet, subjects with little data, single-source claims that need independent confirmation, and disputed values. Prefer primary sources (official documentation, original papers, vendor or author pages) when verifying."
	if round == 1 {
		num = 4
		instruction = "This is the discovery round. Map the landscape generally before going deep: overviews, surveys, catalogs, rankings or benchmarks, recent news and release roundups, comparisons, from different kinds of sources. Use generic terms only: do not put specific product, model, vendor or family names in the queries unless the question names them, because your own knowledge of the field may be outdated. Cover every perspective in the plan."
	}
	plan := e.plan
	if plan == "" {
		plan = "(No plan — search broadly.)"
	}
	evidence := e.evidenceGaps(12)
	if len(e.findings) == 0 {
		evidence = "(No findings yet.)"
	}
	prompt := fmt.Sprintf(queryGenPrompt, question, plan, evidence, e.usedQueryList(), round, num, instruction)
	raw, _, err := e.cfg.LLM.Complete(ctx, prompt, 4096)
	e.noteLLMErr(err)
	var out []string
	for _, q := range parseJSONArray(raw) {
		out = e.addQuery(out, compactQuery(q))
	}
	if len(out) == 0 {
		for _, q := range fallbackQueries(question, e.plan, round) {
			out = e.addQuery(out, q)
		}
	}
	if round > 1 {
		out = e.ensureOptionQueries(out, options, (num+1)/2)
	}
	return out
}

// ensureOptionQueries guarantees that the strongest uninvestigated options get their own searches
// even when the model plans other queries.
func (e *Engine) ensureOptionQueries(out []string, options []optionRank, want int) []string {
	var texts [][]string
	for _, q := range out {
		texts = append(texts, optionTokens(q))
	}
	have := 0
	var missing []optionRank
	for _, o := range options {
		if containsName(texts, optionTokens(o.name)) {
			have++
		} else {
			missing = append(missing, o)
		}
	}
	for _, o := range missing {
		if have >= want {
			break
		}
		before := len(out)
		out = e.addQuery(out, compactQuery(o.name))
		if len(out) > before {
			have++
		}
	}
	return out
}

func (e *Engine) addQuery(out []string, q string) []string {
	if q == "" {
		return out
	}
	key := queryKey(q)
	for used := range e.queriesUsed {
		if querySimilarity(queryKey(used), key) >= 0.75 {
			return out
		}
	}
	e.queriesUsed[q] = struct{}{}
	return append(out, q)
}

// queryKey ignores word order, case and punctuation so reordered repeats of a query are skipped.
func queryKey(q string) string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' })
	slices.Sort(words)
	return strings.Join(slices.Compact(words), " ")
}

// fallbackQueries builds short keyword queries when the model cannot plan searches; it never reuses the raw question.
func fallbackQueries(question, plan string, round int) []string {
	keywords := keywordQuery(question)
	if keywords == "" {
		return nil
	}
	var out []string
	if round == 1 {
		out = append(out, keywords, compactQuery(keywords+" overview"), compactQuery(keywords+" comparison"))
	} else {
		out = append(out, compactQuery(keywords+" latest"))
	}
	for _, sub := range planList(plan, "Sub-questions") {
		if q := keywordQuery(sub); q != "" && len(out) < 5 {
			out = append(out, q)
		}
	}
	return out
}

func keywordQuery(text string) string {
	var words []string
	for _, w := range strings.Fields(text) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#' })
		if w == "" || queryStopwords[strings.ToLower(w)] {
			continue
		}
		if len([]rune(w)) < 3 && !strings.ContainsFunc(w, unicode.IsDigit) && !isUpperWord(w) {
			continue
		}
		words = append(words, w)
		if len(words) == 10 {
			break
		}
	}
	return compactQuery(strings.Join(words, " "))
}

func isUpperWord(w string) bool {
	return strings.ToUpper(w) == w && strings.ToLower(w) != w
}

func compactQuery(q string) string {
	words := strings.Fields(q)
	if len(words) > maxQueryWords {
		words = words[:maxQueryWords]
	}
	q = strings.Join(words, " ")
	for len(q) > maxQueryChars {
		cut := strings.LastIndex(q[:maxQueryChars], " ")
		if cut <= 0 {
			q = q[:maxQueryChars]
			break
		}
		q = q[:cut]
	}
	return strings.TrimSpace(q)
}

func planList(plan, label string) []string {
	for _, line := range strings.Split(plan, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), label+":")
		if !ok {
			continue
		}
		var out []string
		for _, item := range strings.Split(rest, ";") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
		return out
	}
	return nil
}

func querySimilarity(a, b string) float64 {
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	shared := 0
	for _, w := range wa {
		if slices.Contains(wb, w) {
			shared++
		}
	}
	return float64(shared) / float64(len(wa)+len(wb)-shared)
}

func (e *Engine) usedQueryList() string {
	if len(e.queriesUsed) == 0 {
		return "(None yet.)"
	}
	used := make([]string, 0, len(e.queriesUsed))
	for q := range e.queriesUsed {
		used = append(used, q)
	}
	slices.Sort(used)
	return "- " + strings.Join(used, "\n- ")
}
