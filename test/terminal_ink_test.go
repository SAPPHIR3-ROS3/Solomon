package test

import (
	"io"
	"math/rand"
	"regexp"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tokcount"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/charmbracelet/lipgloss"
)

func TestTerminalInksMatchLipgloss(t *testing.T) {
	termcolor.Init(termcolor.InitOptions{Out: io.Discard, ForceColor: true})
	t.Cleanup(func() { termcolor.Init(termcolor.InitOptions{Out: io.Discard, NoColor: true}) })
	color := func(value string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(value)) }
	inks := map[string]struct {
		render func(string) string
		style  lipgloss.Style
	}{
		"user":       {termcolor.WrapUser, color("#00FFFF")},
		"gold":       {termcolor.WrapBoldGold, color("#FFD700").Bold(true)},
		"image":      {termcolor.WrapImgTag, color("#FFFFFF").Background(lipgloss.Color("#00D1F0"))},
		"path":       {func(s string) string { return termcolor.ZshStyle(termcolor.ZshPath, s) }, lipgloss.NewStyle().Underline(true)},
		"pathPrefix": {func(s string) string { return termcolor.ZshStyle(termcolor.ZshPathPrefix, s) }, lipgloss.NewStyle().Underline(true).Faint(true)},
	}
	for name, ink := range inks {
		for _, value := range []string{"a", "two words", "tab\there", "one\nlonger line\n", "a\r\nb", "  padded  ", "è 日本", "\x1b[1mstyled\x1b[0m"} {
			if got, want := ink.render(value), ink.style.Render(value); got != want {
				t.Errorf("%s(%q) = %q, want %q", name, value, got, want)
			}
		}
	}
}

func TestPlainRemovesOnlyColourSequences(t *testing.T) {
	pattern := regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	random := rand.New(rand.NewSource(1))
	parts := []string{"text", "\x1b[0m", "\x1b[38;5;12m", "\x1b[38:2:1:2:3m", "\x1b[K", "\x1b", "\x1b[", "\x1b[1", "[0m", "m", "è", "\n"}
	for range 20000 {
		var value strings.Builder
		for range random.Intn(8) {
			value.WriteString(parts[random.Intn(len(parts))])
		}
		if got, want := termcolor.Plain(value.String()), pattern.ReplaceAllString(value.String(), ""); got != want {
			t.Fatalf("Plain(%q) = %q, want %q", value.String(), got, want)
		}
	}
}

func TestTextTokensAreStableWhenRemembered(t *testing.T) {
	for _, value := range []string{"hello world", "func main() {}", strings.Repeat("token ", 500)} {
		first := tokcount.TextTokens(value, tokcount.DefaultModel)
		if again := tokcount.TextTokens("  "+value+"\n", tokcount.DefaultModel); first <= 0 || again != first {
			t.Errorf("TextTokens(%.20q) = %d then %d", value, first, again)
		}
	}
}

func TestLegacyStreamFindsClosingTagAtEverySplit(t *testing.T) {
	block := "<tool_calls>\n<tool_call name=\"shell\">{\"intent\":\"run\",\"command\":\"ls\"}</tool_call>\n</tool_calls>"
	content := "before " + block
	for size := 1; size <= len(content); size++ {
		writer := tooling.NewLegacyStreamWriter(io.Discard, nil, nil)
		for offset := 0; offset < len(content); offset += size {
			_, _ = writer.Write([]byte(content[offset:min(len(content), offset+size)]))
		}
		if got := writer.TruncatedContent(); got != content || writer.HasOpenToolCalls() {
			t.Fatalf("chunks of %d: content = %q, open = %t", size, got, writer.HasOpenToolCalls())
		}
	}
}
