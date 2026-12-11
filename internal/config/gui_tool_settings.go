package config

import (
	"encoding/json"
	"fmt"
	"reflect"
)

func updateGUIChatSetting(name string, spec SettingSpec, value, expected json.RawMessage) (*Root, any, error) {
	var patch GUISettingsPatch
	field := reflect.ValueOf(&patch.Chat).Elem().FieldByName(spec.Field)
	if err := json.Unmarshal(value, field.Addr().Interface()); err != nil || field.IsNil() {
		return nil, nil, fmt.Errorf("%s requires %s", name, spec.Type)
	}
	if err := patch.Validate(); err != nil {
		return nil, nil, err
	}
	var before any
	gui, err := updateGUISettings(func(gui *GUISettings, _ map[string]any) error {
		current := reflect.ValueOf(&gui.Chat).Elem().FieldByName(spec.Field)
		if !current.IsNil() {
			before = current.Elem().Interface()
		}
		if err := checkSettingExpected(name, before, expected); err != nil {
			return err
		}
		current.Set(field)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &Root{GUI: gui}, before, nil
}
