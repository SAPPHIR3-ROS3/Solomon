package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
)

const memoriesPath = "/__solomon/memories"

func RegisterMemories(mux *http.ServeMux) {
	handle := func(pattern string, run func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if !interfaceRequest(r) {
				writeAPIError(w, http.StatusForbidden, errors.New("memories are available only from the Solomon interface"))
				return
			}
			result, err := run(r.Context(), w, r)
			if err != nil {
				writeAPIError(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, result)
		})
	}
	all := memory.Scope{AllProjects: true}
	handle("GET "+memoriesPath, func(ctx context.Context, _ http.ResponseWriter, r *http.Request) (any, error) {
		if text := r.URL.Query().Get("query"); text != "" {
			return memory.Recall(ctx, all, memory.Query{Text: text, Limit: 50})
		}
		return memory.Browse(ctx)
	})
	handle("GET "+memoriesPath+"/progress", func(ctx context.Context, _ http.ResponseWriter, _ *http.Request) (any, error) {
		return capture.ReadStatus(ctx)
	})
	handle("POST "+memoriesPath+"/import", func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
		var req memory.ImportRequest
		if err := decodeJSONBody(w, r, &req, 1<<20); err != nil {
			return nil, err
		}
		return memory.Import(ctx, req)
	})
	handle("POST "+memoriesPath+"/obsidian", func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct{ Mode, Dir string }
		if err := decodeJSONBody(w, r, &req, 8192); err != nil {
			return nil, err
		}
		return memory.Obsidian(ctx, req.Mode, req.Dir)
	})
	handle("POST "+memoriesPath+"/progress", func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
		var request struct {
			ReadNow int `json:"read_now"`
		}
		if err := decodeJSONBody(w, r, &request, 1024); err != nil {
			return nil, err
		}
		return capture.ReadNow(ctx, request.ReadNow)
	})
	handle("GET "+memoriesPath+"/{id}", func(ctx context.Context, _ http.ResponseWriter, r *http.Request) (any, error) {
		return openMemory(ctx, r.PathValue("id"))
	})
	handle("PATCH "+memoriesPath+"/{id}", func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
		var request struct {
			Kind       string `json:"kind"`
			Text       string `json:"text"`
			Keywords   string `json:"keywords"`
			Wing       string `json:"wing"`
			Room       string `json:"room"`
			Everywhere bool   `json:"everywhere"`
		}
		if err := decodeJSONBody(w, r, &request, 16384); err != nil {
			return nil, err
		}
		return memory.Edit(ctx, r.PathValue("id"), memory.Entry{Kind: request.Kind, Text: request.Text, Keywords: request.Keywords, Wing: request.Wing, Room: request.Room, Everywhere: request.Everywhere})
	})
	handle("DELETE "+memoriesPath+"/{id}", func(ctx context.Context, _ http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, memory.Forget(ctx, all, r.PathValue("id"))
	})
	handle("POST "+memoriesPath+"/{id}/approve", func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
		var request struct {
			Text string `json:"text"`
		}
		if err := decodeJSONBody(w, r, &request, 16384); err != nil {
			return nil, err
		}
		if request.Text == "" {
			return nil, errors.New("text of the rule to approve is required")
		}
		return memory.Approve(ctx, r.PathValue("id"), request.Text)
	})
	handle("POST "+memoriesPath+"/{id}/restore", func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
		var request struct {
			Position *int `json:"position"`
		}
		if err := decodeJSONBody(w, r, &request, 1024); err != nil {
			return nil, err
		}
		if request.Position == nil || *request.Position < 0 {
			return nil, errors.New("position of the version to restore is required")
		}
		return memory.Restore(ctx, r.PathValue("id"), *request.Position)
	})
}

type memorySource struct {
	memory.ChatKey
	Title string `json:"title"`
}

type memoryPage struct {
	*memory.Page
	Sources []memorySource `json:"sources,omitempty"`
}

func openMemory(ctx context.Context, id string) (memoryPage, error) {
	page, err := memory.Open(ctx, id)
	if err != nil {
		return memoryPage{}, err
	}
	result := memoryPage{Page: page}
	for _, chat := range page.Sources {
		title, err := chatstore.Title(ctx, chat.Project, chat.Chat)
		if err != nil {
			return result, err
		}
		result.Sources = append(result.Sources, memorySource{ChatKey: chat, Title: title})
	}
	return result, nil
}
