package agentruntime

import cursoragent "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor/agent"

func (r *Runtime) PrintCursorNativeToolEvent(rawJSON string) {
	r.printCursorNativeToolEvent(rawJSON)
}

func (r *Runtime) CursorNativeToolsEnabled() bool {
	return r.cursorNativeToolsEnabled()
}

func (r *Runtime) cursorNativeToolsEnabled() bool {
	return r != nil && r.Prov != nil && r.Prov.IsCursorAPI() && r.Cfg != nil && r.Cfg.CursorInternalToolsEnabled()
}

func (r *Runtime) printCursorNativeToolEvent(rawJSON string) {
	if r != nil && cursoragent.PrintNativeToolEvent(r.Out, rawJSON) {
		flushWriter(r.Out)
	}
}
