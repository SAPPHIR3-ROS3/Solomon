package run

import (
	"bytes"
	"io"
)

type branchLines struct {
	out     io.Writer
	prefix  string
	pending []byte
}

func (b *branchLines) Write(p []byte) (int, error) {
	b.pending = append(b.pending, p...)
	for {
		end := bytes.IndexByte(b.pending, '\n')
		if end < 0 {
			return len(p), nil
		}
		line := append([]byte(b.prefix), b.pending[:end+1]...)
		b.pending = b.pending[end+1:]
		if _, err := b.out.Write(line); err != nil {
			return 0, err
		}
	}
}
