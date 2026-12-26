package paths

import "path/filepath"

func SpeechModelDir() (string, error) {
	root, err := SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "speech"), nil
}
