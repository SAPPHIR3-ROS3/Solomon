package paths

import "path/filepath"

func ModelDir(name string) (string, error) {
	root, err := SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, name), nil
}
