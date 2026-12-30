package secureinput

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
)

const redacted = "[secret]"

var (
	errSerialized = errors.New("a secret cannot be serialized")
	errEmpty      = errors.New("the secret is empty")
	errLines      = errors.New("the secret must be a single line")
)

type Secret struct{ value []byte }

func New(value []byte) (*Secret, error) {
	switch {
	case len(value) == 0:
		return nil, errEmpty
	case len(value) >= maxInput:
		return nil, ErrTooLong
	case bytes.ContainsAny(value, "\r\n\x00"):
		return nil, errLines
	}
	return &Secret{value: value}, nil
}

func (s *Secret) Reveal() []byte { return s.value }

func (s *Secret) Clear() {
	clear(s.value[:cap(s.value)])
	s.value = nil
}

func (Secret) Format(state fmt.State, _ rune) { fmt.Fprint(state, redacted) }

func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

func (Secret) MarshalText() ([]byte, error) { return nil, errSerialized }
