package secretrequest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
)

const (
	maxLabel  = 120
	maxReason = 500

	AnswerCommand = "/password"
)

var (
	ErrDeclined  = errors.New("the user declined to give the secret; do not ask for it again unless they tell you to")
	ErrNoSurface = errors.New("no interface of this session can ask for a secret: it needs the Solomon GUI or an interactive terminal")
)

type Request struct {
	Label      string `json:"label"`
	Reason     string `json:"reason"`
	Background bool   `json:"background,omitempty"`
}

type Asker func(context.Context, Request) (*secureinput.Secret, error)

func New(label, reason string) (Request, error) {
	request := Request{Label: strings.TrimSpace(secureinput.Printable(label)), Reason: strings.TrimSpace(secureinput.Printable(reason))}
	if request.Label == "" || utf8.RuneCountInString(request.Label) > maxLabel {
		return Request{}, fmt.Errorf("label must have 1 to %d characters", maxLabel)
	}
	if request.Reason == "" || utf8.RuneCountInString(request.Reason) > maxReason {
		return Request{}, fmt.Errorf("intent must have 1 to %d characters", maxReason)
	}
	return request, nil
}

func (r Request) Prompt() string { return r.Label + " (the model never sees it): " }

func (r Request) Notice() string {
	return "🔒 Work in the background asks for: " + r.Label + "\n" + r.Reason + "\nPress / and Enter, or type " + AnswerCommand + ", to enter it."
}

func FromTerminal(ctx context.Context, request Request) (*secureinput.Secret, error) {
	secret, err := secureinput.Read(ctx, request.Prompt(), request.Reason)
	if errors.Is(err, secureinput.ErrCancelled) {
		return nil, ErrDeclined
	}
	if err != nil {
		return nil, err
	}
	if len(secret.Reveal()) == 0 {
		return nil, ErrDeclined
	}
	return secret, nil
}
