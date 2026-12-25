package staging

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type Baseline struct {
	Missing bool        `json:"missing,omitempty"`
	Blob    string      `json:"blob,omitempty"`
	Mode    os.FileMode `json:"mode,omitempty"`
}

type Op struct {
	CpSeq    int         `json:"cp_seq"`
	Branch   *string     `json:"branch,omitempty"`
	Kind     string      `json:"kind"`
	Path     string      `json:"path"`
	RenameTo string      `json:"rename_to,omitempty"`
	Blob     string      `json:"blob,omitempty"`
	Mode     os.FileMode `json:"mode,omitempty"`
	Base     bool        `json:"base,omitempty"`
	Hidden   bool        `json:"hidden,omitempty"`
}

type Store struct {
	Dir       string              `json:"-"`
	Baselines map[string]Baseline `json:"baselines"`
	Ops       []Op                `json:"ops"`
	Epoch     *int                `json:"epoch,omitempty"`
}

func Load(dir string) (*Store, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, os.ErrInvalid
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging mkdir failed", logging.LogOptions{Params: map[string]any{"dir": dir, "err": err.Error()}})
		return nil, err
	}
	meta := filepath.Join(dir, "staging.json")
	b, err := os.ReadFile(meta)
	if err != nil {
		if os.IsNotExist(err) {
			return &Store{Dir: dir, Baselines: make(map[string]Baseline)}, nil
		}
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging read failed", logging.LogOptions{Params: map[string]any{"path": meta, "err": err.Error()}})
		return nil, err
	}
	var s Store
	if err := json.Unmarshal(b, &s); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging unmarshal failed", logging.LogOptions{Params: map[string]any{"path": meta, "err": err.Error()}})
		return nil, err
	}
	s.Dir = dir
	if s.Baselines == nil {
		s.Baselines = make(map[string]Baseline)
	}
	return &s, nil
}

func (s *Store) Save() error {
	if s == nil {
		return nil
	}
	meta := filepath.Join(s.Dir, "staging.json")
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging marshal failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return err
	}
	tmp := meta + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging write temp failed", logging.LogOptions{Params: map[string]any{"path": tmp, "err": err.Error()}})
		return err
	}
	if err := os.Rename(tmp, meta); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging rename failed", logging.LogOptions{Params: map[string]any{"path": meta, "err": err.Error()}})
		return err
	}
	return nil
}

func (s *Store) RecordBefore(absPath string) error {
	if s == nil {
		return nil
	}
	if _, ok := s.Baselines[filepath.Clean(absPath)]; ok {
		return nil
	}
	b, err := os.ReadFile(absPath)
	if os.IsNotExist(err) {
		return s.RecordBaseline(absPath, nil, 0)
	}
	if err != nil {
		return err
	}
	return s.RecordBaseline(absPath, b, fileMode(absPath))
}

func (s *Store) RecordBaseline(absPath string, content []byte, mode os.FileMode) error {
	if s == nil {
		return nil
	}
	absPath = filepath.Clean(absPath)
	if _, ok := s.Baselines[absPath]; ok {
		return nil
	}
	if mode == 0 {
		s.Baselines[absPath] = Baseline{Missing: true}
		return s.Save()
	}
	blob, err := s.writeBlob(content)
	if err != nil {
		return err
	}
	s.Baselines[absPath] = Baseline{Blob: blob, Mode: mode}
	return s.Save()
}

func fileMode(path string) os.FileMode {
	info, err := os.Stat(path)
	if err != nil {
		return 0o600
	}
	return info.Mode().Perm() | 0o200
}

func (s *Store) RecordOp(cpSeq int, branch, kind, absPath, renameTo string, content []byte) error {
	if s == nil {
		return nil
	}
	absPath = filepath.Clean(absPath)
	if renameTo != "" {
		renameTo = filepath.Clean(renameTo)
	}
	op := Op{CpSeq: cpSeq, Branch: &branch, Kind: kind, Path: absPath, RenameTo: renameTo}
	if content != nil {
		blob, err := s.writeBlob(content)
		if err != nil {
			return err
		}
		op.Blob, op.Mode = blob, fileMode(absPath)
	}
	s.Ops = append(s.Ops, op)
	return s.Save()
}

func (s *Store) writeBlob(data []byte) (string, error) {
	name := filepath.Join(s.Dir, "blobs", randomBlobName())
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(s.Dir, name)
	if err != nil {
		return name, nil
	}
	return rel, nil
}

func (s *Store) readBlob(rel string) ([]byte, error) {
	if rel == "" {
		return nil, nil
	}
	return os.ReadFile(filepath.Join(s.Dir, rel))
}

func randomBlobName() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return filepath.Join("blobs", hex.EncodeToString(b[:])+".bin")
}

func (s *Store) EnterEpoch(epoch int) error {
	if s == nil || s.Epoch != nil && *s.Epoch == epoch {
		return nil
	}
	s.Epoch = &epoch
	if epoch > 0 {
		s.Ops = slices.DeleteFunc(s.Ops, func(op Op) bool { return op.Hidden })
		for i := range s.Ops {
			s.Ops[i].Base = true
		}
		s.dropUnusedBaselines()
	}
	return s.Save()
}

func (s *Store) Prune(keep func(Op) bool) error {
	if s == nil {
		return nil
	}
	s.Ops = slices.DeleteFunc(s.Ops, func(op Op) bool { return !op.Base && !keep(op) })
	s.dropUnusedBaselines()
	return s.Save()
}

func (s *Store) dropUnusedBaselines() {
	maps.DeleteFunc(s.Baselines, func(path string, _ Baseline) bool {
		return !slices.ContainsFunc(s.Ops, func(op Op) bool { return op.Path == path || op.RenameTo == path })
	})
}
