package commands

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type AgentNode struct {
	ID        string      `json:"id"`
	Model     string      `json:"model"`
	Reasoning string      `json:"reasoning"`
	Fast      *bool       `json:"fast"`
	Intent    string      `json:"intent"`
	Title     string      `json:"title"`
	Children  []AgentNode `json:"children"`
}

func Agents(d Deps) error {
	ctx := d.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var result struct {
		Projects []struct {
			Name   string      `json:"name"`
			Agents []AgentNode `json:"agents"`
		} `json:"projects"`
	}
	if err := daemon.JSON(ctx, http.MethodGet, "/__solomon/active-agents", nil, &result); err != nil {
		return fmt.Errorf("load active agents: %w", err)
	}
	count := 0
	for _, project := range result.Projects {
		for _, agent := range project.Agents {
			PrintAgent(d, agent, project.Name, 0)
			count++
		}
	}
	if count == 0 {
		PrintSystem(d.Out, "No agents are active right now.")
	}
	return nil
}

func PrintAgent(d Deps, node AgentNode, folder string, depth int) {
	model, reasoning, fast := node.Model, node.Reasoning, "fast=?"
	if model == "" {
		model = "unknown"
	}
	if reasoning == "" {
		reasoning = "default"
	}
	if node.Fast != nil {
		if *node.Fast {
			fast = "fast=on"
			if agentEmojiSupported() {
				fast = "⚡"
				if termcolor.Enabled() {
					fast = "[93m⚡︎[39m"
				}
			}
		} else {
			fast = "fast=off"
		}
	}
	intent := node.Intent
	if intent == "" {
		intent = node.Title
	}
	intent = strings.Join(strings.Fields(intent), " ")
	PrintSystemf(d.Out, "%s%s %s (%s %s) in %s %s", strings.Repeat("  ", depth), node.ID, model, reasoning, fast, filepath.Base(folder), intent)
	for _, child := range node.Children {
		PrintAgent(d, child, folder, depth+1)
	}
}

func agentEmojiSupported() bool {
	if term := os.Getenv("TERM"); term == "dumb" || term == "" {
		return false
	}
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if locale := os.Getenv(key); locale != "" {
			locale = strings.ToLower(locale)
			return strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8")
		}
	}
	return false
}
