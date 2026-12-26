package clipboard

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

func ReadDroppedFiles(paths []string) ([]DroppedImage, error) {
	var result []DroppedImage
	total, videos := 0, 0
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("dropped file path must be absolute")
		}
		limit := int64(5 << 20)
		mime, isVideo := video.FileMIME(path)
		if isVideo {
			limit = video.MaxBytes
		}
		data, err := readDroppedImage(path, limit)
		if err != nil {
			return nil, fmt.Errorf("read dropped file %s: %w", filepath.Base(path), err)
		}
		if !isVideo {
			total += len(data)
			mime = http.DetectContentType(data)
		} else if videos += len(data); videos > video.MaxBytes {
			return nil, fmt.Errorf("video attachments exceed the 64 MiB total limit")
		}
		if total > 20<<20 {
			return nil, fmt.Errorf("attachments exceed the 20 MiB total limit")
		}
		result = append(result, DroppedImage{Name: filepath.Base(path), Data: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)})
	}
	return result, nil
}
