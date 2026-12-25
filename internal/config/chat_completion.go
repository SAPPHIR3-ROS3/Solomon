package config

import "time"

const DefaultCompleteChatsAfterDays = 7

func (r *Root) EffectiveCompleteChatsAfterDays() int {
	if r == nil || r.CompleteChatsAfterDays == nil || *r.CompleteChatsAfterDays < 0 {
		return DefaultCompleteChatsAfterDays
	}
	return *r.CompleteChatsAfterDays
}

func (r *Root) ChatCompletionAge() time.Duration {
	return time.Duration(r.EffectiveCompleteChatsAfterDays()) * 24 * time.Hour
}
