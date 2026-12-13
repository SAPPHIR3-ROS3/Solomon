package tooloutput

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type Meta struct {
	SessionID  string
	ToolCallID string
	ToolName   string
}

type Service struct {
	projectHex     string
	limits         Limits
	spillGenerated bool
	spills         map[string]map[string]os.FileInfo
	mu             sync.Mutex
}

func (s *Service) recordSpill(sessionID, path string) {
	if sessionID == "" || path == "" {
		return
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.spills == nil {
		s.spills = make(map[string]map[string]os.FileInfo)
	}
	if s.spills[sessionID] == nil {
		s.spills[sessionID] = make(map[string]os.FileInfo)
	}
	s.spills[sessionID][path] = info
}

func (s *Service) OpenSpill(sessionID, path string) (*os.File, error) {
	path = filepath.Clean(path)
	s.mu.Lock()
	expected := s.spills[sessionID][path]
	s.mu.Unlock()
	if expected == nil {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, expected) {
		f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

func NewService(projectHex string, limits Limits) *Service {
	return &Service{projectHex: projectHex, limits: limits}
}

func (s *Service) Limits() Limits {
	if s == nil {
		return DefaultLimits()
	}
	return s.limits
}

func (s *Service) MarkSpillGenerated() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.spillGenerated = true
	s.mu.Unlock()
}

func (s *Service) SpillGenerated() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.spillGenerated
}

func (s *Service) Close(othersActive bool) error {
	if s == nil {
		return nil
	}
	return CloseProjectTemp(s.projectHex, othersActive, s.SpillGenerated())
}

func (s *Service) Apply(v any, meta Meta) any {
	if s == nil || v == nil {
		return v
	}
	if m, ok := v.(map[string]any); ok {
		if field, ok := toolPrimaryTextField[meta.ToolName]; ok {
			if updated, changed := truncatePrimaryTextField(m, meta.ToolName, field, s.limits, meta, s.projectHex); changed {
				s.MarkSpillGenerated()
				path, _ := updated["spill_path"].(string)
				s.recordSpill(meta.SessionID, path)
				return updated
			}
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool output marshal failed", logging.LogOptions{Params: map[string]any{"tool": meta.ToolName, "err": err.Error()}})
		return v
	}
	text := string(b)
	if !exceedsLimits(text, s.limits) {
		return v
	}
	spillPath, err := writeSpill(s.projectHex, meta.SessionID, meta.ToolCallID, meta.ToolName, b)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool output spill failed", logging.LogOptions{Params: map[string]any{"tool": meta.ToolName, "session": meta.SessionID, "err": err.Error()}})
	} else {
		s.MarkSpillGenerated()
		s.recordSpill(meta.SessionID, spillPath)
	}
	out := truncatedResult(spillPath, err)
	if m, ok := v.(map[string]any); ok && meta.ToolName == "orchestrate" {
		if failed, ok := m["failed_sdk_calls"].(int); ok {
			out["failed_sdk_calls"] = failed
		}
		if sdkError, ok := m["sdk_error"].(string); ok {
			out["sdk_error"] = strings.ToValidUTF8(sdkError[:min(len(sdkError), 512)], "�")
		}
	}
	return out
}

var (
	startupMu   sync.Mutex
	startupRefs int
)

func Startup(pid int) error {
	startupMu.Lock()
	defer startupMu.Unlock()
	if startupRefs == 0 {
		if err := RegisterInstance(pid); err != nil {
			return err
		}
	}
	startupRefs++
	return nil
}

func Shutdown(pid int, projectHex string, svc *Service) error {
	startupMu.Lock()
	defer startupMu.Unlock()
	if startupRefs > 0 {
		startupRefs--
	}
	othersActive := ActiveOtherInstances(pid) > 0 || startupRefs > 0
	if svc != nil {
		if err := svc.Close(othersActive); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "tool output service close failed", logging.LogOptions{Params: map[string]any{"project": projectHex, "err": err.Error()}})
		}
	} else if projectHex != "" {
		if err := CloseProjectTemp(projectHex, othersActive, false); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "tool output temp cleanup failed", logging.LogOptions{Params: map[string]any{"project": projectHex, "err": err.Error()}})
		}
	}
	if startupRefs > 0 {
		return nil
	}
	return UnregisterInstance(pid)
}

func CurrentPID() int {
	return os.Getpid()
}
