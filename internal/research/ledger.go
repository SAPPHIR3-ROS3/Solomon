package research

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	ClaimVerified = "verified"
	ClaimSingle   = "single-source"
	ClaimDisputed = "disputed"
)

type Claim struct {
	Subject   string `json:"subject"`
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
}

type LedgerValue struct {
	Value   string
	Sources []string
	Primary bool
	groups  map[string]bool
}

type LedgerEntry struct {
	Subject   string
	Attribute string
	Status    string
	Values    []LedgerValue
}

var (
	thousandsRe = regexp.MustCompile(`(\d)[,. ](\d{3})\b`)
	normSpaceRe = regexp.MustCompile(`[^\p{L}\p{N}.%+/-]+`)
)

var (
	leadingQuantityRe = regexp.MustCompile(`^~?\s*(\d+(?:\.\d+)?)\s*(k|m|b|t|thousand|million|billion|trillion|gib|gb|mib|mb|tib|tb|%)?\b`)
	unitAliases       = map[string]string{"thousand": "k", "million": "m", "billion": "b", "trillion": "t"}
)

// claimValueKey compares values by their leading quantity when they start with one,
// so "104B" and "104 billion" or "2.8T (MoE)" and "2.8T" are the same value.
func claimValueKey(value string) string {
	norm := normalizeClaimText(value)
	m := leadingQuantityRe.FindStringSubmatch(norm)
	if m == nil {
		return norm
	}
	unit := m[2]
	if alias, ok := unitAliases[unit]; ok {
		unit = alias
	}
	return "#" + m[1] + unit
}

func normalizeClaimText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for thousandsRe.MatchString(s) {
		s = thousandsRe.ReplaceAllString(s, "$1$2")
	}
	return strings.TrimSpace(normSpaceRe.ReplaceAllString(s, " "))
}

// BuildLedger groups the claims of all findings and marks each fact verified when a primary
// source states it or two independent source groups agree, disputed when sources disagree.
func BuildLedger(findings []Finding) []LedgerEntry {
	index := map[string]*LedgerEntry{}
	var order []string
	for _, f := range findings {
		group := sourceGroup(f.URL)
		for _, c := range f.Claims {
			subject, attribute, value := strings.TrimSpace(c.Subject), strings.TrimSpace(c.Attribute), strings.TrimSpace(c.Value)
			if subject == "" || attribute == "" || value == "" {
				continue
			}
			key := normalizeClaimText(subject) + "|" + normalizeClaimText(attribute)
			entry, ok := index[key]
			if !ok {
				entry = &LedgerEntry{Subject: subject, Attribute: attribute}
				index[key] = entry
				order = append(order, key)
			}
			entry.add(value, f.URL, group, f.Primary)
		}
	}
	out := make([]LedgerEntry, 0, len(order))
	for _, key := range order {
		entry := index[key]
		entry.Status = entry.status()
		out = append(out, *entry)
	}
	return out
}

func (e *LedgerEntry) add(value, source, group string, primary bool) {
	norm := claimValueKey(value)
	for i := range e.Values {
		if claimValueKey(e.Values[i].Value) == norm {
			v := &e.Values[i]
			if !v.groups[group] {
				v.groups[group] = true
				v.Sources = append(v.Sources, source)
			}
			v.Primary = v.Primary || primary
			return
		}
	}
	e.Values = append(e.Values, LedgerValue{Value: value, Sources: []string{source}, Primary: primary, groups: map[string]bool{group: true}})
}

func (e *LedgerEntry) status() string {
	if len(e.Values) > 1 {
		return ClaimDisputed
	}
	if len(e.Values) == 1 && (e.Values[0].Primary || len(e.Values[0].groups) >= 2) {
		return ClaimVerified
	}
	return ClaimSingle
}

// FormatLedger renders the ledger grouped by subject, largest subjects first, within maxChars.
func FormatLedger(entries []LedgerEntry, maxChars int) string {
	if len(entries) == 0 {
		return "(No structured claims yet.)"
	}
	bySubject := map[string][]LedgerEntry{}
	names := map[string]string{}
	var subjects []string
	for _, entry := range entries {
		key := normalizeClaimText(entry.Subject)
		if _, ok := bySubject[key]; !ok {
			subjects = append(subjects, key)
			names[key] = entry.Subject
		}
		bySubject[key] = append(bySubject[key], entry)
	}
	sort.SliceStable(subjects, func(i, j int) bool { return len(bySubject[subjects[i]]) > len(bySubject[subjects[j]]) })
	var b strings.Builder
	for _, key := range subjects {
		section := "### " + names[key] + "\n"
		for _, entry := range bySubject[key] {
			section += "- " + entry.Attribute + ": " + formatLedgerValues(entry) + "\n"
		}
		if maxChars > 0 && b.Len()+len(section) > maxChars {
			b.WriteString(fmt.Sprintf("\n(%d more subjects omitted for length.)\n", len(subjects)-countSections(b.String())))
			break
		}
		b.WriteString(section)
	}
	return strings.TrimSpace(b.String())
}

func formatLedgerValues(entry LedgerEntry) string {
	parts := make([]string, 0, len(entry.Values))
	for _, v := range entry.Values {
		label := ClaimSingle
		if v.Primary {
			label = "primary"
		} else if len(v.Sources) >= 2 {
			label = fmt.Sprintf("%d independent sources", len(v.Sources))
		}
		parts = append(parts, fmt.Sprintf("%s [%s] (%s)", v.Value, label, strings.Join(v.Sources, "; ")))
	}
	text := strings.Join(parts, " | ")
	if entry.Status == ClaimDisputed {
		text += " — DISPUTED"
	}
	return text
}

func countSections(text string) int {
	return strings.Count(text, "### ")
}

// FormatLedgerGaps lists what still needs work: disputed facts, single-source facts and thinly covered subjects.
func FormatLedgerGaps(entries []LedgerEntry, maxItems int) string {
	var disputed, single []string
	attrs := map[string]int{}
	names := map[string]string{}
	for _, entry := range entries {
		key := normalizeClaimText(entry.Subject)
		attrs[key]++
		names[key] = entry.Subject
		line := entry.Subject + " — " + entry.Attribute
		switch entry.Status {
		case ClaimDisputed:
			disputed = append(disputed, line)
		case ClaimSingle:
			single = append(single, line)
		}
	}
	var thin, covered []string
	for key, n := range attrs {
		switch {
		case n <= 2:
			thin = append(thin, names[key])
		case n >= 6:
			covered = append(covered, names[key])
		}
	}
	sort.Strings(thin)
	sort.Strings(covered)
	var b strings.Builder
	writeList(&b, "Disputed (verify with primary sources)", disputed, maxItems)
	writeList(&b, "Single-source (need independent confirmation)", single, maxItems)
	writeList(&b, "Thinly covered subjects", thin, maxItems)
	writeList(&b, "Well-covered subjects (search other subjects instead, unless verifying a disputed fact)", covered, maxItems)
	if b.Len() == 0 {
		return "(No gaps detected in the structured claims.)"
	}
	return strings.TrimSpace(b.String())
}

func writeList(b *strings.Builder, title string, items []string, maxItems int) {
	if len(items) == 0 {
		return
	}
	if maxItems > 0 && len(items) > maxItems {
		items = append(items[:maxItems:maxItems], fmt.Sprintf("… %d more", len(items)-maxItems))
	}
	b.WriteString(title + ":\n- " + strings.Join(items, "\n- ") + "\n")
}
