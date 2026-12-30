package tools

import (
	"context"
	"encoding/json"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
)

const (
	requestSecretDescription = "Ask the user for a password, passphrase or key in a protected field of the GUI or terminal. You never see the value: you get a reference, valid for one hour in this chat, that only sdk.SSH accepts, in Password, Passphrase and SudoPassword. Commands, scripts and files cannot turn it into the value. label names the secret and where it is used, such as \"Password for root@server\"; the user also reads intent as the reason. Never ask the user to write a password in the chat, and do not ask for one that no SDK function can use. An error means that the user declined or that this session cannot ask."
	requestSecretSDK         = "RequestSecret(label, intent string) (string, error)"
)

type requestSecretArgs struct {
	Label  string `json:"label"`
	Intent string `json:"intent"`
}

func execRequestSecret(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args requestSecretArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if env.RequestSecret == nil {
		return nil, secretrequest.ErrNoSurface
	}
	reference, expires, err := env.RequestSecret(ctx, args.Label, args.Intent)
	if err != nil {
		return nil, err
	}
	return map[string]string{"reference": reference, "expires": expires.UTC().Format(time.RFC3339)}, nil
}
