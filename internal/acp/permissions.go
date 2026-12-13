package acp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
)

type PermissionOption struct {
	ID   string `json:"optionId"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type permissionRequesterKey struct{}
type permissionRequester func(context.Context, Update, []PermissionOption) (string, error)

func RequestPermission(ctx context.Context, call Update, options []PermissionOption) (string, error) {
	request, ok := ctx.Value(permissionRequesterKey{}).(permissionRequester)
	if !ok {
		return "", fmt.Errorf("ACP permission requests require an active prompt")
	}
	return request(ctx, call, options)
}

func (s *Server) withPermissionRequester(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, permissionRequesterKey{}, permissionRequester(func(ctx context.Context, call Update, options []PermissionOption) (string, error) {
		return s.requestPermission(ctx, sessionID, call, options)
	}))
}

func (s *Server) requestPermission(ctx context.Context, sessionID string, call Update, options []PermissionOption) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	id := "permission-" + rand.Text()
	reply := make(chan request, 1)
	s.permissionMu.Lock()
	if s.permissions == nil {
		s.permissions = make(map[string]chan request)
	}
	s.permissions[id] = reply
	s.permissionMu.Unlock()
	defer func() {
		s.permissionMu.Lock()
		delete(s.permissions, id)
		s.permissionMu.Unlock()
	}()
	s.send(map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "session/request_permission",
		"params": map[string]any{"sessionId": sessionID, "toolCall": call, "options": options},
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-reply:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(r.Error) != 0 || len(r.Result) == 0 {
			return "", fmt.Errorf("ACP client could not request permission")
		}
		var result struct {
			Outcome struct {
				Kind string `json:"outcome"`
				ID   string `json:"optionId"`
			} `json:"outcome"`
		}
		if json.Unmarshal(r.Result, &result) != nil || result.Outcome.Kind != "selected" {
			return "", fmt.Errorf("ACP client did not approve the request")
		}
		for _, option := range options {
			if option.ID == result.Outcome.ID {
				return option.ID, nil
			}
		}
		return "", fmt.Errorf("ACP client returned an unknown permission option")
	}
}

func (s *Server) receivePermission(r request) {
	var id string
	if json.Unmarshal(r.ID, &id) != nil {
		return
	}
	s.permissionMu.Lock()
	defer s.permissionMu.Unlock()
	if reply, ok := s.permissions[id]; ok {
		delete(s.permissions, id)
		reply <- r
	}
}
