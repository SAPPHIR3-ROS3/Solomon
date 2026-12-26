package chatstore

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

var imgLiteralBracketRegexp = regexp.MustCompile(`\[img-[^\]]*\]?`)

var videoExtensions = map[string]bool{".mp4": true, ".mov": true, ".webm": true, ".mkv": true}

var quotedImgLiteralRegexp = regexp.MustCompile("`\\[img-[^\\]`]*\\]`")

var summaryImgWorkflowLineRegexp = regexp.MustCompile(`(?i)(tag immagine|\[img-|imageplaceholder|jumpleftoverimgtag|paste.*immag|placeholder.*immag)`)

func RemoveImageFile(path string) error {
	if err := video.RemoveSheets(path); err != nil {
		return err
	}
	return os.Remove(path)
}

func StripUnresolvedImgPlaceholders(content string, imageFiles map[int]string) string {
	return images.RepairStripUserImageLiterals(content, imageFiles)
}

func RemoveBrokenSessionImageFiles(s *Session) int {
	if s == nil || len(s.ImageFiles) == 0 {
		return 0
	}
	n := 0
	for seq, path := range s.ImageFiles {
		if images.FileHasImagePayload(path) {
			continue
		}
		delete(s.ImageFiles, seq)
		p := strings.TrimSpace(path)
		if p != "" {
			if err := RemoveImageFile(p); err != nil && !os.IsNotExist(err) {
				logging.Log(logging.WARNING_LOG_LEVEL, "remove broken session image file failed", logging.LogOptions{Params: map[string]any{"path": p, "err": err.Error()}})
			}
		}
		n++
	}
	if len(s.ImageFiles) == 0 {
		s.ImageFiles = nil
	}
	return n
}

func StripAllImgPlaceholderLiterals(content string) string {
	if content == "" {
		return ""
	}
	lines := strings.Split(content, "\n")
	fence := ""
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent <= 3 && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			marker := trimmed[:3]
			if !strings.ContainsAny(strings.TrimSpace(trimmed[3:]), "`~") {
				fence = marker
				continue
			}
		}
		lines[index] = imgLiteralBracketRegexp.ReplaceAllString(quotedImgLiteralRegexp.ReplaceAllString(line, ""), "")
	}
	return strings.Join(lines, "\n")
}

func ScrubLiteralImgPlaceholdersForAPI(content string) string {
	return StripAllImgPlaceholderLiterals(content)
}

func ScrubSummaryImgWorkflowLines(content string) string {
	if content == "" {
		return ""
	}
	lines := strings.Split(content, "\n")
	out := lines[:0]
	for _, line := range lines {
		if summaryImgWorkflowLineRegexp.MatchString(line) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func NormalizeSummaryWhitespace(content string) string {
	if content == "" {
		return ""
	}
	var out []string
	blankRun := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "" {
			blankRun++
			if blankRun > 1 {
				continue
			}
		} else {
			blankRun = 0
		}
		out = append(out, line)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

func ScrubCompactSummaryContent(content string) string {
	if !IsCompactionSummary(Message{Role: "assistant", Content: content}) {
		return StripAllImgPlaceholderLiterals(content)
	}
	next := StripAllImgPlaceholderLiterals(content)
	next = ScrubSummaryImgWorkflowLines(next)
	return NormalizeSummaryWhitespace(next)
}

func NeutralizeLiteralImgPlaceholders(content string) string {
	return imgLiteralBracketRegexp.ReplaceAllStringFunc(content, func(tag string) string {
		return "`" + tag + "`"
	})
}

func StripStaleUserImgPlaceholdersFromSession(s *Session) int {
	if s == nil {
		return 0
	}
	files := s.ImageFiles
	n := 0
	patch := func(m *Message) {
		if m == nil || m.Role != "user" {
			return
		}
		next := images.RepairStripUserImageLiterals(m.Content, files)
		if next != m.Content {
			m.Content = next
			n++
		}
	}
	s.eachMessage(patch)
	return n
}

func RewriteEmptyUserMsgsAfterImageRepair(s *Session) int {
	const placeholder = "(image omitted)"
	if s == nil {
		return 0
	}
	n := 0
	patch := func(m *Message) {
		if m == nil || m.Role != "user" {
			return
		}
		if strings.TrimSpace(m.Content) != "" {
			return
		}
		m.Content = placeholder
		n++
	}
	s.eachMessage(patch)
	return n
}

func stripMessageImgLiterals(m *Message) int {
	if m == nil || m.Role == "user" {
		return 0
	}
	n := 0
	if next := StripAllImgPlaceholderLiterals(m.Content); next != m.Content {
		m.Content = next
		n++
	}
	if IsCompactionSummary(*m) {
		if next := ScrubCompactSummaryContent(m.Content); next != m.Content {
			m.Content = next
			n++
		}
	}
	if next := StripAllImgPlaceholderLiterals(m.ReasoningText); next != m.ReasoningText {
		m.ReasoningText = next
		n++
	}
	for i := range m.ToolCalls {
		if next := StripAllImgPlaceholderLiterals(m.ToolCalls[i].Arguments); next != m.ToolCalls[i].Arguments {
			m.ToolCalls[i].Arguments = next
			n++
		}
	}
	return n
}

func StripFalseImgPlaceholdersFromNonUserSession(s *Session) int {
	if s == nil {
		return 0
	}
	n := 0
	patch := func(m *Message) {
		n += stripMessageImgLiterals(m)
	}
	s.eachMessage(patch)
	return n
}

func SessionImgFragmentCount(s *Session) int {
	if s == nil {
		return 0
	}
	n := 0
	s.eachMessage(func(m *Message) {
		n += strings.Count(m.Content, "[img-")
		n += strings.Count(m.ReasoningText, "[img-")
		for _, tc := range m.ToolCalls {
			n += strings.Count(tc.Arguments, "[img-")
		}
	})
	return n
}

func RepairSessionMalformedImages(s *Session) (brokenDropped int, userMsgsAdjusted int, emptyRewrites int, imgNeutralized int) {
	if s == nil {
		return 0, 0, 0, 0
	}
	brokenDropped = RemoveBrokenSessionImageFiles(s)
	userMsgsAdjusted = StripStaleUserImgPlaceholdersFromSession(s)
	emptyRewrites = RewriteEmptyUserMsgsAfterImageRepair(s)
	imgNeutralized = StripFalseImgPlaceholdersFromNonUserSession(s)
	PruneUnreferencedSessionImages(s)
	return brokenDropped, userMsgsAdjusted, emptyRewrites, imgNeutralized
}

func SessionRepairChanged(brokenDropped, userMsgsAdjusted, emptyRewrites, imgNeutralized int) bool {
	return brokenDropped > 0 || userMsgsAdjusted > 0 || emptyRewrites > 0 || imgNeutralized > 0
}

func MigrateImagePathsAfterChatRename(projectHex string, s *Session, oldChatID, newChatID string) error {
	if s == nil || oldChatID == "" || newChatID == "" || oldChatID == newChatID {
		return nil
	}
	imgDir, err := paths.ChatImagesDir(projectHex)
	if err != nil {
		return err
	}
	pathFor := func(chatID string, seq int, stored string) string {
		extension := ".png"
		if videoExtensions[filepath.Ext(stored)] {
			extension = filepath.Ext(stored)
		}
		return filepath.Join(imgDir, fmt.Sprintf("%s.%d%s", chatID, seq, extension))
	}
	for seq, stored := range s.ImageFiles {
		stored = strings.TrimSpace(stored)
		if stored == "" {
			continue
		}
		oldCanon := pathFor(oldChatID, seq, stored)
		source := stored
		if _, err := os.Stat(source); err != nil {
			if _, err2 := os.Stat(oldCanon); err2 != nil {
				continue
			}
			source = oldCanon
		}
		dest := pathFor(newChatID, seq, stored)
		if source != dest {
			if err := video.Move(source, dest); err != nil {
				err = fmt.Errorf("rename pasted image seq %d: %w", seq, err)
				logging.Log(logging.WARNING_LOG_LEVEL, "migrate session image rename failed", logging.LogOptions{Params: map[string]any{"seq": seq, "source": source, "dest": dest, "err": err.Error()}})
				return err
			}
		}
		s.ImageFiles[seq] = dest
	}
	if len(s.ImageFiles) == 0 {
		s.ImageFiles = nil
	}
	return nil
}

func collectReferencedImageSeqs(s *Session) map[int]struct{} {
	ref := make(map[int]struct{})
	s.eachMessage(func(msg *Message) {
		if msg.Role != "user" {
			return
		}
		for seq := range images.CollectReferencedSeqs(msg.Content) {
			ref[seq] = struct{}{}
		}
	})
	return ref
}

func PruneUnreferencedSessionImages(s *Session) {
	if s == nil || len(s.ImageFiles) == 0 {
		return
	}
	ref := collectReferencedImageSeqs(s)
	for seq, path := range s.ImageFiles {
		if _, ok := ref[seq]; ok {
			continue
		}
		delete(s.ImageFiles, seq)
		if path != "" {
			if err := RemoveImageFile(path); err != nil && !os.IsNotExist(err) {
				logging.Log(logging.WARNING_LOG_LEVEL, "prune unreferenced session image failed", logging.LogOptions{Params: map[string]any{"path": path, "seq": seq, "err": err.Error()}})
			}
		}
	}
	if len(s.ImageFiles) == 0 {
		s.ImageFiles = nil
	}
}

func (s *Session) eachMessage(fn func(*Message)) {
	for i := range s.Messages {
		fn(&s.Messages[i])
	}
	for si := range s.Branches {
		for mi := range s.Branches[si].Messages {
			fn(&s.Branches[si].Messages[mi])
		}
	}
}
