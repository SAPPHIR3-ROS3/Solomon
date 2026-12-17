package editor

import "bufio"

// Key is one decoded keypress: a rune, or an escape sequence such as "\x1b[D".
type Key struct {
	Rune rune
	Seq  string
}

// ReadKey reads one keypress from a raw-mode terminal reader.
func ReadKey(r *bufio.Reader) (Key, error) {
	key, err := readEditorKey(r, nil)
	return Key{Rune: key.r, Seq: key.seq}, err
}
