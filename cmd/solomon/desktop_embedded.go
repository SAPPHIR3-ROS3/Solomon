//go:build desktop

package main

import "solomon/gui/desktop/app"

func prepareDesktop() (string, error) {
	return "", nil
}

func launchDesktopWindow() error {
	app.Run()
	return nil
}
