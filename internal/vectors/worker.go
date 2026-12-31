package vectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/embedding"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/localmodel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	WorkerCommand = "embedding-worker"
	idleTime      = 10 * time.Minute
	faithful      = 0.99
)

type request struct {
	Model   string `json:"model"`
	Threads int    `json:"threads"`
	Plain   bool   `json:"plain"`
	Text    string `json:"text"`
}

type reply struct {
	Vector []float32 `json:"vector"`
	Error  string    `json:"error,omitempty"`
}

type local struct {
	fetch     func(ctx context.Context, progress func(percent int)) error
	installed func() (string, error)
	reference func() reference

	mu     sync.Mutex
	worker *localmodel.Worker
	path   string
	plain  bool
	idle   *time.Timer
}

func (l *local) Model() string { return "embeddinggemma-2-q8-256-centered" }

func (l *local) Prepare(ctx context.Context, progress func(percent int)) error {
	if err := l.fetch(ctx, progress); err != nil {
		return err
	}
	_, err := l.embed(ctx, l.reference().Text)
	return err
}

func (l *local) Question(ctx context.Context, text string) ([]float32, error) {
	vector, err := l.embed(ctx, "task: search result | query: "+text)
	return centered(vector, l.reference().Question), err
}

func (l *local) Document(ctx context.Context, title, text string) ([]float32, error) {
	vector, err := l.embed(ctx, "title: "+title+" | text: "+text)
	return centered(vector, l.reference().Document), err
}

func centered(vector, common []float32) []float32 {
	for i := range vector {
		vector[i] -= common[i]
	}
	embedding.Unit(vector)
	return vector
}

func (l *local) embed(ctx context.Context, text string) ([]float32, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return localmodel.Contained(func(plain bool) ([]float32, error) {
		l.plain = l.plain || plain
		if err := l.start(ctx); err != nil {
			return nil, err
		}
		return l.ask(ctx, text)
	})
}

func (l *local) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.close()
}

func (l *local) close() {
	if l.worker != nil {
		_ = l.worker.Close()
		l.worker = nil
	}
}

func (l *local) start(ctx context.Context) (err error) {
	if l.worker != nil {
		return nil
	}
	if l.path, err = l.installed(); err != nil {
		return err
	}
	if l.worker, err = localmodel.Start(WorkerCommand); err != nil {
		return err
	}
	original := l.reference()
	vector, err := l.ask(ctx, original.Text)
	if err != nil {
		return err
	}
	if len(vector) != len(original.Vector) || neural.Dot(vector, original.Vector) < faithful {
		l.close()
		return &localmodel.CrashError{Worker: "embedding worker", Cause: errors.New("its vectors differ from those of the original model")}
	}
	return nil
}

func (l *local) ask(ctx context.Context, text string) ([]float32, error) {
	var answer reply
	if err := l.worker.Ask(ctx, request{Model: l.path, Threads: max(1, runtime.GOMAXPROCS(0)/2), Plain: l.plain, Text: text}, &answer); err != nil {
		l.worker = nil
		return nil, err
	}
	if l.idle == nil {
		l.idle = time.AfterFunc(idleTime, l.Stop)
	}
	l.idle.Reset(idleTime)
	if answer.Error != "" {
		l.close()
		return nil, errors.New(answer.Error)
	}
	return answer.Vector, nil
}

func Work(input io.Reader, output io.Writer) error {
	requests, replies := json.NewDecoder(input), json.NewEncoder(output)
	var model *embedding.Model
	for {
		var next request
		if err := requests.Decode(&next); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		var answer reply
		var err error
		if model == nil {
			if next.Plain {
				neural.DisableVectors()
			}
			if model, err = embedding.Load(next.Model); err != nil {
				err = fmt.Errorf("load the embedding model: %w", err)
			}
		}
		if err == nil {
			answer.Vector, err = model.Embed(context.Background(), next.Text, next.Threads)
		}
		if err != nil {
			answer.Error = err.Error()
		} else {
			answer.Vector = answer.Vector[:min(Size, len(answer.Vector))]
			embedding.Unit(answer.Vector)
		}
		if err := replies.Encode(answer); err != nil {
			return err
		}
	}
}
