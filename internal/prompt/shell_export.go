package prompt

import "solomon/internal/prompt/shellutils"

func EffectiveShell() string {
	return shellutils.Effective()
}
