package config

import "strings"

type rootLegacyFile struct {
	Root
	Providers        []Provider       `toml:"providers"`
	RecentModelUses  []RecentModelUse `toml:"recent_model_uses,omitempty"`
	LegacyTools      bool             `toml:"legacy_tools,omitempty"`
	LegacyToolsForce bool             `toml:"legacy_tools_force,omitempty"`
}

type rootFile struct {
	Root
	Providers        map[string]Provider `toml:"providers,omitempty"`
	LegacyTools      bool                `toml:"legacy_tools,omitempty"`
	LegacyToolsForce bool                `toml:"legacy_tools_force,omitempty"`
}

func rootFromDecoded(decoded Root, legacyTools, legacyToolsForce bool) *Root {
	r := decoded
	r.Providers = nil
	r.programmingLanguagesSnapshot = programmingLanguagesFingerprint(r.ProgrammingLanguages)
	r.agentPermissionsSnapshot = r.AgentPermissions
	r.currentSnapshot = r.Current
	r.guiSnapshot = guiFingerprint(r.GUI)
	r.Tools.Legacy = r.Tools.Legacy || legacyTools
	r.Tools.LegacyForce = r.Tools.LegacyForce || legacyToolsForce
	return &r
}

func rootFromFile(f *rootFile) *Root {
	if f == nil {
		return EmptyRoot()
	}
	r := rootFromDecoded(f.Root, f.LegacyTools, f.LegacyToolsForce)
	for name, p := range f.Providers {
		setProviderOnRoot(r, name, p)
	}
	return r
}

func rootToFile(r *Root) *rootFile {
	if r == nil {
		return &rootFile{}
	}
	if r.GUI.Models.HiddenModels == nil && r.HiddenModels != nil {
		r.GUI.Models.HiddenModels = r.HiddenModels
	}
	f := &rootFile{Root: *r}
	f.AgentPermissions = r.EffectiveAgentPermissions()
	f.HiddenModels = nil
	if f.ServerPort == 0 {
		f.ServerPort = DefaultServerPort
	}
	if len(r.Providers) > 0 {
		f.Providers = make(map[string]Provider, len(r.Providers))
		for name, p := range r.Providers {
			if p == nil {
				continue
			}
			cp := *p
			cp.Name = name
			f.Providers[name] = cp
		}
	}
	return f
}

func setProviderOnRoot(r *Root, name string, p Provider) {
	name = strings.TrimSpace(name)
	if r == nil || name == "" {
		return
	}
	if r.Providers == nil {
		r.Providers = make(map[string]*Provider)
	}
	cp := p
	cp.Name = name
	r.Providers[name] = &cp
}

func rootFromLegacy(f *rootLegacyFile) *Root {
	if f == nil {
		return EmptyRoot()
	}
	r := rootFromDecoded(f.Root, f.LegacyTools, f.LegacyToolsForce)
	for _, p := range f.Providers {
		setProviderOnRoot(r, p.Name, p)
	}
	for i := len(f.RecentModelUses) - 1; i >= 0; i-- {
		u := f.RecentModelUses[i]
		NoteRecentModelUse(r, u.Provider, u.Model)
	}
	return r
}
