package research

import "context"

type Source struct {
	ID    string
	Title string
	Text  string
}

type SourceLoader func(context.Context, string, int, func(Source) bool)

func (e *Engine) collectSources(ctx context.Context, question string) []Finding {
	if e.cfg.Sources == nil || ctx.Err() != nil {
		return nil
	}
	seen := make(map[string]bool)
	for _, finding := range e.findings {
		seen[finding.URL] = true
	}
	var findings []Finding
	e.cfg.Sources(ctx, question, e.maxContentChars, func(source Source) bool {
		if ctx.Err() != nil || e.cancelled() {
			return false
		}
		if !seen[source.ID] {
			if finding, status := e.extractFinding(ctx, question, source.ID, source.Title, source.Text); status == URLAttemptOK {
				findings = append(findings, finding)
				seen[source.ID] = true
			}
		}
		return true
	})
	return findings
}
