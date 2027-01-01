package test

import (
	"testing"

	"solomon/internal/sandbox/sdk"
)

func TestSDKResultTypesCompile(t *testing.T) {
	var (
		_ sdk.ReadResult
		_ sdk.ShellOutput
		_ sdk.FetchWebResult
		_ sdk.GrepLine
		_ sdk.GrepCountEntry
		_ sdk.FindResult
		_ sdk.WebSearchResult
		_ sdk.WebHit
		_ sdk.DocsResult
		_ sdk.DocsSnippet
		_ sdk.EditResult
	)
}
