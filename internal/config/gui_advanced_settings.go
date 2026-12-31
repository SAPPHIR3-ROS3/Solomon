package config

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func guiAdvancedSpecs() map[string]SettingSpec {
	all := SettingsSpecs()
	specs := map[string]SettingSpec{}
	for _, key := range []string{"complete_chats_after_days", "compaction_threshold_tokens", "subagent_timeout_minutes", "subagent_max_depth", "research_timeout_seconds", "research_max_rounds", "research_max_urls_per_round", "research_max_content_chars", "memory.chats_per_hour", "memory.five_hour_limit", "memory.weekly_limit"} {
		specs[key] = all[key]
	}
	specs["server_port"] = SettingSpec{Type: "integer", Min: 1, Max: 65535}
	specs["tool_output.max_bytes"] = SettingSpec{Type: "integer", Min: 1, Max: 1048576}
	specs["tool_output.max_lines"] = SettingSpec{Type: "integer", Min: 1, Max: 1048576}
	return specs
}

func isGUIAdvancedBoolean(key string) bool {
	return key == "memory.capture" || key == "memory.search_by_meaning" || key == "server.dev_mode" || key == "show_file_changes" || key == "tool_output.compress" || key == "autoupdate" || key == "autoupgrade"
}

func validateGUIAdvancedSettings(patch map[string]json.RawMessage) error {
	specs := guiAdvancedSpecs()
	for key, raw := range patch {
		if isGUIAdvancedBoolean(key) {
			var enabled bool
			if string(raw) == "null" {
				return fmt.Errorf("%s requires a boolean", key)
			}
			if err := json.Unmarshal(raw, &enabled); err != nil {
				return fmt.Errorf("%s requires a boolean", key)
			}
			continue
		}
		if key == "server.dev_directory" {
			var directory string
			if string(raw) == "null" {
				return fmt.Errorf("server.dev_directory requires a string")
			}
			if err := json.Unmarshal(raw, &directory); err != nil {
				return fmt.Errorf("server.dev_directory requires a string")
			}
			directory = strings.TrimSpace(directory)
			if len(directory) >= 2 && ((directory[0] == '"' && directory[len(directory)-1] == '"') || (directory[0] == '\'' && directory[len(directory)-1] == '\'')) {
				directory = directory[1 : len(directory)-1]
			}
			if len(directory) > 256 || strings.ContainsAny(directory, "\r\n\x00") {
				return fmt.Errorf("GUI source directory must be a single-line path of at most 256 bytes")
			}
			if directory != "" {
				if !filepath.IsAbs(directory) && !strings.HasPrefix(directory, "~/") {
					return fmt.Errorf("GUI source directory must be an absolute path or start with ~/")
				}
				if _, err := ValidateDevDirectory(directory); err != nil {
					return err
				}
			}
			continue
		}
		if key == "memory.model" {
			var choice string
			if json.Unmarshal(raw, &choice) != nil || choice == "" || len(choice) > 256 || strings.ContainsAny(choice, "\r\n\x00") {
				return fmt.Errorf("invalid memory model")
			}
			if choice != "chat" {
				provider, model, ok := strings.Cut(choice, "/")
				if !ok || provider == "" || model == "" {
					return fmt.Errorf("expected provider/model")
				}
			}
			continue
		}
		if key == sandboxEnvironmentKey {
			var names string
			if string(raw) == "null" || json.Unmarshal(raw, &names) != nil {
				return fmt.Errorf("%s requires a string", key)
			}
			if _, err := ParseSandboxEnvironment(names); err != nil {
				return err
			}
			continue
		}
		if key == "install_layout" {
			var layout string
			if err := json.Unmarshal(raw, &layout); err != nil {
				return fmt.Errorf("install_layout requires a string")
			}
			layout = strings.ToLower(strings.TrimSpace(layout))
			if layout != "split" && layout != "standalone" {
				return fmt.Errorf("install_layout must be split or standalone")
			}
			continue
		}
		if key == "helper_update" {
			var mode string
			if err := json.Unmarshal(raw, &mode); err != nil {
				return fmt.Errorf("helper_update requires a string")
			}
			if mode != "manual" && mode != "automatic" {
				return fmt.Errorf("helper_update must be manual or automatic")
			}
			continue
		}
		if key == "update_channel" {
			if err := validateUpdateChannel(raw); err != nil {
				return err
			}
			continue
		}
		if key == "sidebar_version" {
			if err := validateSidebarVersion(raw); err != nil {
				return err
			}
			continue
		}
		if key == "log_level" {
			var level string
			if err := json.Unmarshal(raw, &level); err != nil {
				return fmt.Errorf("log_level requires a string")
			}
			if _, err := logging.ParseLevel(level); err != nil {
				return err
			}
			continue
		}
		spec, ok := specs[key]
		if !ok {
			return fmt.Errorf("unsupported advanced preference %q", key)
		}
		var number int64
		if err := json.Unmarshal(raw, &number); err != nil || string(raw) == "null" || number < spec.Min || number > spec.Max {
			return fmt.Errorf("%s requires an integer between %d and %d", key, spec.Min, spec.Max)
		}
	}
	return nil
}

func guiAdvancedValues(root *Root) map[string]any {
	level := strings.ToLower(strings.TrimSpace(root.LogLevel))
	if _, err := logging.ParseLevel(level); err != nil {
		level = "info"
	}
	maxBytes, maxLines := root.ToolOutput.MaxBytes, root.ToolOutput.MaxLines
	if maxBytes <= 0 {
		maxBytes = DefaultToolOutputMaxBytes
	}
	if maxLines <= 0 {
		maxLines = DefaultToolOutputMaxLines
	}
	capture := root.MemoryCapture()
	return map[string]any{
		"memory.model":                root.Memory.Model,
		"memory.capture":              capture.Enabled,
		"memory.search_by_meaning":    root.MemoryByMeaning(),
		"memory.chats_per_hour":       capture.ChatsPerHour,
		"memory.five_hour_limit":      capture.FiveHourLimit,
		"memory.weekly_limit":         capture.WeeklyLimit,
		"sidebar_version":             root.EffectiveSidebarVersion(),
		"complete_chats_after_days":   root.EffectiveCompleteChatsAfterDays(),
		"compaction_threshold_tokens": EffectiveCompactionThresholdTokens(root),
		"subagent_timeout_minutes":    SubagentTimeout(root),
		"subagent_max_depth":          SubagentDepthLimit(root),
		"log_level":                   level,
		"install_layout":              root.EffectiveInstallLayout(),
		"helper_update":               root.EffectiveHelperUpdate(),
		"update_channel":              root.EffectiveUpdateChannel(),
		"autoupdate":                  root.AutoUpdateEnabled(),
		"autoupgrade":                 root.AutoUpgrade == nil || *root.AutoUpgrade,
		sandboxEnvironmentKey:         strings.Join(root.Sandbox.Environment, ", "),
		"server_port":                 root.EffectiveServerPort(),
		"server.dev_mode":             root.Server.DevMode != nil && *root.Server.DevMode,
		"server.dev_directory":        root.Server.DevDirectory,
		"show_file_changes":           root.FileChangesEnabled(),
		"research_timeout_seconds":    root.ResearchTimeoutSeconds,
		"research_max_rounds":         EffectiveResearchMaxRounds(root),
		"research_max_urls_per_round": EffectiveResearchMaxURLsPerRound(root),
		"research_max_content_chars":  EffectiveResearchMaxContentChars(root),
		"tool_output.compress":        root.ToolOutput.CompressEnabled(),
		"tool_output.max_bytes":       maxBytes,
		"tool_output.max_lines":       maxLines,
	}
}
