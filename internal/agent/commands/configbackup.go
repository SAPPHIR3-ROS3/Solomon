package commands

import (
	"solomon/internal/config"
)

func ConfigBackup(d Deps) error {
	path, err := config.BackupConfig()
	if err != nil {
		return err
	}
	PrintSystemf(d.Out, "config backup: %s", path)
	return nil
}
