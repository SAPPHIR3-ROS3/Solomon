package images

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images/token"

func Placeholder(seq int) string {
	return token.VisibleTag(seq)
}
