package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

type BranchResult[T any] struct {
	Value  T
	Err    error
	Output string
}

type branchReply struct {
	Branch  *int          `json:"branch"`
	Results []branchValue `json:"results"`
}

type branchValue struct {
	Value  json.RawMessage `json:"value,omitempty"`
	Error  string          `json:"error,omitempty"`
	Output string          `json:"output,omitempty"`
}

func Parallel[T any](n int, fn func(i int) (T, error)) ([]BranchResult[T], error) {
	args, err := json.Marshal(map[string]int{"n": n})
	if err != nil {
		return nil, err
	}
	raw, err := callToolRaw("__parallel", args)
	if err != nil {
		return nil, err
	}
	var reply branchReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, err
	}
	if reply.Branch != nil {
		finishBranch(*reply.Branch, fn)
	}
	results := make([]BranchResult[T], len(reply.Results))
	for i, branch := range reply.Results {
		results[i].Output = branch.Output
		if branch.Error != "" {
			results[i].Err = errors.New(branch.Error)
			continue
		}
		if len(branch.Value) > 0 {
			if err := json.Unmarshal(branch.Value, &results[i].Value); err != nil {
				results[i].Err = fmt.Errorf("branch %d result: %w", i, err)
			}
		}
	}
	return results, nil
}

func finishBranch[T any](index int, fn func(int) (T, error)) {
	var reply branchValue
	value, err := runBranch(index, fn)
	if err != nil {
		reply.Error = err.Error()
	} else if reply.Value, err = json.Marshal(value); err != nil {
		reply.Error = fmt.Sprintf("branch %d result is not JSON-serializable: %v", index, err)
	}
	args, _ := json.Marshal(reply)
	_, _ = callToolRaw("__branch_done", args)
	os.Exit(0)
}

func runBranch[T any](index int, fn func(int) (T, error)) (value T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("branch %d panicked: %v", index, r)
		}
	}()
	return fn(index)
}
