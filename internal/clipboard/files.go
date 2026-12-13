package clipboard

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"path/filepath"
)

func ReadDroppedFiles(paths []string) ([]DroppedImage, error) {
	var result []DroppedImage
	total := 0
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("dropped file path must be absolute")
		}
		data, err := readDroppedImage(path, 5<<20)
		if err != nil {
			return nil, fmt.Errorf("read dropped file %s: %w", filepath.Base(path), err)
		}
		total += len(data)
		if total > 20<<20 {
			return nil, fmt.Errorf("attachments exceed the 20 MiB total limit")
		}
		result = append(result, DroppedImage{Name: filepath.Base(path), Data: "data:" + http.DetectContentType(data) + ";base64," + base64.StdEncoding.EncodeToString(data)})
	}
	return result, nil
}
