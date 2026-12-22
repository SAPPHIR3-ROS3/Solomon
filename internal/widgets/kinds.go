package widgets

import (
	"fmt"
	"path/filepath"
	"strings"
)

const (
	KindImage = "image"
	KindVideo = "video"
	KindAudio = "audio"
	KindModel = "3d"
	KindPage  = "page"
	KindOther = "file"
)

const pageMIME = "text/html; charset=utf-8"

var extensionMIME = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".wav": "audio/wav", ".flac": "audio/flac",
	".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/opus",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".mkv": "video/x-matroska",
	".ogv": "video/ogg", ".avi": "video/x-msvideo",
	".glb": "model/gltf-binary", ".gltf": "model/gltf+json", ".obj": "model/obj", ".stl": "model/stl",
	".fbx": "model/fbx", ".ply": "model/ply", ".usdz": "model/vnd.usdz+zip", ".3mf": "model/3mf",
	".html": pageMIME, ".htm": pageMIME,
}

var kindTypes = map[string]string{KindImage: TypeGallery, KindVideo: TypeVideo, KindPage: TypeHTML}

// mediaMIME prefers the sniffed type, falling back to the extension when
// sniffing cannot tell the media apart (containers shared by audio and video,
// or formats without a signature such as most 3D files).
func mediaMIME(name, sniffed string) string {
	byExt, known := extensionMIME[strings.ToLower(filepath.Ext(name))]
	if !known || strings.HasPrefix(sniffed, "image/") {
		return sniffed
	}
	if strings.HasPrefix(byExt, "audio/") || strings.HasPrefix(byExt, "model/") || !strings.HasPrefix(sniffed, "video/") {
		return byExt
	}
	return sniffed
}

func kindOf(item Item) string {
	for _, kind := range []string{KindImage, KindVideo, KindAudio} {
		if strings.HasPrefix(item.MIME, kind+"/") {
			return kind
		}
	}
	if strings.HasPrefix(item.MIME, "model/") {
		return KindModel
	}
	if strings.HasPrefix(item.MIME, "text/html") {
		return KindPage
	}
	return KindOther
}

// typeOf requires every item to be the same kind of media and maps it to a widget type.
func typeOf(items []Item) (string, error) {
	for _, item := range items {
		if kindOf(item) == KindOther {
			return "", fmt.Errorf("%s is %s, not an image, video, audio or 3D file, nor an HTML page", item.Name, item.MIME)
		}
	}
	kind := kindOf(items[0])
	for _, item := range items[1:] {
		if other := kindOf(item); other != kind {
			return "", fmt.Errorf("all items must be the same kind of media: %s is %s but %s is %s", items[0].Name, kind, item.Name, other)
		}
	}
	widgetType, supported := kindTypes[kind]
	if !supported {
		return "", fmt.Errorf("%s widgets are not supported yet", kind)
	}
	if kind == KindPage {
		if len(items) != 1 {
			return "", fmt.Errorf("an HTML widget shows exactly one page, got %d", len(items))
		}
		if items[0].Size > MaxPageBytes {
			return "", fmt.Errorf("%s is larger than %d MiB", items[0].Name, MaxPageBytes>>20)
		}
	}
	if kind == KindImage {
		for _, item := range items {
			if item.Width == 0 {
				return "", fmt.Errorf("%s is %s: supported image formats are PNG, JPEG, GIF and WebP", item.Name, item.MIME)
			}
		}
	}
	return widgetType, nil
}
