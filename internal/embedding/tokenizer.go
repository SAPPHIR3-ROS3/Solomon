package embedding

import (
	"container/heap"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	spaceMark    = "\u2581"
	bytesPerItem = 32
)

type join struct{ rank, id uint32 }

type tokenizer struct {
	characters map[rune]uint32
	bytes      [256]uint32
	joins      map[uint64]join
	start, end uint32
}

func pair(left, right uint32) uint64 { return uint64(left)<<32 | uint64(right) }

func newTokenizer(g *gguf) *tokenizer {
	words, merges := g.texts["tokenizer.ggml.tokens"], g.texts["tokenizer.ggml.merges"]
	t := &tokenizer{
		characters: map[rune]uint32{}, joins: make(map[uint64]join, len(merges)),
		start: uint32(g.setting("tokenizer.ggml.bos_token_id")), end: uint32(g.setting("tokenizer.ggml.eos_token_id")),
	}
	ids := make(map[string]uint32, len(words))
	for id, word := range words {
		ids[word] = uint32(id)
		if letter, size := utf8.DecodeRuneInString(word); size > 0 && size == len(word) {
			t.characters[letter] = uint32(id)
		}
	}
	for value := range t.bytes {
		id, found := ids[fmt.Sprintf("<0x%02X>", value)]
		if !found {
			g.fail("incomplete vocabulary")
		}
		t.bytes[value] = id
	}
	for rank, merge := range merges {
		first, second, _ := strings.Cut(merge, " ")
		left, hasLeft := ids[first]
		right, hasRight := ids[second]
		id, hasBoth := ids[first+second]
		if !hasLeft || !hasRight || !hasBoth {
			g.fail("damaged vocabulary")
			break
		}
		if _, known := t.joins[pair(left, right)]; !known {
			t.joins[pair(left, right)] = join{uint32(rank), id}
		}
	}
	return t
}

type symbol struct {
	id             uint32
	previous, next int
	gone           bool
}

type candidate struct {
	join
	pair uint64
	at   int
}

type candidates []candidate

func (c candidates) Len() int      { return len(c) }
func (c candidates) Swap(i, j int) { c[i], c[j] = c[j], c[i] }
func (c *candidates) Push(x any)   { *c = append(*c, x.(candidate)) }
func (c candidates) Less(i, j int) bool {
	return c[i].rank < c[j].rank || c[i].rank == c[j].rank && c[i].at < c[j].at
}

func (c *candidates) Pop() any {
	last := (*c)[len(*c)-1]
	*c = (*c)[:len(*c)-1]
	return last
}

func (t *tokenizer) encode(text string, limit int) []uint32 {
	text = strings.ToValidUTF8(text[:min(len(text), limit*bytesPerItem)], "\uFFFD")
	var symbols []symbol
	push := func(id uint32) {
		symbols = append(symbols, symbol{id: id, previous: len(symbols) - 1, next: len(symbols) + 1})
	}
	for _, letter := range strings.ReplaceAll(text, " ", spaceMark) {
		if id, found := t.characters[letter]; found {
			push(id)
			continue
		}
		for _, value := range []byte(string(letter)) {
			push(t.bytes[value])
		}
	}
	queue := &candidates{}
	offer := func(at int) {
		if at < 0 || symbols[at].next >= len(symbols) {
			return
		}
		key := pair(symbols[at].id, symbols[symbols[at].next].id)
		if found, known := t.joins[key]; known {
			heap.Push(queue, candidate{found, key, at})
		}
	}
	for at := range symbols {
		offer(at)
	}
	for queue.Len() > 0 {
		best := heap.Pop(queue).(candidate)
		left := &symbols[best.at]
		if left.gone || left.next >= len(symbols) || pair(left.id, symbols[left.next].id) != best.pair {
			continue
		}
		right := &symbols[left.next]
		right.gone = true
		left.id, left.next = best.id, right.next
		if left.next < len(symbols) {
			symbols[left.next].previous = best.at
		}
		offer(left.previous)
		offer(best.at)
	}
	ids := []uint32{t.start}
	for _, item := range symbols {
		if !item.gone && len(ids) < limit-1 {
			ids = append(ids, item.id)
		}
	}
	return append(ids, t.end)
}
