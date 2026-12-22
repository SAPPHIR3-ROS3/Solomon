package modelsapi

import (
	"encoding/json"
	"strings"
	"sync"
)

const batchEndpoint = "/batches"

var recordedOutputs sync.Map

type outputEntry struct {
	ID           string   `json:"id"`
	Endpoints    []string `json:"endpoints"`
	Outputs      []string `json:"output_modalities"`
	Architecture struct {
		Outputs []string `json:"output_modalities"`
	} `json:"architecture"`
}

func (e *outputEntry) UnmarshalJSON(raw []byte) error {
	type plain outputEntry
	var id struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &id); err != nil {
		return err
	}
	var full plain
	if json.Unmarshal(raw, &full) != nil {
		full = plain{}
	}
	full.ID = id.ID
	*e = outputEntry(full)
	return nil
}

func (e *outputEntry) outputs() []string {
	if len(e.Architecture.Outputs) > 0 {
		return e.Architecture.Outputs
	}
	return e.Outputs
}

// batchOnly reports models that can only be called through the batches API.
func (e *outputEntry) batchOnly() bool {
	for _, endpoint := range e.Endpoints {
		if !strings.HasSuffix(endpoint, batchEndpoint) {
			return false
		}
	}
	return len(e.Endpoints) > 0
}

// Outputs returns the output modalities the provider itself declared for a
// model the last time its models were listed.
func Outputs(baseURL, id string) []string {
	if value, ok := recordedOutputs.Load(outputKey(baseURL, id)); ok {
		return append([]string(nil), value.([]string)...)
	}
	return nil
}

func recordOutputs(baseURL string, entry *outputEntry) {
	if outputs := entry.outputs(); len(outputs) > 0 {
		recordedOutputs.Store(outputKey(baseURL, entry.ID), outputs)
	}
}

func outputKey(baseURL, id string) string {
	return strings.TrimRight(baseURL, "/") + "\x00" + id
}
