package anthropic

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelreasoning"
)

const reasoningMaxTokens int64 = 64000

var claudeModelID = regexp.MustCompile(`claude-(opus|sonnet|haiku|fable|mythos)-(\d{1,2})(?:[-.](\d{1,2}))?(?:\D|$)`)

type claudeReasoning struct {
	thinking  bool
	disable   bool
	effort    bool
	extraHigh bool
	capHigh   bool
}

func reasoningSupport(model string) claudeReasoning {
	match := claudeModelID.FindStringSubmatch(strings.ToLower(strings.TrimSpace(model)))
	if match == nil {
		return claudeReasoning{}
	}
	major, _ := strconv.Atoi(match[2])
	minor, _ := strconv.Atoi(match[3])
	version := major*100 + minor
	switch family := match[1]; {
	case family == "fable" || family == "mythos":
		return claudeReasoning{thinking: true, effort: true, extraHigh: true}
	case version >= 505:
		return claudeReasoning{thinking: true, disable: family == "haiku", effort: true, extraHigh: true}
	case family == "haiku":
		return claudeReasoning{}
	case version >= 406:
		return claudeReasoning{thinking: true, disable: true, effort: true, extraHigh: version >= 407}
	case family == "opus" && version == 405:
		return claudeReasoning{effort: true, capHigh: true}
	}
	return claudeReasoning{}
}

func (b *Backend) applyReasoning(body map[string]any, cfg *config.Root, model, override string, forceDisable, raiseLimit bool) {
	support := reasoningSupport(model)
	if !support.effort {
		return
	}
	token := override
	if strings.TrimSpace(token) == "" && cfg != nil {
		token = cfg.ReasoningEffort
	}
	effort, err := config.ParseReasoningEffortToken(token)
	if forceDisable || effort == "none" {
		if support.disable {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			body["output_config"] = map[string]any{"effort": "low"}
		}
		return
	}
	if err != nil {
		return
	}
	if capability := modelreasoning.Lookup(b.baseURL, model); capability.Known {
		effort = capability.Resolve(effort)
	} else {
		effort = support.level(effort)
	}
	if effort == "" {
		return
	}
	body["output_config"] = map[string]any{"effort": effort}
	if !support.thinking {
		return
	}
	body["thinking"] = map[string]any{"type": "adaptive", "display": "summarized"}
	if raiseLimit && (cfg == nil || cfg.MaxResponseTokens < 1) {
		body["max_tokens"] = reasoningMaxTokens
	}
}

func (s claudeReasoning) level(effort string) string {
	switch {
	case effort == "minimal":
		return "low"
	case s.capHigh && (effort == "xhigh" || effort == "max"):
		return "high"
	case !s.extraHigh && effort == "xhigh":
		return "max"
	}
	return effort
}
