package images

import "solomon/internal/llm/images/token"

func Placeholder(seq int) string {
	return token.VisibleTag(seq)
}
