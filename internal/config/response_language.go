package config

import (
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/systemlanguage"
)

func DefaultResponseLanguage() string {
	return systemlanguage.Detect()
}

func (r *Root) EffectiveResponseLanguage() string {
	if r != nil {
		if language := strings.TrimSpace(r.ResponseLanguage); language != "" {
			return language
		}
	}
	return DefaultResponseLanguage()
}
