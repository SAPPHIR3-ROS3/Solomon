package main

import (
	"context"
	"fmt"
	"os"

	"solomon/internal/acp/bridge"
	"solomon/internal/config"
	"solomon/internal/logo"
)

func runACP() error {
	if len(os.Args) == 3 && os.Args[2] == "--icon" {
		_, err := fmt.Fprintln(os.Stdout, logo.MarkSVG())
		return err
	}
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: solomon acp [--icon]")
	}
	protocolOut := os.Stdout
	os.Stdout = os.Stderr
	var hello bridge.Hello
	provider, err := config.ReadExecProvider("")
	if err != nil {
		hello.ProviderError = err.Error()
	}
	hello.Provider = provider
	return bridge.Run(context.Background(), hello, os.Stdin, protocolOut)
}
