package tokcount

import (
	"hash/maphash"
	"sync"

	"github.com/pkoukk/tiktoken-go"
)

const maxRememberedTexts = 1 << 16

type textKey struct {
	encoder       *tiktoken.Tiktoken
	length        int
	first, second uint64
}

type textCounts struct {
	mu            sync.RWMutex
	first, second maphash.Seed
	tokens        map[textKey]int64
}

var counts = &textCounts{first: maphash.MakeSeed(), second: maphash.MakeSeed(), tokens: map[textKey]int64{}}

func (c *textCounts) count(encoder *tiktoken.Tiktoken, text string) int64 {
	key := textKey{encoder, len(text), maphash.String(c.first, text), maphash.String(c.second, text)}
	c.mu.RLock()
	tokens, ok := c.tokens[key]
	c.mu.RUnlock()
	if ok {
		return tokens
	}
	tokens = int64(len(encoder.Encode(text, nil, nil)))
	c.mu.Lock()
	if len(c.tokens) >= maxRememberedTexts {
		clear(c.tokens)
	}
	c.tokens[key] = tokens
	c.mu.Unlock()
	return tokens
}
