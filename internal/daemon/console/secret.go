package console

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
)

type secretPrompt struct {
	ctx      context.Context
	cancel   context.CancelFunc
	terminal Terminal
	answers  chan message
	queued   *message
	abandon  context.CancelFunc
	reading  sync.WaitGroup
}

func newSecretPrompt(ctx context.Context, terminal Terminal) *secretPrompt {
	ctx, cancel := context.WithCancel(ctx)
	return &secretPrompt{ctx: ctx, cancel: cancel, terminal: terminal, answers: make(chan message), abandon: func() {}}
}

func (p *secretPrompt) ask(question message, busy bool) {
	p.queued = &question
	if busy {
		fmt.Fprintln(p.terminal.Out, "\nPress Enter to continue to the secret request.")
		return
	}
	p.next()
}

func (p *secretPrompt) next() bool {
	question := p.queued
	if question == nil {
		return false
	}
	p.queued = nil
	p.abandon()
	ctx, cancel := context.WithCancel(p.ctx)
	p.abandon = cancel
	p.reading.Go(func() {
		answer := p.read(ctx, *question)
		select {
		case p.answers <- answer:
		case <-ctx.Done():
		}
	})
	return true
}

func (p *secretPrompt) read(ctx context.Context, question message) message {
	answer := message{Type: typeAnswer, ID: question.ID}
	if p.terminal.Secret == nil || question.Secret == nil {
		answer.Error = secretrequest.ErrNoSurface.Error()
		return answer
	}
	secret, err := p.terminal.Secret(ctx, *question.Secret)
	switch {
	case errors.Is(err, secretrequest.ErrDeclined):
		answer.End = true
	case err != nil:
		answer.Error = err.Error()
	default:
		answer.Text = string(secret.Reveal())
		secret.Clear()
	}
	return answer
}

func (p *secretPrompt) stop() {
	p.cancel()
	p.reading.Wait()
}
