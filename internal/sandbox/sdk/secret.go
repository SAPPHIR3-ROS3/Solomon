package sdk

import "encoding/json"

func RequestSecret(label, intent string) (string, error) {
	raw, err := callTool("requestSecret", map[string]any{"label": label, "intent": intent})
	if err != nil {
		return "", err
	}
	var result struct {
		Reference string `json:"reference"`
	}
	err = json.Unmarshal(raw, &result)
	return result.Reference, err
}
