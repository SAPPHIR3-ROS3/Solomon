package research

import "strings"

func isLowQuality(summary string) bool {
	text := strings.ToLower(strings.Join(strings.Fields(summary), " "))
	text = strings.Trim(text, " .:!?")
	switch text {
	case "", "irrelevant", "no evidence", "no useful content", "no substantive data",
		"boilerplate", "footer text", "cookie consent", "cookie banner", "cookie notice", "copyright notice",
		"copyright footer", "all rights reserved":
		return true
	}
	for _, prefix := range []string{
		"insufficient to answer", "content is insufficient for", "the content is insufficient for",
		"no relevant information", "unable to extract useful", "completely unrelated to",
		"nessuna informazione rilevante", "contenuto insufficiente per rispondere",
	} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func formatFindings(findings []Finding) string {
	return formatFindingsCapped(findings, 1600)
}

func formatFindingsCapped(findings []Finding, evidenceChars int) string {
	var parts []string
	for i, f := range findings {
		title := f.Title
		if title == "" {
			title = f.URL
		}
		content := f.Summary
		evidence := truncateContent(strings.TrimSpace(f.Evidence), evidenceChars)
		if content == "" {
			content = evidence
		} else if evidence != "" && evidence != content {
			content += "\nEvidence: " + evidence
		}
		if content == "" {
			content = "(no content)"
		}
		kind := "secondary"
		if f.Primary {
			kind = "primary"
		}
		parts = append(parts, "**Finding "+itoa(i+1)+"** ("+kind+") — ["+title+"]("+f.URL+")\n"+content)
	}
	return strings.Join(parts, "\n\n")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func truncateContent(content string, maxChars int) string {
	if maxChars <= 0 || len(content) <= maxChars {
		return content
	}
	count := 0
	for offset := range content {
		if count == maxChars {
			truncated := content[:offset]
			if lastPara := strings.LastIndex(truncated, "\n\n"); lastPara > offset*8/10 {
				return truncated[:lastPara]
			}
			return truncated
		}
		count++
	}
	return content
}
