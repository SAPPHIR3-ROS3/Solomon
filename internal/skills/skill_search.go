package skills

import (
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/bm25"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

func trySkillSearchPhase(docTexts []string, qterms []string, minNorm float64) (int, float64, bool) {
	corp := bm25.New(docTexts)
	ranked := corp.Ranked(qterms)
	if len(ranked) == 0 {
		return 0, 0, false
	}
	normalized := bm25.Normalize(ranked[0].Score, corp.Ceiling(qterms))
	return ranked[0].Index, normalized, normalized > 0 && normalized >= minNorm
}

func skillSearchFullFileText(e *SkillEntry) string {
	p := strings.TrimSpace(e.SkillMdPath)
	if p == "" {
		return skillSearchDescriptionOnly(e)
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return skillSearchDescriptionOnly(e)
	}
	return string(b)
}

func skillSearchDescriptionOnly(e *SkillEntry) string {
	d := DescriptionFromFrontMatter(e.FrontMatter)
	if strings.TrimSpace(d) != "" {
		return d
	}
	return strings.TrimSpace(e.Name)
}

type SkillSearchHit struct {
	Name        string  `json:"name"`
	Slash       string  `json:"slash"`
	Description string  `json:"description"`
	Score       float64 `json:"score"`
}

func SearchBestInstalledSkill(query string, projHex, projRoot string, minNormalized float64) (*SkillSearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("searchSkill: empty query")
	}
	qterms := bm25.Tokenize(q)
	if len(qterms) == 0 {
		return nil, fmt.Errorf("searchSkill: query has no searchable terms")
	}
	regPath, err := paths.SkillsRegistryPath()
	if err != nil {
		return nil, err
	}
	reg, err := LoadRegistry(regPath)
	if err != nil {
		return nil, err
	}
	refs := OrderedSkillRefs(reg, projHex, projRoot)
	binds := AssignSkillSlashCommands(refs)
	if len(binds) == 0 {
		return nil, fmt.Errorf("no skills installed")
	}
	textsDesc := make([]string, len(binds))
	for i := range binds {
		textsDesc[i] = skillSearchDescriptionOnly(&binds[i].Entry)
	}
	idx, norm, ok := trySkillSearchPhase(textsDesc, qterms, minNormalized)
	if !ok {
		textsFull := make([]string, len(binds))
		for i := range binds {
			textsFull[i] = skillSearchFullFileText(&binds[i].Entry)
		}
		idx, norm, ok = trySkillSearchPhase(textsFull, qterms, minNormalized)
	}
	if !ok {
		if minNormalized > 0 {
			return nil, fmt.Errorf("searchSkill: no skill reaches minimum normalized score %.4f for query %q", minNormalized, q)
		}
		return nil, fmt.Errorf("searchSkill: no matching skill for query %q", q)
	}
	b := binds[idx]
	desc := DescriptionFromFrontMatter(b.Entry.FrontMatter)
	return &SkillSearchHit{
		Name:        strings.TrimSpace(b.Entry.Name),
		Slash:       b.Slash,
		Description: desc,
		Score:       norm,
	}, nil
}

func ResolveSkillForLoad(raw string, projHex, projRoot string) (*SkillEntry, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", fmt.Errorf("empty skill name")
	}
	binds, err := loadSkillBindings(projHex, projRoot)
	if err != nil {
		return nil, "", err
	}
	return resolveSkillFromBindings(binds, raw)
}

func loadSkillBindings(projHex, projRoot string) ([]SkillSlashBinding, error) {
	regPath, err := paths.SkillsRegistryPath()
	if err != nil {
		return nil, err
	}
	reg, err := LoadRegistry(regPath)
	if err != nil {
		return nil, err
	}
	refs := OrderedSkillRefs(reg, projHex, projRoot)
	return AssignSkillSlashCommands(refs), nil
}

func resolveSkillFromBindings(binds []SkillSlashBinding, raw string) (*SkillEntry, string, error) {
	slashKey := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "/"))
	for i := range binds {
		if binds[i].Slash == slashKey {
			e := binds[i].Entry
			return &e, binds[i].Slash, nil
		}
	}
	for i := range binds {
		if nameMatches(binds[i].Entry.Name, raw) {
			e := binds[i].Entry
			return &e, binds[i].Slash, nil
		}
	}
	return nil, "", fmt.Errorf("skill not found: %q", raw)
}

func ResolveForcedSkillCommand(raw, projHex, projRoot string) (*SkillEntry, string, string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "/skill:") {
		return nil, "", "", fmt.Errorf("invalid forced skill command")
	}
	rest := strings.TrimSpace(raw[len("/skill:"):])
	if rest == "" {
		return nil, "", "", fmt.Errorf("empty skill name")
	}
	binds, err := loadSkillBindings(projHex, projRoot)
	if err != nil {
		return nil, "", "", err
	}
	if e, slash, err := resolveSkillFromBindings(binds, rest); err == nil {
		return e, slash, "", nil
	}
	bestIdx := -1
	bestLen := -1
	bestRemainder := ""
	restLower := strings.ToLower(rest)
	for i := range binds {
		name := strings.TrimSpace(binds[i].Entry.Name)
		if name == "" {
			continue
		}
		nameLower := strings.ToLower(name)
		if !strings.HasPrefix(restLower, nameLower) {
			continue
		}
		if len(restLower) > len(nameLower) {
			r, _ := utf8.DecodeRuneInString(rest[len(name):])
			if !unicode.IsSpace(r) {
				continue
			}
		}
		remainder := strings.TrimSpace(rest[len(name):])
		if len(name) > bestLen {
			bestIdx = i
			bestLen = len(name)
			bestRemainder = remainder
		}
	}
	if bestIdx >= 0 {
		e := binds[bestIdx].Entry
		return &e, binds[bestIdx].Slash, bestRemainder, nil
	}
	return nil, "", "", fmt.Errorf("skill not found: %q (try /skills)", rest)
}
