package webaccess

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/fifolock"
)

type Pending struct {
	Request
	ID    string `json:"id"`
	Mode  string `json:"mode"`
	reply chan bool
	done  chan struct{}
	ctx   context.Context
}

type Broker struct {
	mu      sync.Mutex
	pending map[string][]Pending
	prompts fifolock.Mutex
}

var ErrDenied = errors.New("web request denied")

func (b *Broker) Approver(chat string) Approver {
	return func(ctx context.Context, req Request, mode string) error {
		return b.approve(ctx, chat, req, mode, nil)
	}
}

func (b *Broker) ApproverWithPrompt(chat string, prompt func(context.Context, Pending) (string, error)) Approver {
	return func(ctx context.Context, req Request, mode string) error {
		return b.approve(ctx, chat, req, mode, prompt)
	}
}

func (b *Broker) approve(ctx context.Context, chat string, req Request, mode string, prompt func(context.Context, Pending) (string, error)) error {
	b.mu.Lock()
	if req.Reusable && (mode == "ask-new-links" || (mode == "usage" && (req.Command != "" || req.AllChats))) {
		grants, err := readGrants()
		if err != nil {
			b.mu.Unlock()
			return err
		}
		if grantsAllow(grants, chat, req) {
			b.mu.Unlock()
			return nil
		}
	}
	if strings.TrimSpace(req.Intent) == "" {
		req.Intent, _ = ctx.Value(intentKey{}).(string)
	}
	if req.Intent == "" {
		req.Intent = "Request web access"
		if req.Kind == "usage" {
			req.Intent = "Run " + req.Tool
		}
	}
	req.Background = inBackground(ctx)
	pending := Pending{Request: req, ID: rand.Text(), Mode: mode, reply: make(chan bool, 1), done: make(chan struct{}), ctx: ctx}
	if b.pending == nil {
		b.pending = make(map[string][]Pending)
	}
	// Record the wait first: once the request is visible, it can be reported or answered.
	settle := recordWait(ctx, req, mode)
	b.pending[chat] = append(b.pending[chat], pending)
	b.mu.Unlock()
	defer approvalwait.Begin(ctx)()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.pending[chat] = slices.DeleteFunc(b.pending[chat], func(p Pending) bool { return p.ID == pending.ID })
		if len(b.pending[chat]) == 0 {
			delete(b.pending, chat)
		}
	}()
	if prompt != nil {
		if err := b.promptInTurn(ctx, chat, pending, prompt); err != nil {
			settle(waitEnded)
			return err
		}
	}
	select {
	case <-ctx.Done():
		settle(waitEnded)
		return unanswered(req, ctx.Err())
	case allowed := <-pending.reply:
		if !allowed {
			settle(waitDenied)
			return denied(req)
		}
		settle(waitAllowed)
		return ctx.Err()
	}
}

func grantsAllow(grants []Grant, chat string, req Request) bool {
	return slices.ContainsFunc(grants, func(grant Grant) bool {
		return (grant.Chat == "" || grant.Chat == chat) && grant.Matches(req)
	})
}

func (b *Broker) isGranted(chat string, req Request) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	grants, err := readGrants()
	return err == nil && grantsAllow(grants, chat, req)
}

func (b *Broker) Pending(chat string) []Pending {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(b.pending[chat]), func(p Pending) bool { return p.ctx.Err() != nil })
}

func (b *Broker) PendingChats() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	chats := make([]string, 0, len(b.pending))
	for chat, requests := range b.pending {
		if slices.ContainsFunc(requests, func(p Pending) bool { return p.ctx.Err() == nil }) {
			chats = append(chats, chat)
		}
	}
	slices.Sort(chats)
	return chats
}

func (b *Broker) Decide(chat, id, action, section string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	entries := b.pending[chat]
	index := slices.IndexFunc(entries, func(p Pending) bool { return p.ID == id })
	if index < 0 || entries[index].ctx.Err() != nil {
		return fmt.Errorf("web request is no longer pending")
	}
	pending := entries[index]
	if action != "deny" && pending.Mode != "usage" {
		if _, err := agentpermissions.Active().ResolveWebAccess(pending.Mode); err != nil {
			return err
		}
	}
	if pending.Mode == "usage" && action != "once" && action != "deny" && !usageGrantAction(pending, action) {
		return fmt.Errorf("Usage requires an exact single-action decision")
	}
	var grant Grant
	switch action {
	case "deny":
	case "command-link", "command", "all-chats", "all-chats-here":
		grant = Grant{URL: pending.URL, Command: pending.Command, Host: pending.Host, AllChats: pending.AllChats}
		if action == "all-chats-here" {
			grant.Chat = chat
		}
		if err := updateGrants(pending.ctx, func(grants []Grant) ([]Grant, bool) {
			if slices.Contains(grants, grant) {
				return grants, false
			}
			return append(grants, grant), true
		}); err != nil {
			return err
		}
	case "once":
		if pending.Mode == "ask-new-links" && pending.Reusable {
			return fmt.Errorf("choose a link or section approval")
		}
	case "link", "section", "chat-section":
		if pending.Mode != "ask-new-links" || !pending.Reusable {
			return fmt.Errorf("approval scope is unavailable")
		}
		grant = Grant{URL: pending.URL, Command: pending.Command}
		if action != "link" {
			if !slices.Contains(pending.Sections, section) {
				return fmt.Errorf("section does not cover the requested URL")
			}
			grant = Grant{URL: section, Section: true, Command: pending.Command}
		}
		if action == "chat-section" {
			grant.Chat = chat
		}
		if err := updateGrants(pending.ctx, func(grants []Grant) ([]Grant, bool) {
			if slices.Contains(grants, grant) {
				return grants, false
			}
			return append(grants, grant), true
		}); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown web approval action")
	}
	b.pending[chat] = slices.Delete(entries, index, index+1)
	pending.resolve(action != "deny")
	b.pending[chat] = slices.DeleteFunc(b.pending[chat], func(request Pending) bool {
		if request.ctx.Err() != nil || !sameAction(pending, request) {
			return false
		}
		request.resolve(action != "deny")
		return true
	})
	if len(b.pending[chat]) == 0 {
		delete(b.pending, chat)
	}
	if grant != (Grant{}) {
		for key, requests := range b.pending {
			if grant.Chat != "" && grant.Chat != key {
				continue
			}
			b.pending[key] = slices.DeleteFunc(requests, func(request Pending) bool {
				if (request.Mode != "ask-new-links" && request.Mode != "usage") || request.ctx.Err() != nil || !grant.Matches(request.Request) {
					return false
				}
				request.resolve(true)
				return true
			})
		}
	}
	return nil
}

func (b *Broker) Grants() ([]Grant, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	grants, err := readGrants()
	return slices.DeleteFunc(grants, func(grant Grant) bool { return grant.Chat != "" }), err
}

func (b *Broker) Revoke(grant Grant) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	grant.Chat = ""
	return revokeGrants(func(saved Grant) bool { return saved == grant })
}

func (b *Broker) ForgetChat(chat string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return revokeGrants(func(grant Grant) bool { return grant.Chat == chat })
}

func revokeGrants(match func(Grant) bool) error {
	return updateGrants(context.Background(), func(grants []Grant) ([]Grant, bool) {
		remaining := slices.DeleteFunc(grants, match)
		return remaining, len(remaining) != len(grants)
	})
}

func usageGrantAction(pending Pending, action string) bool {
	if pending.AllChats {
		return pending.Reusable && (action == "all-chats" || action == "all-chats-here")
	}
	if pending.Command == "" || !pending.Reusable {
		return false
	}
	return (action == "command-link" && pending.URL != "") || (action == "command" && pending.URL == "")
}
