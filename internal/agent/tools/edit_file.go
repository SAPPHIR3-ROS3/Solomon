package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"

	"github.com/openai/openai-go/v2"
)

func signatureEditFile(path, oldString, newString string) {}

func signatureEditFileDelete(path string, delete bool) {}

func signatureEditFileRename(path, renameTo string) {}

type editArgs struct {
	Path      string `json:"path"`
	OldString string `json:"oldString"`
	NewString string `json:"newString"`
	Intent    string `json:"intent"`
	Delete    bool   `json:"delete,omitempty"`
	RenameTo  string `json:"renameTo,omitempty"`
}

func editFileOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("editFile", "Replace oldString once with newString; use empty oldString to create or overwrite; set delete=true with empty oldString and newString to remove the file at path; set renameTo to move or rename path.", map[string]any{
		"path":      map[string]any{"type": "string", "description": "Path relative to project root"},
		"oldString": map[string]any{"type": "string", "description": "Substring to replace once; empty means create/overwrite when delete is false; must be empty when delete is true or renameTo is set"},
		"newString": map[string]any{"type": "string", "description": "New content or replacement text; must be empty when delete is true or renameTo is set"},
		"delete":    map[string]any{"type": "boolean", "description": "When true, deletes the file at path; oldString and newString must be empty"},
		"renameTo":  map[string]any{"type": "string", "description": "When set, renames or moves path to renameTo; oldString, newString must be empty and delete must be false"},
		"intent":    map[string]any{"type": "string", "description": "Brief phrase describing the purpose of this edit, deletion, or rename"},
	}, []string{"path", "intent"})
}

func appendEditFileDump(b *dumpBuilder) error {
	sig, err := tooling.FuncSignature(signatureEditFile)
	if err != nil {
		return err
	}
	delSig, err := tooling.FuncSignature(signatureEditFileDelete)
	if err != nil {
		return err
	}
	renSig, err := tooling.FuncSignature(signatureEditFileRename)
	if err != nil {
		return err
	}
	b.addBlock(
		"editFile",
		"Replace oldString once with newString; use empty oldString to create or overwrite; use delete=true with empty oldString and newString to remove a file ("+delSig+"); use renameTo to move or rename path ("+renSig+"). Requires intent (brief purpose).",
		sig,
	)
	return nil
}

func stageBeforeEdit(env *Env, abs string) {
	if env != nil && env.CheckpointBeforeProjAbs != nil {
		env.CheckpointBeforeProjAbs(abs)
	}
}

func stageProjectPath(env *Env, path string) {
	if env != nil && env.CheckpointStageProjAbs != nil {
		env.CheckpointStageProjAbs(path)
	}
}

func stageAfterEdit(env *Env, kind, abs, renameTo string) {
	if env == nil || env.CheckpointRecordEdit == nil {
		return
	}
	var content []byte
	if kind != "delete" {
		readPath := abs
		if renameTo != "" {
			readPath = renameTo
		}
		if path, err := jailedPath(env, readPath); err == nil {
			content, _ = os.ReadFile(path)
		}
	}
	env.CheckpointRecordEdit(kind, abs, renameTo, content)
}

func execEditFile(env *Env, raw json.RawMessage) (any, error) {
	var a editArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawFields); err != nil {
		return nil, err
	}
	_, newStringProvided := rawFields["newString"]
	if strings.TrimSpace(a.Intent) == "" {
		return nil, fmt.Errorf("intent must be a non-empty brief phrase")
	}
	p, err := checkedMutationPath(env, a.Path)
	if err != nil {
		return nil, err
	}
	if env.ActivateInstructionsFromAbsPath != nil {
		env.ActivateInstructionsFromAbsPath(p)
	}
	if strings.TrimSpace(a.RenameTo) != "" {
		if a.Delete || a.OldString != "" || a.NewString != "" {
			return nil, fmt.Errorf("editFile rename requires empty oldString, newString, and delete=false")
		}
		dst, err := checkedMutationPath(env, a.RenameTo)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(dst); err == nil {
			return nil, fmt.Errorf("editFile rename: destination already exists")
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		stageBeforeEdit(env, p)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(p, dst); err != nil {
			if os.IsNotExist(err) {
				return map[string]any{"ok": false, "reason": "file not found"}, nil
			}
			return nil, err
		}
		stageAfterEdit(env, "rename", p, dst)
		stageProjectPath(env, p)
		stageProjectPath(env, dst)
		return map[string]any{"ok": true, "action": "renamed", "from": a.Path, "to": a.RenameTo, "intent": a.Intent}, nil
	}
	if a.Delete {
		if a.OldString != "" || a.NewString != "" {
			return nil, fmt.Errorf("editFile delete requires empty oldString and newString")
		}
		stageBeforeEdit(env, p)
		if err := os.Remove(p); err != nil {
			if os.IsNotExist(err) {
				return map[string]any{"ok": false, "reason": "file not found"}, nil
			}
			return nil, err
		}
		stageAfterEdit(env, "delete", p, "")
		stageProjectPath(env, p)
		return map[string]any{"ok": true, "action": "deleted", "intent": a.Intent}, nil
	}
	if a.OldString == "" && a.NewString == "" && !newStringProvided {
		return nil, fmt.Errorf("editFile refuses empty overwrite without an explicit newString")
	}
	stageBeforeEdit(env, p)
	if a.OldString == "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, []byte(a.NewString), 0o600); err != nil {
			return nil, err
		}
		stageAfterEdit(env, "create", p, "")
		stageProjectPath(env, p)
		return map[string]any{"ok": true, "action": "created_or_overwrite", "intent": a.Intent}, nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	s := string(b)
	if !strings.Contains(s, a.OldString) {
		return map[string]any{"ok": false, "reason": "oldString not found"}, nil
	}
	s = strings.Replace(s, a.OldString, a.NewString, 1)
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		return nil, err
	}
	stageAfterEdit(env, "patch", p, "")
	env.CheckpointStageProjAbs(p)
	return map[string]any{"ok": true, "action": "edited", "intent": a.Intent}, nil
}
