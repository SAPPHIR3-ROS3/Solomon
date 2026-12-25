package sdk

import "fmt"

func Shell(command, intent string, trueshell ...bool) (string, error) {
	r, err := shellCall(command, intent, 0, nil, trueshell...)
	if err != nil {
		return "", err
	}
	if r.Exit != 0 {
		return r.Output, fmt.Errorf("shell exit %d: %s", r.Exit, r.Output)
	}
	return r.Output, nil
}

func ShellWithTimeout(command, intent string, secs int, trueshell ...bool) (string, error) {
	r, err := shellCall(command, intent, secs, nil, trueshell...)
	if err != nil {
		return "", err
	}
	if r.Exit != 0 {
		return r.Output, fmt.Errorf("shell exit %d: %s", r.Exit, r.Output)
	}
	return r.Output, nil
}

func ShellResult(command, intent string, trueshell ...bool) (ShellOutput, error) {
	return shellCall(command, intent, 0, nil, trueshell...)
}

func ShellResultWithTimeout(command, intent string, secs int, trueshell ...bool) (ShellOutput, error) {
	return shellCall(command, intent, secs, nil, trueshell...)
}

func ShellWithPaths(command, intent string, filePaths []string, timeoutSeconds ...int) (string, error) {
	secs := 0
	if len(timeoutSeconds) > 0 {
		secs = timeoutSeconds[0]
	}
	r, err := shellCall(command, intent, secs, filePaths)
	if err != nil {
		return "", err
	}
	if r.Exit != 0 {
		return r.Output, fmt.Errorf("shell exit %d: %s", r.Exit, r.Output)
	}
	return r.Output, nil
}

func StartShell(command string, ports []int, intent string, trueshell ...bool) (string, error) {
	args := map[string]any{"command": command, "intent": intent, "run_in_background": true}
	if len(ports) > 0 {
		args["ports"] = ports
	}
	if len(trueshell) > 0 {
		args["trueshell"] = trueshell[0]
	}
	raw, err := callTool("shell", args)
	if err != nil {
		return "", err
	}
	m, err := unmarshalToolMap(raw)
	if err != nil {
		return "", err
	}
	runID, _ := m["runId"].(string)
	return runID, nil
}

func shellCall(command, intent string, secs int, filePaths []string, trueshell ...bool) (ShellOutput, error) {
	args := map[string]any{"command": command, "intent": intent}
	if len(trueshell) > 0 {
		args["trueshell"] = trueshell[0]
	}
	if secs > 0 {
		args["timeoutSeconds"] = secs
	}
	if len(filePaths) > 0 {
		args["filePaths"] = filePaths
	}
	raw, err := callTool("shell", args)
	if err != nil {
		return ShellOutput{}, err
	}
	m, err := unmarshalToolMap(raw)
	if err != nil {
		return ShellOutput{}, err
	}
	return parseShellResult(m), nil
}
