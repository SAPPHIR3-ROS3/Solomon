package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const terminalSecretChat = "terminal"

var terminalSecrets secretrequest.Broker

type backgroundSubagentKey struct{}

func secretChat(project, chat string) string { return project + "\x00" + chat }

func (r *Runtime) requestSecret(ctx context.Context, label, reason string) (string, time.Time, error) {
	request, err := secretrequest.New(label, reason)
	if err != nil {
		return "", time.Time{}, err
	}
	subagent, _ := ctx.Value(backgroundSubagentKey{}).(bool)
	request.Background = subagent || webaccess.InBackground(ctx)
	ask := r.AskSecret
	if ask == nil && r.RL != nil && !r.machineMode() {
		ask = r.terminalSecret
	}
	if ask == nil {
		return "", time.Time{}, secretrequest.ErrNoSurface
	}
	secret, err := ask(ctx, request)
	if err != nil {
		return "", time.Time{}, err
	}
	expires := time.Now().Add(secretrequest.Lifetime)
	return secretrequest.Held.Put(secretChat(r.ProjHex, r.runsChat()), secret, secretrequest.Lifetime), expires, nil
}

func (r *Runtime) useSecret(reference string, use func([]byte) error) error {
	return secretrequest.Held.Use(secretChat(r.ProjHex, r.runsChat()), reference, use)
}

func (r *Runtime) terminalSecret(ctx context.Context, request secretrequest.Request) (*secureinput.Secret, error) {
	if request.Background {
		announce := func(request secretrequest.Request) { termcolor.WriteSystem(r.Out, request.Notice()) }
		return terminalSecrets.AnnouncedAsker(terminalSecretChat, announce)(ctx, request)
	}
	defer approvalwait.Begin(ctx)()
	fmt.Fprintln(r.Out)
	return secretrequest.FromTerminal(ctx, request)
}

func (r *Runtime) SecretPending() bool {
	return len(terminalSecrets.Pending(terminalSecretChat)) > 0
}

func (r *Runtime) AnswerSecret(ctx context.Context, out io.Writer) {
	fmt.Fprintln(out)
	err := terminalSecrets.AnswerFromTerminal(ctx, terminalSecretChat)
	if errors.Is(err, secretrequest.ErrNotPending) {
		termcolor.WriteSystem(out, "No password is being asked for.")
	} else if err != nil && ctx.Err() == nil {
		termcolor.WriteSystem(out, "The password was not read: "+err.Error())
	}
	if pending := terminalSecrets.Pending(terminalSecretChat); len(pending) > 0 {
		termcolor.WriteSystem(out, pending[0].Notice())
	}
}
