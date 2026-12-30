package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"golang.org/x/term"
)

const exitInterrupted = 130

type execKind int

const (
	execNone execKind = iota
	execNormal
	execTemp
)

func detectExecSubcommand(args []string) (execKind, []string) {
	if len(args) >= 2 && args[1] == "exec" {
		return execNormal, args[2:]
	}
	if len(args) >= 4 && args[1] == "temp" && args[2] == "exec" {
		return execTemp, args[3:]
	}
	return execNone, nil
}

// runExecCLI sends the prompt to the daemon and prints what comes back.
func runExecCLI(kind execKind, argRest []string) {
	opts, err := cievents.ParseExecCLIArgs(argRest)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code, _ := cievents.ClassifyExit(err)
		os.Exit(code)
	}
	if opts.JSON && opts.JSONL {
		fmt.Fprintln(os.Stderr, "cannot use --json and --jsonl together")
		os.Exit(cievents.ExitUsage)
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		command := "exec"
		if kind == execTemp {
			command = "temp exec"
		}
		fmt.Fprintf(os.Stderr, "usage: solomon %s [--json|--jsonl] [--model provider/model] [--env-file path] [--no-color] [--fail-on-tool-error] <prompt>\n", command)
		os.Exit(cievents.ExitUsage)
	}
	machine := opts.JSON || opts.JSONL
	if opts.NoColor {
		_ = os.Setenv("NO_COLOR", "1")
	}
	termcolor.Init(termcolor.InitOptions{Out: os.Stdout, NoColor: opts.NoColor})
	if !machine && !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, "interactive exec requires a terminal")
		os.Exit(cievents.ExitGeneric)
	}
	request := console.Exec{Prompt: opts.Prompt, Model: opts.Model, Ephemeral: kind == execTemp, FailOnToolError: opts.FailOnToolError, Interactive: !machine, NoColor: os.Getenv("NO_COLOR") != ""}
	terminal := console.Terminal{In: os.Stdin, Out: os.Stdout}
	if machine {
		if request.Provider, err = config.ReadExecProvider(opts.EnvFile); err != nil {
			request.ProviderError = err.Error()
		}
		terminal.In = nil
		var sink cievents.Sink = cievents.NewJSONLEmitter(os.Stdout)
		if opts.JSON {
			sink = cievents.NewJSONCollector(os.Stdout)
		}
		terminal.Event = sink.Emit
		terminal.Report = func(report console.Report) error {
			return sink.FlushReport(report.Meta, report.ExitCode, report.ExitReason, report.FinalContent, report.Usage)
		}
	} else {
		view := &promptView{out: os.Stdout}
		terminal.Event, terminal.Summary = view.event, view.summary
		terminal.CloseLine = view.closeLine
		request.Secrets = true
		terminal.Secret = secretrequest.FromTerminal
	}
	reported := false
	if report := terminal.Report; report != nil {
		terminal.Report = func(value console.Report) error {
			reported = true
			return report(value)
		}
	}
	code, message := consoleExit(runConsole(console.Request{Command: console.CommandExec, Exec: &request}, terminal))
	if message != "" && !reported {
		fmt.Fprintln(os.Stderr, message)
	}
	os.Exit(code)
}

func runConsole(request console.Request, terminal console.Terminal) error {
	directory, err := os.Getwd()
	if err != nil {
		return err
	}
	request.Directory = directory
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return console.Run(ctx, request, terminal)
}

func consoleExit(err error) (int, string) {
	if err == nil {
		return cievents.ExitOK, ""
	}
	var exit *console.ExitError
	if errors.As(err, &exit) {
		return exit.Code, exit.Message
	}
	if errors.Is(err, console.ErrInterrupted) {
		return exitInterrupted, ""
	}
	return cievents.ExitGeneric, err.Error()
}

// runSkillCLI runs solomon add and solomon remove.
func runSkillCLI(command string, args []string) {
	least, usage := 1, `usage: solomon add npx ... | skills.sh | skill <.md> [name] [global|project|local]`
	if command == console.CommandRemove {
		least, usage = 2, `usage: solomon remove skill <name>`
	}
	if len(args) < least {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(cievents.ExitUsage)
	}
	code, message := consoleExit(runConsole(console.Request{Command: command, Arguments: args}, console.Terminal{In: os.Stdin, Out: os.Stdout}))
	if message != "" {
		fmt.Fprintln(os.Stderr, message)
	}
	if code != cievents.ExitOK && code != exitInterrupted {
		code = cievents.ExitGeneric
	}
	os.Exit(code)
}
