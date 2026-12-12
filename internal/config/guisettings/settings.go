package guisettings

// Settings follows the sections in the Settings page. Provider credentials
// and runtime model selection remain in their existing backend sections.
type Settings struct {
	Background BackgroundSettings `toml:"background" json:"background"`
	General    GeneralSettings    `toml:"-" json:"general"`
	Advanced   map[string]any     `toml:"-" json:"advanced"`
	Chat       ChatSettings       `toml:"chat" json:"chat"`
	Models     ModelSettings      `toml:"models" json:"models"`
	Docs       struct{}           `toml:"docs" json:"docs"`
}

type BackgroundSettings struct {
	KeepAwake bool `toml:"keep_awake" json:"keepAwake"`
}

// General settings expose runtime preferences without duplicating their TOML storage.
type GeneralSettings struct {
	UserName         string `json:"userName"`
	ResponseLanguage string `json:"responseLanguage"`
}

type GeneralPatch struct {
	UserName         *string `json:"userName"`
	ResponseLanguage *string `json:"responseLanguage"`
}

type ChatSettings struct {
	FloatingLettersDensity  *string `toml:"floating_letters_density,omitempty" json:"floatingLettersDensity,omitempty"`
	FloatingLetters         *bool   `toml:"floating_letters,omitempty" json:"floatingLetters,omitempty"`
	AutoCloseToolCalls      *bool   `toml:"auto_close_tool_calls,omitempty" json:"autoCloseToolCalls,omitempty"`
	StartToolCallsCollapsed *bool   `toml:"start_tool_calls_collapsed,omitempty" json:"startToolCallsCollapsed,omitempty"`
	StartReasoningCollapsed *bool   `toml:"start_reasoning_collapsed,omitempty" json:"startReasoningCollapsed,omitempty"`
	ComposerQuotaBars       *bool   `toml:"composer_quota_bars,omitempty" json:"composerQuotaBars,omitempty"`
}

type ModelSettings struct {
	HiddenModels map[string][]string `toml:"hidden_models" json:"hiddenModels"`
}
