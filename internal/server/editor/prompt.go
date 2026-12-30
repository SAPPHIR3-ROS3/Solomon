package editor

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func (r *runner) Prompt(ctx context.Context, text string, emit func(acp.Update)) error {
	defer r.host.Working()()
	r.runtime.LastFinishReason = ""
	r.emit = emit
	defer func() { r.emit = nil }()
	r.applyAccess()
	r.runtime.EventSink = &sink{emit: emit, plan: r.emitPlan}
	r.runtime.ApproveWeb = r.host.Web.ApproverWithPrompt(r.runtime.ProjHex+"\x00"+r.runtime.Session.ID, func(ctx context.Context, pending webaccess.Pending) (string, error) {
		allow := acp.PermissionOption{ID: "once", Name: "Allow once", Kind: "allow_once"}
		if pending.Mode == "ask-new-links" && pending.Reusable {
			allow = acp.PermissionOption{ID: "link", Name: "Allow this URL", Kind: "allow_always"}
		}
		return acp.RequestPermission(ctx, acp.Update{
			"toolCallId": "web-" + pending.ID, "title": pending.Intent,
			"kind": "other", "status": "pending", "rawInput": pending.Request,
		}, []acp.PermissionOption{allow, {ID: "deny", Name: "Deny", Kind: "reject_once"}})
	})
	chatsOfAllProjects := r.host.Web.UsageApproverWithPrompt(r.runtime.ProjHex+"\x00"+r.runtime.Session.ID, func(ctx context.Context, pending webaccess.Pending) (string, error) {
		kind, options := "other", []acp.PermissionOption{{ID: "once", Name: "Allow once", Kind: "allow_once"}}
		if pending.Reusable {
			kind = "read"
			options = append(options,
				acp.PermissionOption{ID: "all-chats-here", Name: "Allow for this chat", Kind: "allow_always"},
				acp.PermissionOption{ID: "all-chats", Name: "Always allow", Kind: "allow_always"})
		}
		return acp.RequestPermission(ctx, acp.Update{
			"toolCallId": pending.ToolCallID, "title": pending.Intent + "\n" + pending.Summary,
			"kind": kind, "status": "pending", "rawInput": pending.Arguments,
		}, append(options, acp.PermissionOption{ID: "deny", Name: "Deny", Kind: "reject_once"}))
	})
	r.runtime.ApproveUsage = func(ctx context.Context, req usage.Request) error {
		if req.AllChats {
			return chatsOfAllProjects(ctx, req)
		}
		title := "Allow sandbox action: " + req.Tool
		if req.Host {
			title = "Allow host execution: " + req.Tool
		}
		if intent, ok := tooling.ToolIntent(req.Arguments); ok {
			title = intent
		}
		action, err := acp.RequestPermission(ctx, acp.Update{
			"toolCallId": req.ToolCallID, "title": title, "kind": "other",
			"status": "pending", "rawInput": req.Arguments,
		}, []acp.PermissionOption{{ID: "once", Name: "Allow once", Kind: "allow_once"}, {ID: "deny", Name: "Deny", Kind: "reject_once"}})
		if err != nil {
			return err
		}
		if action != "once" {
			return fmt.Errorf("Usage action denied")
		}
		return nil
	}
	if slash.IsCommand(text) {
		return r.runCommand(ctx, text)
	}
	return r.runtime.RunPromptOnce(ctx, text)
}

func (r *runner) PromptContent(ctx context.Context, blocks []acp.Content, emit func(acp.Update)) error {
	var parts []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			parts = append(parts, b.Text)
		case "resource_link":
			parts = append(parts, fmt.Sprintf("Resource %s: %s", b.Name, b.URI))
		case "resource":
			resource := b.Resource
			text := resource.Text
			if resource.Blob != "" {
				data, err := base64.StdEncoding.DecodeString(resource.Blob)
				if err != nil {
					return fmt.Errorf("invalid embedded resource: %w", err)
				}
				if strings.HasPrefix(resource.MimeType, "text/") && utf8.Valid(data) {
					text = string(data)
				} else {
					path, err := saveAttachment(data, ".bin")
					if err != nil {
						return err
					}
					text = "Binary attachment saved at " + path
				}
			}
			parts = append(parts, fmt.Sprintf("Resource %s:\n%s", resource.URI, text))
		case "image":
			data, err := base64.StdEncoding.DecodeString(b.Data)
			if err != nil {
				return fmt.Errorf("invalid image: %w", err)
			}

			ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif"}[b.MimeType]
			if ext == "" {
				return fmt.Errorf("unsupported image MIME type: %s", b.MimeType)
			}
			path, err := saveAttachment(data, ext)
			if err != nil {
				return err
			}

			sess := r.runtime.Session
			seq := sess.ImageSeq
			sess.ImageSeq++
			if sess.ImageFiles == nil {
				sess.ImageFiles = map[int]string{}
			}
			sess.ImageFiles[seq] = path
			parts = append(parts, llm.ImagePlaceholder(seq, path))
		}
	}

	if opts, ok := r.Configuration()["configOptions"]; ok {
		emit(acp.Update{"sessionUpdate": "config_option_update", "configOptions": opts})
	}
	return r.Prompt(ctx, strings.Join(parts, "\n"), emit)
}

func saveAttachment(data []byte, ext string) (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "acp", "attachments")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "attachment-*"+ext)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err = f.Write(data); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err = f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}
