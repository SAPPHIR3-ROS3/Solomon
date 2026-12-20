//go:build windows

package wfp

import (
	"bufio"
	"encoding/json"
	"fmt"

	"golang.org/x/sys/windows"
)

func send(req request) (response, error) {
	h, err := openPipe()
	if err != nil {
		return response{}, err
	}
	defer windows.CloseHandle(h)
	if err := verifyServer(h); err != nil {
		return response{}, err
	}
	conn := &pipeConn{h: h}
	data, _ := json.Marshal(req)
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return response{}, err
	}
	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return response{}, fmt.Errorf("empty WFP service response")
	}
	var result response
	if err := json.Unmarshal(scanner.Bytes(), &result); err != nil {
		return response{}, err
	}
	return result, nil
}

func Apply(sid string) (func(), error) {
	result, err := send(request{Action: "apply", SID: sid})
	if err != nil {
		return nil, fmt.Errorf("the %s service is unavailable; run the installed `solomonh wfp-install` from an elevated terminal: %w", serviceName, err)
	}
	if !result.OK {
		return nil, fmt.Errorf("%s service rejected the network filter (if it predates this Solomon build, rerun the installed `solomonh wfp-install` from an elevated terminal): %s", serviceName, result.Error)
	}
	id := result.ID
	return func() { _, _ = send(request{Action: "remove", ID: id}) }, nil
}
