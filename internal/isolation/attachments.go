package isolation

import (
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"os"
	"path/filepath"
)

func attachmentPaths(items []string) ([]string, error) {
	var result []string
	for _, path := range items {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(real)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("sandbox attachments must be regular files")
		}
		for _, protected := range []func() (string, error){paths.ConfigPath, paths.WebApprovalsPath, paths.WebApprovalClientPath} {
			name, err := protected()
			if err != nil {
				continue
			}
			current, err := os.Stat(name)
			if err == nil && os.SameFile(info, current) {
				return nil, fmt.Errorf("protected configuration cannot be a sandbox attachment")
			}
		}
		result = append(result, real)
	}
	return result, nil
}
