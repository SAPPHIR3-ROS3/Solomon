package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/launcher"
)

const supportUsage = "usage: solomon support [--note <text> | --request-stdin] [--print]"

func runSupport(args []string, stdin io.Reader, stdout io.Writer) error {
	request, printOnly, fromStdin := launcher.Request{}, false, false
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--print":
			printOnly = true
		case "--request-stdin":
			fromStdin = true
		case "--note":
			if index+1 >= len(args) {
				return fmt.Errorf("%s", supportUsage)
			}
			index++
			request.Note = args[index]
		default:
			return fmt.Errorf("%s", supportUsage)
		}
	}
	if fromStdin {
		if err := json.NewDecoder(io.LimitReader(stdin, 64*1024)).Decode(&request); err != nil {
			return fmt.Errorf("read support request: %w", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	payload, err := support.Build(ctx, request.Note, request.ClientErrors)
	if err != nil {
		return err
	}
	if printOnly {
		_, err := fmt.Fprintln(stdout, string(payload))
		return err
	}
	if err := support.Send(ctx, payload); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, "Anonymous report sent.")
	return err
}
