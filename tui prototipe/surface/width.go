package surface

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func Width(value string) int {
	width := 0
	for {
		line, rest, more := strings.Cut(value, "\n")
		width = max(width, lineWidth(line))
		if !more {
			return width
		}
		value = rest
	}
}

func lineWidth(line string) int {
	width, measured := simpleWidth(line)
	if measured < len(line) {
		width += ansi.StringWidth(line[measured:])
	}
	return width
}

func simpleWidth(line string) (width, measured int) {
	i := 0
	for i < len(line) {
		c := line[i]
		switch {
		case c >= ' ' && c < 0x7f:
			width++
			i++
		case c == '\x1b':
			end := sequenceEnd(line, i)
			if end < 0 {
				return width, i
			}
			i = end
		case c < utf8.RuneSelf:
			return width, i
		default:
			size := singleCell(line[i:])
			if size == 0 {
				return width, i
			}
			width++
			i += size
		}
	}
	return width, i
}

func sequenceEnd(line string, start int) int {
	if start+1 >= len(line) {
		return -1
	}
	switch line[start+1] {
	case '[':
		for i := start + 2; i < len(line); i++ {
			switch c := line[i]; {
			case c >= '0' && c <= ';':
			case c >= '@' && c <= '~':
				return i + 1
			default:
				return -1
			}
		}
	case ']':
		for i := start + 2; i < len(line); i++ {
			switch c := line[i]; {
			case c == '\a':
				return i + 1
			case c == '\x1b':
				if i+1 < len(line) && line[i+1] == '\\' {
					return i + 2
				}
				return -1
			case c < ' ' || c >= 0x7f:
				return -1
			}
		}
	}
	return -1
}

func singleCell(value string) int {
	r, size := utf8.DecodeRuneInString(value)
	if !standalone(r) {
		return 0
	}
	if size < len(value) && value[size] >= utf8.RuneSelf {
		if next, _ := utf8.DecodeRuneInString(value[size:]); !standalone(next) {
			return 0
		}
	}
	return size
}

const singles = "·•…–—‘’“”←↑→↓●○◆◇▸▾▴▹▿▵♛✓✗✕›‹×"

func standalone(r rune) bool {
	return r >= 0x2500 && r <= 0x259f || r >= 0x2800 && r <= 0x28ff || r >= 0xc0 && r <= 0x17f || strings.ContainsRune(singles, r)
}
