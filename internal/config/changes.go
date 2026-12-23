package config

import (
	"os"
	"reflect"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

var sessionFields = []string{"Providers", "Current", "RecentModels", "ModelModes", "ReasoningEffort", "FastMode"}

func SaveChanges(before, after *Root) error {
	path, err := paths.ConfigPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	_, err = updateConfig(func(root *Root) error {
		old, next, target := reflect.ValueOf(before).Elem(), reflect.ValueOf(after).Elem(), reflect.ValueOf(root).Elem()
		for i := range target.NumField() {
			field := target.Type().Field(i)
			if !field.IsExported() || slices.Contains(sessionFields, field.Name) {
				continue
			}
			if !reflect.DeepEqual(old.Field(i).Interface(), next.Field(i).Interface()) {
				target.Field(i).Set(next.Field(i))
			}
		}
		return nil
	})
	return err
}
