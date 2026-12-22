package videogen

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
)

const (
	defaultShortEdge = 720
	sizeStep         = 16
)

var (
	exactSize  = regexp.MustCompile(`^[1-9]\d{1,4}x[1-9]\d{1,4}$`)
	shortEdges = map[string]int{"360p": 360, "480p": 480, "720p": 720, "768p": 768, "1080p": 1080, "2k": 1440, "4k": 2160}
)

// pixelSize converts an aspect ratio and a resolution such as 720p to WxH.
func pixelSize(aspect imagegen.Aspect, resolution string) (string, error) {
	resolution = strings.ToLower(strings.TrimSpace(resolution))
	if exactSize.MatchString(resolution) {
		return resolution, nil
	}
	if resolution == "" && aspect.IsZero() {
		return "", nil
	}
	short := defaultShortEdge
	if resolution != "" {
		var known bool
		if short, known = shortEdges[resolution]; !known {
			return "", fmt.Errorf("unsupported resolution %q; use 480p, 720p, 1080p, 4K or an exact WxH size", resolution)
		}
	}
	if aspect.IsZero() {
		aspect = imagegen.Aspect{W: 16, H: 9}
	}
	long := func(a, b int) int {
		return int(math.Round(float64(short)*float64(a)/float64(b)/sizeStep)) * sizeStep
	}
	switch {
	case aspect.W == aspect.H:
		return fmt.Sprintf("%dx%d", short, short), nil
	case aspect.W > aspect.H:
		return fmt.Sprintf("%dx%d", long(aspect.W, aspect.H), short), nil
	}
	return fmt.Sprintf("%dx%d", short, long(aspect.H, aspect.W)), nil
}

func videoMIME(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x1a\x45\xdf\xa3")):
		return "video/webm"
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		if string(data[8:12]) == "qt  " {
			return "video/quicktime"
		}
		return "video/mp4"
	}
	return ""
}

// Extension returns the file extension of a video type.
func Extension(mime string) string {
	switch mime {
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	}
	return ".mp4"
}
