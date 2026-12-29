package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

// promptView prints the events of one prompt for a person.
type promptView struct {
	out     io.Writer
	model   string
	text    io.Writer
	open    bool
	thought bool
	written bool
}

func (v *promptView) event(event cievents.Event) {
	switch event["type"] {
	case cievents.TypeRunStart:
		v.model, _ = event["model"].(string)
		termcolor.PrintChatSeparator(v.out)
	case cievents.TypeAssistantStart:
		v.closeLine()
		sequence, branch := eventCheckpoint(event)
		fmt.Fprintf(v.out, "%s%s: ", checkpoint.FormatLinePrefix(sequence, branch), termcolor.WrapAssistant(v.model))
		v.text, v.open, v.thought, v.written = termcolor.NewErrorLineWriter(v.out), true, false, false
	case cievents.TypeAssistantDelta:
		text, _ := event["delta"].(string)
		reasoning := event["channel"] == cievents.ChannelReasoning
		if v.thought && !reasoning {
			fmt.Fprintln(v.out)
		}
		v.thought = reasoning
		if reasoning {
			text = termcolor.WrapThinking(text)
		} else {
			v.written = true
		}
		if v.text != nil {
			_, _ = io.WriteString(v.text, text)
		}
	case cievents.TypeAssistantQueued:
		if position, _ := event["position"].(int); position > 0 {
			message, _ := event["message"].(string)
			fmt.Fprintf(v.out, "\n%s\n", termcolor.WrapThinking(message))
		}
	case cievents.TypeAssistantRetry:
		message, _ := event["message"].(string)
		fmt.Fprintf(v.out, "\n%s\n", termcolor.WrapRed(message))
		v.text, v.open, v.thought, v.written = termcolor.NewErrorLineWriter(v.out), true, false, false
	case cievents.TypeAssistantEnd:
		if text, _ := event["content"].(string); !v.written && v.text != nil {
			_, _ = io.WriteString(v.text, text)
		}
	case cievents.TypeToolStart:
		v.closeLine()
		name, _ := event["name"].(string)
		arguments, _ := json.Marshal(event["arguments"])
		sequence, branch := eventCheckpoint(event)
		tooling.WriteToolDisplayLines(v.out, sequence, branch, tooling.FormatToolDisplayLines(name, arguments))
	case cievents.TypeRunEnd:
		v.closeLine()
	}
}

func (v *promptView) closeLine() {
	if v.open {
		fmt.Fprintln(v.out)
	}
	v.open = false
}

func (v *promptView) summary(summary console.Summary) {
	if usage := summary.Usage; usage != nil {
		fmt.Fprintln(v.out, termcolor.UsageTokensLine(usage.Context, usage.User, usage.Reasoning, usage.Response, usage.Total,
			usage.CachedPrompt, usage.CacheCreationPrompt, usage.OutputTPS, usage.TTFTSeconds, usage.PromptTPS, usage.Estimated, usage.WallSeconds))
	}
	if len(summary.Changes) > 0 {
		tooling.WriteFileChanges(v.out, summary.Changes)
	}
}

func eventCheckpoint(event cievents.Event) (int, string) {
	sequence, _ := event["checkpoint_seq"].(float64)
	branch, _ := event["checkpoint_branch"].(string)
	return int(sequence), branch
}
