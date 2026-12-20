package tooloutput

const TruncatedMarker = "---TRUNCATED---"

func FormatTruncatedMessage(spillPath string) string {
	line := "full output unavailable"
	if spillPath != "" {
		// The shell sandbox cannot open Solomon's private state, where spills
		// live; readFile can.
		line = "full output at " + spillPath + " (open it with readFile, not the shell)"
	}
	return TruncatedMarker + "\n" + line + "\n" + TruncatedMarker
}

func truncatedResult(spillPath string, spillErr error) map[string]any {
	msg := FormatTruncatedMessage(spillPath)
	out := map[string]any{
		"truncated": true,
		"output":    msg,
	}
	if spillPath != "" {
		out["spill_path"] = spillPath
	}
	if spillErr != nil {
		out["spill_error"] = spillErr.Error()
	}
	return out
}
