package test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/run"
)

type echoPathCaller struct{}

func (echoPathCaller) Call(_ context.Context, _ string, args json.RawMessage) (json.RawMessage, error) {
	var file struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(args, &file); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"content": "content of " + file.Path})
}

func TestScriptMemoryIsReclaimed(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"calls": `
	var texts []string
	for i := range 250 {
		text, err := sdk.ReadFile(fmt.Sprint(i), "read a file")
		if err != nil {
			panic(err)
		}
		texts = append(texts, text)
	}
	for i, text := range texts {
		if text != fmt.Sprint("content of ", i) {
			panic(text)
		}
	}`,
		"garbage": `
	discard(1500)`,
		"branch": `
	results, err := sdk.Parallel(1, func(int) (int, error) {
		discard(1500)
		return 1, nil
	})
	if err != nil || results[0].Err != nil {
		panic(fmt.Sprint(err, results))
	}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			output, err := runScript(t, echoPathCaller{}, run.Config{}, `package main

import (
	"fmt"
	"sdk"
)

var _ = sdk.Stat
var kept []byte

func discard(megabytes int) {
	for range megabytes {
		kept = make([]byte, 1<<20)
	}
}

func main() {`+body+`
	fmt.Print("done")
}
`)
			if err != nil {
				t.Fatalf("%.300s", err)
			}
			if output != "done" {
				t.Fatalf("output=%q", output)
			}
		})
	}
}
