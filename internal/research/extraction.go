package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func (e *Engine) fetchAndExtract(ctx context.Context, question, pageURL, title string, canRetry bool) (Finding, int, bool) {
	if !e.politeFetch(ctx, pageURL) {
		e.recordURLAttempt(pageURL, URLAttemptRobotsBlocked, "disallowed by robots.txt")
		return Finding{}, 0, false
	}
	page, err := fetchPage(ctx, e.cfg.Cfg, pageURL, e.cfg.Fetch)
	attempts := 1
	if err != nil {
		e.recordURLAttempt(pageURL, URLAttemptFetchFailed, err.Error())
		delay, retryable := webfetch.FetchRetryDelay(err)
		if !canRetry || !retryable || e.cancelled() || ctx.Err() != nil {
			return Finding{}, attempts, retryable
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			return Finding{}, attempts, retryable
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return Finding{}, attempts, retryable
		case <-timer.C:
		}
		if e.cancelled() || ctx.Err() != nil {
			return Finding{}, attempts, retryable
		}
		attempts++
		page, err = fetchPage(ctx, e.cfg.Cfg, pageURL, e.cfg.Fetch)
		if err != nil {
			e.recordURLAttempt(pageURL, URLAttemptFetchFailed, err.Error())
			_, retryable = webfetch.FetchRetryDelay(err)
			return Finding{}, attempts, retryable
		}
	}
	if title == "" {
		title = page.Title
	}
	finding, status := e.extractFinding(ctx, question, pageURL, title, page.Markdown)
	return finding, attempts, status == URLAttemptLLMFailed || status == URLAttemptParseFailed
}

func (e *Engine) extractFinding(ctx context.Context, question, pageURL, title, body string) (Finding, string) {
	if strings.TrimSpace(body) == "" {
		e.recordURLAttempt(pageURL, URLEmptyContent, "empty markdown after fetch")
		return Finding{}, URLEmptyContent
	}
	content := truncateContent(body, e.maxContentChars)
	prompt := fmt.Sprintf(extractorPrompt, question, pageURL, content)
	raw, _, err := e.cfg.LLM.Complete(ctx, prompt, 4096)
	e.noteLLMErr(err)
	if err != nil {
		e.recordURLAttempt(pageURL, URLAttemptLLMFailed, err.Error())
		return Finding{}, URLAttemptLLMFailed
	}
	return e.interpretExtraction(ctx, raw, pageURL, title)
}

func (e *Engine) interpretExtraction(ctx context.Context, raw, pageURL, title string) (Finding, string) {
	raw = extractionAnswer(raw)
	extracted, parsed := parseEvidence(raw)
	if !parsed && !isLowQuality(raw) && ctx.Err() == nil {
		repaired, _, err := e.cfg.LLM.Complete(ctx, fmt.Sprintf(extractionRepairPrompt, truncateContent(raw, 4000)), 4096)
		e.noteLLMErr(err)
		if err != nil {
			e.recordURLAttempt(pageURL, URLAttemptLLMFailed, err.Error())
			return Finding{}, URLAttemptLLMFailed
		}
		extracted, parsed = parseEvidence(extractionAnswer(repaired))
	}
	if !parsed && (strings.TrimSpace(raw) == "" || !isLowQuality(raw)) {
		e.recordURLAttempt(pageURL, URLAttemptParseFailed, "missing or invalid evidence JSON")
		return Finding{}, URLAttemptParseFailed
	}

	summary := extracted.Summary
	evidence := extracted.Evidence
	if (extracted.Relevant != nil && !*extracted.Relevant) || (isLowQuality(summary) && isLowQuality(evidence)) {
		e.recordURLAttempt(pageURL, URLAttemptLowQuality, "no relevant evidence")
		return Finding{}, URLAttemptLowQuality
	}
	if isLowQuality(summary) {
		summary = truncateContent(evidence, 500)
	}
	if isLowQuality(evidence) {
		evidence = ""
	}
	e.recordURLAttempt(pageURL, URLAttemptOK, "")
	return Finding{URL: pageURL, Title: title, Summary: summary, Evidence: evidence, Rational: extracted.Rational, Primary: extracted.Primary, Claims: extracted.Claims, Options: extracted.Options}, URLAttemptOK
}

type extractionEvidence struct {
	Relevant *bool
	Summary  string
	Evidence string
	Rational string
	Primary  bool
	Claims   []Claim
	Options  []string
}

func extractionAnswer(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "<think>") {
		_, after, _ := strings.Cut(raw, "</think>")
		return strings.TrimSpace(after)
	}
	return raw
}

func parseEvidence(raw string) (extractionEvidence, bool) {
	for offset, r := range raw {
		if r != '{' {
			continue
		}
		var fields struct {
			Relevant   *bool           `json:"relevant"`
			Summary    json.RawMessage `json:"summary"`
			Evidence   json.RawMessage `json:"evidence"`
			Rational   json.RawMessage `json:"rational"`
			SourceType string          `json:"source_type"`
			Claims     json.RawMessage `json:"claims"`
			Options    json.RawMessage `json:"options"`
		}
		if json.NewDecoder(strings.NewReader(raw[offset:])).Decode(&fields) != nil {
			continue
		}
		if fields.Relevant == nil && fields.Summary == nil && fields.Evidence == nil {
			continue
		}
		return extractionEvidence{
			Relevant: fields.Relevant,
			Summary:  evidenceText(fields.Summary, " "),
			Evidence: evidenceText(fields.Evidence, "\n"),
			Rational: evidenceText(fields.Rational, " "),
			Primary:  strings.EqualFold(strings.TrimSpace(fields.SourceType), "primary"),
			Claims:   parseClaims(fields.Claims),
			Options:  parseOptions(fields.Options),
		}, true
	}
	return extractionEvidence{}, false
}

func evidenceText(raw json.RawMessage, separator string) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var items []string
	if json.Unmarshal(raw, &items) == nil {
		return strings.TrimSpace(strings.Join(items, separator))
	}
	return ""
}

func parseClaims(raw json.RawMessage) []Claim {
	var items []map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var claims []Claim
	for _, item := range items {
		c := Claim{
			Subject:   claimText(item["subject"]),
			Attribute: claimText(item["attribute"]),
			Value:     claimText(item["value"]),
		}
		if c.Subject == "" || c.Attribute == "" || c.Value == "" {
			continue
		}
		claims = append(claims, c)
		if len(claims) == 12 {
			break
		}
	}
	return claims
}

func claimText(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(stringifyJSON(v))
}
