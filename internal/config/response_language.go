package config

import (
	"strings"

	"solomon/internal/systemlanguage"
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
