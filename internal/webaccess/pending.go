package webaccess

import (
	"bytes"
	"context"
	"encoding/json"
)

func (p Pending) resolve(allowed bool) {
	p.reply <- allowed
	close(p.done)
}

func (p Pending) decided() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (b *Broker) promptInTurn(ctx context.Context, chat string, pending Pending, prompt func(context.Context, Pending) (string, error)) error {
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-pending.done:
			cancel()
		case <-waitCtx.Done():
		}
	}()
	if err := b.prompts.Lock(waitCtx); err != nil {
		if pending.decided() {
			return nil
		}
		return err
	}
	defer b.prompts.Unlock()
	if pending.decided() {
		return nil
	}
	action, err := prompt(ctx, pending)
	if err != nil {
		return err
	}
	if err := b.Decide(chat, pending.ID, action, ""); err != nil && !pending.decided() {
		return err
	}
	return nil
}

func sameAction(a, b Pending) bool {
	return a.Mode == b.Mode && a.Kind == b.Kind && a.Tool == b.Tool && a.Host == b.Host &&
		a.URL == b.URL && a.Command == b.Command && a.Program == b.Program && a.Method == b.Method &&
		a.Summary == b.Summary && bytes.Equal(actionArguments(a.Arguments), actionArguments(b.Arguments))
}

func actionArguments(raw json.RawMessage) []byte {
	var args map[string]json.RawMessage
	if json.Unmarshal(raw, &args) != nil || args == nil {
		return raw
	}
	delete(args, "intent")
	normalized, err := json.Marshal(args)
	if err != nil {
		return raw
	}
	return normalized
}
