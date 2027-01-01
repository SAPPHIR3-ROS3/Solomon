package app

import (
	"os"
	"solomon/internal/updater"
)

func desktopRestartArgs() []string {
	return updater.DesktopRestartArgs(os.Args[0])
}
