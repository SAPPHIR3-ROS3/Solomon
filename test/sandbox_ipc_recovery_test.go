package test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
)

func TestWorkerIPCKeepsDiagnosticsOutOfProtocol(t *testing.T) {
	wasm, err := compile.BuildWASM(compile.Options{Source: `package main
import "sdk"
func main() {
	if _, err := sdk.ReadFile("missing.txt", "read fixture"); err != nil { panic(err) }
}
`})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := parent.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for range 2 {
		result, err := client.Run(ctx, wasm, "agent", func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
			return nil, errors.New("fixture file unavailable")
		})
		if err != nil || !strings.Contains(result.Error, "fixture file unavailable") {
			t.Fatalf("run error = %v, sandbox error = %q", err, result.Error)
		}
	}
}

func TestWorkerIPCCancelsRunningWASM(t *testing.T) {
	wasm, err := compile.BuildWASM(compile.Options{Source: "package main\nfunc main() { for {} }"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := parent.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	if _, err := client.Run(ctx, wasm, "agent", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("run error = %v, want deadline exceeded", err)
	}
}
