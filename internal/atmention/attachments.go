package atmention

import (
	"fmt"
	"sort"
	"strings"
)

func ExpandAttachments(visible, apiContent string, attachments map[string]string) string {
	if len(attachments) == 0 {
		return apiContent
	}
	var tags []string
	for tag := range attachments {
		if strings.Contains(visible, tag) {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		return apiContent
	}
	if strings.TrimSpace(apiContent) == "" {
		apiContent = visible
	}
	sort.Strings(tags)
	for _, tag := range tags {
		if strings.HasPrefix(tag, "[chat-") {
			apiContent += fmt.Sprintf("\n\nAttached chat %s is a transcript stored at %q. Read it with the available file-reading tools before responding and use it as context for the user's request.", tag, attachments[tag])
			continue
		}
		apiContent += fmt.Sprintf("\n\nAttached file %s is stored at %q. Use the available file-reading tools to inspect it when needed.", tag, attachments[tag])
	}
	return apiContent
}
