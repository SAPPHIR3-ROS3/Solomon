package config

import (
	"encoding/json"
	"fmt"
)

const (
	SidebarVersionList  = "v1"
	SidebarVersionInbox = "v2"
)

func (r *Root) EffectiveSidebarVersion() string {
	if r != nil && r.SidebarVersion == SidebarVersionList {
		return SidebarVersionList
	}
	return SidebarVersionInbox
}

func validateSidebarVersion(raw json.RawMessage) error {
	var version string
	if err := json.Unmarshal(raw, &version); err != nil {
		return fmt.Errorf("sidebar_version requires a string")
	}
	if version != SidebarVersionList && version != SidebarVersionInbox {
		return fmt.Errorf("sidebar_version must be v1 or v2")
	}
	return nil
}
