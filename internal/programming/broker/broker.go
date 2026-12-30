package broker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
)

var sessions = session.NewPool()

func Close() { sessions.Close() }

func Leave(directory string) {
	if resolved, err := filepath.EvalSymlinks(directory); err == nil {
		directory = resolved
	}
	sessions.Stop(func(root string) bool {
		relative, err := filepath.Rel(directory, root)
		return err == nil && filepath.IsLocal(relative)
	})
}

func Query(ctx context.Context, request Request) Response {
	response, err := query(ctx, request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			err = fmt.Errorf("timed out after %d seconds; the server keeps running, so retry or raise timeoutSeconds: %w", request.TimeoutSeconds, err)
		}
		response.Error = err.Error()
	}
	return response
}

func Edit(ctx context.Context, root, id string, server programming.Server, language config.ProgrammingLanguage, deliver func(any) error) (*session.Editor, func(), error) {
	running, release, err := sessions.Acquire(ctx, session.Options{Root: root, Server: server, Language: language})
	if err != nil {
		return nil, nil, err
	}
	editor := running.Attach(id, deliver)
	return editor, func() { editor.Detach(); release() }, nil
}

func query(ctx context.Context, request Request) (Response, error) {
	if info, err := os.Stat(request.Root); err != nil || !info.IsDir() || !filepath.IsAbs(request.Root) {
		return Response{}, fmt.Errorf("%q is not a project directory", request.Root)
	}
	languages, err := config.ReadProgrammingLanguages()
	if err != nil {
		return Response{}, err
	}
	resolve := func(id string) (programming.Server, config.ProgrammingLanguage) {
		language, ok := languages[id]
		if !ok {
			language.Mode = "auto"
		}
		return programming.Resolve(id, language), language
	}
	if request.Action == "status" {
		return status(request, resolve), nil
	}
	if len(request.Paths) == 0 {
		return Response{}, fmt.Errorf("a source file is required")
	}
	if request.TimeoutSeconds < 1 {
		return Response{}, fmt.Errorf("timeoutSeconds must be positive")
	}
	server, language := resolve(request.Language)
	if !server.Available {
		return Response{ErrorCode: ServerUnavailable}, fmt.Errorf("no language server for %s: %s. The user can install one or configure it in Settings, Programming Languages", request.Language, server.Reason)
	}
	options := session.Options{
		Root: request.Root, Server: server, Language: language,
		Scope: request.Policy.scope(), Launch: request.Policy.launcher(),
	}
	commands := request.Action == "codeAction" && request.Apply
	running, release, err := sessions.Reuse(ctx, options, !commands)
	if err == nil && running == nil {
		if request.Policy.Managed && request.Policy.Level != "full" && !request.Approved {
			return Response{Approval: &Approval{Command: server.Command, Host: request.Policy.host()}}, nil
		}
		running, release, err = sessions.Acquire(ctx, options)
	}
	if err != nil {
		if request.Policy.Managed && request.Policy.Level == "ask" {
			err = fmt.Errorf("%w. Usage Ask first starts the server inside the sandbox, which sees only system directories and what the Files level allows", err)
		}
		return Response{}, err
	}
	defer release()
	limited, cancel := context.WithTimeout(ctx, time.Duration(request.TimeoutSeconds)*time.Second)
	defer cancel()
	response := Response{Server: running.Name()}
	documents, ready, err := running.Open(limited, request.Language, request.Paths...)
	if err != nil {
		return response, err
	}
	response.Incomplete = !ready
	for _, document := range documents {
		if document.Unsaved {
			response.Notes = append(response.Notes, filepath.Base(document.Path)+" has unsaved changes in the editor; the results refer to them.")
		}
	}
	err = run(limited, request, running, documents, &response)
	return response, err
}

func status(request Request, resolve func(string) (programming.Server, config.ProgrammingLanguage)) Response {
	running := map[string]bool{}
	for _, active := range sessions.Status(request.Root) {
		running[strings.Join(active.Command, "\x00")] = true
	}
	var response Response
	for _, id := range request.Languages {
		server, _ := resolve(id)
		response.Languages = append(response.Languages, Language{
			ID: id, Available: server.Available, Command: server.Command, Reason: server.Reason,
			Running: server.Available && running[strings.Join(server.Command, "\x00")],
		})
	}
	return response
}

func run(ctx context.Context, request Request, running *session.Session, documents []session.Document, response *Response) error {
	document, target := documents[0], request.Target
	var plan session.Plan
	var err error
	switch request.Action {
	case "definition", "declaration", "typeDefinition", "implementation", "references":
		response.Items, err = document.Locations(ctx, request.Action, target)
	case "incomingCalls", "outgoingCalls", "supertypes", "subtypes":
		response.Items, err = document.Hierarchy(ctx, request.Action, target)
	case "hover":
		response.Items, err = document.Hover(ctx, target)
	case "signature":
		response.Items, err = document.Signature(ctx, target)
	case "completion":
		response.Items, err = document.Completion(ctx, target)
	case "symbols":
		response.Items, err = document.Symbols(ctx)
	case "workspaceSymbols":
		response.Items, err = running.WorkspaceSymbols(ctx, request.Query)
	case "codeActions":
		response.Items, err = document.CodeActions(ctx, target, request.Kind)
	case "diagnostics":
		return diagnose(ctx, documents, response)
	case "rename":
		plan, err = document.Rename(ctx, target, request.NewName)
	case "format":
		plan, err = document.Format(ctx, target)
	case "codeAction":
		plan, err = document.CodeAction(ctx, target, request.Kind, request.Title, request.Apply)
	default:
		return fmt.Errorf("unknown action %q", request.Action)
	}
	if plan.Operations != nil || plan.Items != nil {
		response.Items, response.Operations = plan.Items, plan.Operations
	}
	return err
}

func diagnose(ctx context.Context, documents []session.Document, response *Response) error {
	for _, document := range documents {
		items, complete, note, err := document.Diagnostics(ctx)
		if err != nil {
			return err
		}
		response.Items = append(response.Items, items...)
		response.Incomplete = response.Incomplete || !complete
		if note != "" {
			response.Notes = append(response.Notes, note)
		}
	}
	return nil
}
