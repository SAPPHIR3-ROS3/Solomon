package acp

import (
	"encoding/json"
	"fmt"
)

type configValue struct {
	text    string
	boolean bool
}

func (v *configValue) UnmarshalJSON(data []byte) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	switch value := value.(type) {
	case nil:
		*v = configValue{}
	case string:
		*v = configValue{text: value}
	case bool:
		*v = configValue{text: "off", boolean: true}
		if value {
			v.text = "on"
		}
	default:
		return fmt.Errorf("config value must be a string or a boolean")
	}
	return nil
}

func (s *Server) readCapabilities(raw json.RawMessage) {
	var options struct {
		Session struct {
			ConfigOptions struct {
				Boolean map[string]any `json:"boolean"`
			} `json:"configOptions"`
		} `json:"session"`
	}
	var plans struct {
		Plan map[string]any `json:"plan"`
	}
	s.booleanOptions.Store(json.Unmarshal(raw, &options) == nil && options.Session.ConfigOptions.Boolean != nil)
	s.planUpdates.Store(json.Unmarshal(raw, &plans) == nil && plans.Plan != nil)
}

func (s *Server) clientUpdate(u Update) Update {
	switch u["sessionUpdate"] {
	case "config_option_update":
		return Update{"sessionUpdate": "config_option_update", "configOptions": s.clientOptions(u["configOptions"])}
	case "plan_update":
		if plan, ok := u["plan"].(map[string]any); ok && !s.planUpdates.Load() {
			return Update{"sessionUpdate": "plan", "entries": plan["entries"]}
		}
	case "plan_removed":
		if !s.planUpdates.Load() {
			return Update{"sessionUpdate": "plan", "entries": []any{}}
		}
	}
	return u
}

func isBooleanOption(options any, id string) bool {
	list, _ := options.([]any)
	for _, item := range list {
		if option, ok := item.(map[string]any); ok && option["id"] == id {
			return option["type"] == "boolean"
		}
	}
	return false
}

func (s *Server) clientOptions(options any) any {
	list, ok := options.([]any)
	if !ok || s.booleanOptions.Load() {
		return options
	}
	result := make([]any, 0, len(list))
	for _, item := range list {
		option, ok := item.(map[string]any)
		if !ok || option["type"] != "boolean" {
			result = append(result, item)
			continue
		}
		selectOption := make(map[string]any, len(option)+1)
		for key, value := range option {
			selectOption[key] = value
		}
		selectOption["type"] = "select"
		selectOption["currentValue"] = "off"
		if option["currentValue"] == true {
			selectOption["currentValue"] = "on"
		}
		selectOption["options"] = []any{map[string]any{"value": "off", "name": "Off"}, map[string]any{"value": "on", "name": "On"}}
		result = append(result, selectOption)
	}
	return result
}
