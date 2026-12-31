package server

import (
	"context"
	"slices"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
)

func (a *chatAPI) memoryQueue() *capture.Queue {
	return &capture.Queue{
		Config: memoryQueueConfig, Projects: memoryQueueProjects, Completed: completedChats,
		Busy:   func(chat memory.ChatKey) bool { return a.runActive(chat.Project + "\x00" + chat.Chat) },
		Limits: quota.Limits, Backend: llm.NewCompletionBackend, Now: time.Now,
	}
}

func memoryQueueConfig(secrets bool) (*config.Root, error) {
	load := config.LoadOptionalWithoutSecrets
	if secrets {
		load = config.LoadOptional
	}
	cfg, err := load()
	if err != nil || config.NeedsOnboard(cfg) {
		return nil, err
	}
	return cfg, nil
}

func memoryQueueProjects() (map[string]string, error) {
	projects, err := activeAgentProjectSummaries()
	names := map[string]string{}
	for _, project := range projects {
		if known := names[project.ID]; known == "" || project.Name < known {
			names[project.ID] = project.Name
		}
	}
	return names, err
}

func completedChats(ctx context.Context, cfg *config.Root, chats []chatstore.Digest) ([]chatstore.Digest, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	marks := map[string]map[string]completionMark{}
	for _, chat := range chats {
		if marks[chat.Project] != nil {
			continue
		}
		if marks[chat.Project], err = readCompletionMarks(ctx, home, chat.Project); err != nil {
			return nil, err
		}
	}
	now := time.Now()
	return slices.DeleteFunc(slices.Clone(chats), func(chat chatstore.Digest) bool {
		return !chatCompleted(chat.Session, marks[chat.Project], now, cfg.ChatCompletionAge())
	}), nil
}
