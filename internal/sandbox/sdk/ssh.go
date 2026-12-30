package sdk

import "encoding/json"

type SSHRequest struct {
	Host             string `json:"host"`
	Script           string `json:"script"`
	Shell            string `json:"shell,omitempty"`
	Port             int    `json:"port,omitempty"`
	Identity         string `json:"identity,omitempty"`
	Password         string `json:"password,omitempty"`
	Passphrase       string `json:"passphrase,omitempty"`
	SudoPassword     string `json:"sudoPassword,omitempty"`
	AcceptNewHostKey bool   `json:"acceptNewHostKey,omitempty"`
	TimeoutSeconds   int    `json:"timeoutSeconds,omitempty"`
}

type SSHResult struct {
	Exit   int    `json:"exit"`
	Output string `json:"output"`
	Error  string `json:"error"`
}

func SSH(request SSHRequest, intent string) (SSHResult, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return SSHResult{}, err
	}
	var args map[string]any
	if err := json.Unmarshal(data, &args); err != nil {
		return SSHResult{}, err
	}
	args["intent"] = intent
	raw, err := callTool("ssh", args)
	if err != nil {
		return SSHResult{}, err
	}
	var result SSHResult
	err = json.Unmarshal(raw, &result)
	return result, err
}
