package tools

import (
	"encoding/json"
	"fmt"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/plan"
)

func signatureAddTodo(name, todo, intent string) {}
func signatureTodoList(intent string)            {}
func signatureCheckTodo(sha1, intent string)     {}
func signatureRemoveTodo(sha1, intent string)    {}

type addTodoArgs struct {
	Name string `json:"name"`
	Todo string `json:"todo"`
}

type planNameArgs struct {
	Name string `json:"name"`
}

type shaArgs struct {
	SHA1 string `json:"sha1"`
}

var addTodoDump = toolDump{"addTodo", "Append an open todo as the last line of the plan file.", signatureAddTodo}

var todoListDump = toolDump{"todoList", "List open todos for the active or named plan.", signatureTodoList}

var checkTodoDump = toolDump{"checkTodo", "Mark a todo done by SHA1.", signatureCheckTodo}

var removeTodoDump = toolDump{"removeTodo", "Remove a todo line by SHA1.", signatureRemoveTodo}

func execAddTodo(env *Env, raw json.RawMessage) (any, error) {
	var a addTodoArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	if a.Todo == "" {
		return nil, fmt.Errorf("todo is required")
	}
	p, err := planPath(env, a.Name)
	if err != nil {
		return nil, err
	}
	status, _, err := rewritePlanTodos(p, func(body string) (string, bool, error) {
		return plan.AppendTodoLine(body, a.Todo), true, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "sha": plan.TodoSHA(a.Todo), "status": status}, nil
}

func execTodoList(env *Env, raw json.RawMessage) (any, error) {
	var a planNameArgs
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &a)
	}
	p, err := planPath(env, a.Name)
	if err != nil {
		return nil, err
	}
	_, sec, _, err := plan.ReadFile(p)
	if err != nil {
		return nil, err
	}
	open := plan.OpenTodos(sec.Todo.Checklist)
	out := make(map[string]string, len(open))
	for _, it := range open {
		out[it.SHA] = it.Text
	}
	return map[string]any{
		"completed": len(sec.Todo.Checklist) - len(open),
		"count":     len(open),
		"total":     len(sec.Todo.Checklist),
		"todos":     out,
	}, nil
}

func execCheckTodo(env *Env, raw json.RawMessage) (any, error) {
	return execTodoBySHA(env, raw, plan.ReplaceTodoChecked)
}

func execRemoveTodo(env *Env, raw json.RawMessage) (any, error) {
	return execTodoBySHA(env, raw, plan.RemoveTodoLine)
}

func execTodoBySHA(env *Env, raw json.RawMessage, edit func(body, sha string) (string, bool, error)) (any, error) {
	var a shaArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	if a.SHA1 == "" {
		return nil, fmt.Errorf("sha1 is required")
	}
	notFound := map[string]any{"ok": false, "reason": "sha not found"}
	p, err := findPlanByTodoSHA(env, a.SHA1)
	if err != nil {
		return notFound, nil
	}
	status, ok, err := rewritePlanTodos(p, func(body string) (string, bool, error) { return edit(body, a.SHA1) })
	if err != nil {
		return nil, err
	}
	if !ok {
		return notFound, nil
	}
	return map[string]any{"ok": true, "status": status}, nil
}

// rewritePlanTodos edits the plan body and recomputes its status from the todo checklist.
func rewritePlanTodos(path string, edit func(body string) (string, bool, error)) (string, bool, error) {
	b, err := readPlanBytes(path)
	if err != nil {
		return "", false, err
	}
	meta, body, err := plan.ParseDocument(b)
	if err != nil {
		return "", false, err
	}
	newBody, ok, err := edit(string(body))
	if err != nil || !ok {
		return "", ok, err
	}
	meta.Status = plan.StatusFromItems(plan.ParseSections([]byte(newBody)).Todo.Checklist)
	doc, err := plan.WriteDocument(meta, []byte(newBody))
	if err != nil {
		return "", false, err
	}
	return meta.Status, true, writePlanBytes(path, doc)
}
