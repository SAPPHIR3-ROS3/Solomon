package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/launcher"
)

const supportUsage = "usage: solomon support [--note <text> | --request-stdin] [--print]"

func runSupport(args []string, stdin io.Reader, stdout io.Writer) error {
	logging.LogInit(logging.INFO_LOG_LEVEL)
	if err := logging.Configure(logging.Config{}); err != nil {
		return err
	}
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
		if err := json.NewDecoder(io.LimitReader(stdin, launcher.RequestLimit)).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read support request: %w", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if printOnly {
		payload, err := support.Build(ctx, request.Note, request.ClientErrors)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, string(payload))
		return err
	}
	outcome, err := support.Submit(ctx, request.Note, request.ClientErrors)
	if err != nil {
		return err
	}
	if outcome.Saved {
		_, err = fmt.Fprintf(stdout, "%s Solomon will send it by itself as soon as the connection works.\nReason: %v\n", launcher.SavedMessage, outcome.Reason)
		return err
	}
	_, err = fmt.Fprintln(stdout, "Anonymous report sent.")
	return err
}

func submitSupport(ctx context.Context, request launcher.Request) (bool, error) {
	outcome, err := support.Submit(ctx, request.Note, request.ClientErrors)
	return outcome.Saved, err
}
