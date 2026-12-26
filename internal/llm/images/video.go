package images

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images/token"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

func ParseUserMediaSegments(content string, files map[int]string, native func(path string) bool) []UserSegment {
	var out []UserSegment
	for _, segment := range token.ParseUserContentSegments(content, files) {
		if segment.ImagePath == "" {
			out = append(out, segment)
			continue
		}
		if _, ok := video.FileMIME(segment.ImagePath); !ok {
			out = append(out, segment)
			continue
		}
		if native != nil && native(segment.ImagePath) {
			text := fmt.Sprintf("\n[Attached video %s, which you receive as a file. readVideo shows closer frames of one moment, with a start and an end.%s]\n", segment.ImagePath, spoken(segment.ImagePath))
			out = append(out, UserSegment{Text: text}, UserSegment{VideoPath: segment.ImagePath})
			continue
		}
		out = append(out, videoSheetSegments(segment.ImagePath)...)
	}
	return out
}

func videoSheetSegments(path string) []UserSegment {
	speech := spoken(path)
	sheets, err := video.CachedSheets(context.Background(), path)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "could not read attached video", logging.LogOptions{Params: map[string]any{"file": filepath.Base(path), "err": err.Error()}})
		return []UserSegment{{Text: fmt.Sprintf("\n[Attached video %s could not be read: %s.%s]\n", path, err, speech)}}
	}
	out := []UserSegment{{Text: fmt.Sprintf("\n[Attached video %s. %s For closer frames of one moment, readVideo accepts a start and an end.%s]\n", path, sheets.Description, speech)}}
	for _, sheet := range sheets.Files {
		out = append(out, UserSegment{ImagePath: sheet})
	}
	return out
}

func spoken(path string) string {
	return " " + video.DescribeTranscript(path)
}

func AwaitVideoSpeech(ctx context.Context, files map[int]string, waiting func()) error {
	for _, path := range files {
		if _, ok := video.FileMIME(path); !ok {
			continue
		}
		if err := video.AwaitTranscript(ctx, path, waiting); err != nil {
			return err
		}
	}
	return nil
}

func HasVideo(files map[int]string) bool {
	for _, path := range files {
		if _, ok := video.FileMIME(path); ok {
			return true
		}
	}
	return false
}
