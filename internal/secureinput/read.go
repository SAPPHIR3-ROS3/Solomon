package secureinput

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/fifolock"
)

const (
	interruptKey  = 0x03
	endOfInputKey = 0x04
	maxInput      = 4096
	pollInterval  = 50 * time.Millisecond
	pasteStart    = "\x1b[200~"
	pasteEnd      = "\x1b[201~"
)

var (
	ErrCancelled  = errors.New("secret input cancelled")
	ErrNoTerminal = errors.New("secret input needs an interactive terminal")
	ErrTooLong    = errors.New("the secret is too long")
)

var Keyboard fifolock.Mutex

func Read(ctx context.Context, prompt string, notes ...string) (*Secret, error) {
	if err := Keyboard.Lock(ctx); err != nil {
		return nil, err
	}
	defer Keyboard.Unlock()
	terminal, err := openTerminal()
	if err != nil {
		return nil, err
	}
	defer terminal.Close()
	return ReadTerminal(ctx, terminal, prompt, notes...)
}

func ReadString(ctx context.Context, prompt string) (string, error) {
	secret, err := Read(ctx, prompt)
	if err != nil {
		return "", err
	}
	defer secret.Clear()
	return string(secret.Reveal()), nil
}

func ReadTerminal(ctx context.Context, terminal *os.File, prompt string, notes ...string) (*Secret, error) {
	var text strings.Builder
	for _, note := range notes {
		text.WriteString(Printable(note) + "\r\n")
	}
	text.WriteString(Printable(prompt))
	buffer := make([]byte, maxInput)
	length, err := readHidden(ctx, terminal, text.String(), buffer)
	if err != nil {
		clear(buffer)
		return nil, err
	}
	value := bytes.TrimPrefix(buffer[:length], []byte(pasteStart))
	return &Secret{value: bytes.TrimSuffix(value, []byte(pasteEnd))}, nil
}

func Printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, text)
}
