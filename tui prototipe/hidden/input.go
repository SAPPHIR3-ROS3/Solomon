package hidden

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync"
	"unicode/utf8"
)

const (
	interruptKey = 0x03
	maxValue     = 4095
	pasteStart   = "\x1b[200~"
	pasteEnd     = "\x1b[201~"
)

var (
	ErrDeclined = errors.New("secret input declined")
	errBusy     = errors.New("another secret is being typed")
	errClosed   = errors.New("the terminal is closing")
	errTooLong  = errors.New("the secret is too long")
	errKeys     = errors.New("the secret contains special keys: type it again")
)

type Input struct {
	mu     sync.Mutex
	active *capture
	closed bool
}

type capture struct {
	value   []byte
	restore func()
	done    chan error
}

func (i *Input) Read(ctx context.Context, terminal *os.File) ([]byte, error) {
	current, err := i.begin(ctx, terminal)
	if err != nil {
		return nil, err
	}
	select {
	case err = <-current.done:
	case <-ctx.Done():
		i.mu.Lock()
		if i.active == current {
			i.finish(ctx.Err())
		}
		i.mu.Unlock()
		err = <-current.done
	}
	if err != nil {
		clear(current.value)
		return nil, err
	}
	return current.value, nil
}

func (i *Input) begin(ctx context.Context, terminal *os.File) (*capture, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case i.closed:
		return nil, errClosed
	case i.active != nil:
		return nil, errBusy
	}
	restore, err := hide(terminal)
	if err != nil {
		return nil, err
	}
	i.active = &capture{value: make([]byte, 0, maxValue), restore: restore, done: make(chan error, 1)}
	return i.active, nil
}

func (i *Input) Take(data []byte) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.active == nil {
		return false
	}
	defer clear(data)
	for _, key := range data {
		value := i.active.value
		switch {
		case key == interruptKey:
			i.finish(ErrDeclined)
		case key == '\r' || key == '\n':
			err := check(value)
			if !errors.Is(err, errTooLong) {
				value = bytes.TrimSuffix(bytes.TrimPrefix(value, []byte(pasteStart)), []byte(pasteEnd))
				err = check(value)
			}
			i.active.value = value
			i.finish(err)
		case key == 0x7f || key == '\b':
			_, size := utf8.DecodeLastRune(value)
			i.active.value = value[:len(value)-size]
			continue
		case len(value) == maxValue:
			i.finish(errTooLong)
		default:
			i.active.value = append(value, key)
			continue
		}
		break
	}
	return true
}

func (i *Input) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.closed = true
	if i.active != nil {
		i.finish(errClosed)
	}
}

func (i *Input) finish(err error) {
	i.active.restore()
	i.active.done <- err
	i.active = nil
}

func check(value []byte) error {
	if len(value) == 0 {
		return ErrDeclined
	}
	if len(value) >= maxValue {
		return errTooLong
	}
	if bytes.ContainsFunc(value, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return errKeys
	}
	return nil
}
