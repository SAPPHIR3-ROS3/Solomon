package shellscope

import (
	"os"
	"strings"
)

type word struct {
	text    string
	cut     int
	dynamic bool
}

type reader struct {
	*analyzer
	text     string
	pos      int
	current  strings.Builder
	started  bool
	cut      int
	dynamic  bool
	redirect string
	words    []word
	outputs  []word
	heredocs []string
}

func (a *analyzer) parse(script string) {
	r := &reader{analyzer: a, text: script, cut: -1}
	var saved []*analyzer
	for r.pos < len(r.text) && !a.scope.Unknown {
		c := r.text[r.pos]
		switch {
		case c == '\n':
			r.endCommand()
			r.pos++
			r.skipHeredocs()
			continue
		case c == ' ' || c == '\t' || c == '\r':
			r.endWord()
		case c == '#' && !r.started:
			for r.pos < len(r.text) && r.text[r.pos] != '\n' {
				r.pos++
			}
			continue
		case c == '&' && r.next(1) == '>':
			r.endWord()
			r.pos++
			continue
		case c == ';' || c == '&' || c == '|':
			r.endCommand()
		case c == '(':
			if r.started || len(r.words) > 0 {
				a.scope.Unknown = true
				return
			}
			saved = append(saved, a.child())
		case c == ')':
			r.endCommand()
			if len(saved) == 0 {
				a.scope.Unknown = true
				return
			}
			last := saved[len(saved)-1]
			saved = saved[:len(saved)-1]
			a.cwd, a.cwdKnown, a.vars = last.cwd, last.cwdKnown, last.vars
		case c == '<' || c == '>':
			r.readRedirect(c)
			continue
		default:
			r.readCharacter(c)
			continue
		}
		r.pos++
	}
	r.endCommand()
}

func (r *reader) next(offset int) byte {
	if r.pos+offset < len(r.text) {
		return r.text[r.pos+offset]
	}
	return 0
}

func (r *reader) add(text string) {
	r.current.WriteString(text)
	r.started = true
}

func (r *reader) mark(dynamic bool) {
	r.started = true
	r.dynamic = r.dynamic || dynamic && r.cut < 0
	if r.cut < 0 {
		r.cut = r.current.Len()
	}
}

func (r *reader) readCharacter(c byte) {
	switch c {
	case '\\':
		if r.next(1) != '\n' && r.pos+1 < len(r.text) {
			r.add(r.text[r.pos+1 : r.pos+2])
		}
		r.pos += 2
	case '\'':
		end := strings.IndexByte(r.text[r.pos+1:], '\'')
		if end < 0 {
			r.scope.Unknown = true
			return
		}
		r.add(r.text[r.pos+1 : r.pos+1+end])
		r.pos += end + 2
	case '"':
		r.readQuoted()
	case '$', '`':
		r.readExpansion()
	case '*', '?', '[', '{':
		if c != '{' || r.next(1) != '}' && r.next(1) != ' ' && r.next(1) != '\n' {
			if r.started || c == '*' || c == '?' || c == '{' {
				r.mark(false)
			}
		}
		r.add(string(c))
		r.pos++
	case '~':
		if !r.started && (r.next(1) == '/' || strings.IndexByte(" \t\n;", r.next(1)) >= 0 || r.next(1) == 0) {
			if home, err := os.UserHomeDir(); err == nil {
				r.add(home)
				r.pos++
				return
			}
		}
		r.add("~")
		r.pos++
	default:
		r.add(r.text[r.pos : r.pos+1])
		r.pos++
	}
}

func (r *reader) readQuoted() {
	r.started = true
	r.pos++
	for r.pos < len(r.text) {
		switch c := r.text[r.pos]; c {
		case '"':
			r.pos++
			return
		case '\\':
			if strings.IndexByte("\"\\$`\n", r.next(1)) < 0 {
				r.add("\\")
			}
			if r.pos+1 < len(r.text) && r.next(1) != '\n' {
				r.add(r.text[r.pos+1 : r.pos+2])
			}
			r.pos += 2
		case '$', '`':
			r.readExpansion()
			if r.scope.Unknown {
				return
			}
		default:
			r.add(r.text[r.pos : r.pos+1])
			r.pos++
		}
	}
	r.scope.Unknown = true
}

func (r *reader) readExpansion() {
	if r.text[r.pos] == '`' {
		end := strings.IndexByte(r.text[r.pos+1:], '`')
		if end < 0 {
			r.scope.Unknown = true
			return
		}
		r.addSubstitution(r.text[r.pos+1 : r.pos+1+end])
		r.pos += end + 2
		return
	}
	switch c := r.next(1); {
	case c == '(':
		end := closing(r.text, r.pos+2)
		if end < 0 {
			r.scope.Unknown = true
			return
		}
		if r.next(2) == '(' {
			r.mark(true)
		} else {
			r.addSubstitution(r.text[r.pos+2 : end])
		}
		r.pos = end + 1
	case c == '{':
		end := strings.IndexByte(r.text[r.pos:], '}')
		if end < 0 || strings.ContainsAny(r.text[r.pos+2:r.pos+end], "$`\"'") {
			r.scope.Unknown = true
			return
		}
		r.addVariable(r.text[r.pos+2 : r.pos+end])
		r.pos += end + 1
	case isNameByte(c):
		end := r.pos + 1
		for end < len(r.text) && isNameByte(r.text[end]) {
			end++
		}
		if c >= '0' && c <= '9' {
			end = r.pos + 2
		}
		r.addVariable(r.text[r.pos+1 : end])
		r.pos = end
	case c != 0 && strings.IndexByte("?@*#$!-", c) >= 0:
		r.mark(true)
		r.pos += 2
	case c == '\'' || c == '"':
		r.pos++
	default:
		r.add("$")
		r.pos++
	}
}

func (r *reader) addSubstitution(script string) {
	if value, ok := r.substitute(script); ok {
		r.add(value)
		return
	}
	r.mark(true)
}

func (r *reader) addVariable(name string) {
	if value, ok := r.lookup(name); ok {
		r.add(value)
		return
	}
	r.mark(true)
}

func (r *reader) readRedirect(c byte) {
	if strings.Trim(r.current.String(), "0123456789") == "" && r.cut < 0 {
		r.current.Reset()
		r.started = false
	}
	r.endWord()
	rest := r.text[r.pos:]
	if len(rest) > 1 && rest[1] == '(' {
		end := closing(r.text, r.pos+2)
		if end < 0 {
			r.scope.Unknown = true
			return
		}
		r.nested(r.text[r.pos+2 : end])
		r.mark(true)
		r.pos = end + 1
		return
	}
	for _, operator := range []string{"<<<", "<<-", "<<", "<>", "<&", "<", ">>", ">|", ">&", ">"} {
		if !strings.HasPrefix(rest, operator) {
			continue
		}
		r.pos += len(operator)
		switch {
		case operator == "<<" || operator == "<<-":
			r.redirect = "heredoc"
		case c == '>' || operator == "<>":
			r.redirect = operator
		default:
			r.redirect = "input"
		}
		return
	}
}

func (r *reader) endWord() {
	if !r.started {
		return
	}
	w := word{text: r.current.String(), cut: r.cut, dynamic: r.dynamic}
	redirect := r.redirect
	r.current.Reset()
	r.started, r.cut, r.dynamic, r.redirect = false, -1, false, ""
	switch redirect {
	case "":
		r.words = append(r.words, w)
	case "heredoc":
		r.heredocs = append(r.heredocs, w.text)
	case "input":
	case ">&":
		if strings.Trim(w.text, "0123456789-") != "" || w.dynamic {
			r.outputs = append(r.outputs, w)
		}
	default:
		r.outputs = append(r.outputs, w)
	}
}

func (r *reader) endCommand() {
	r.endWord()
	words, outputs := r.words, r.outputs
	r.words, r.outputs = nil, nil
	for _, output := range outputs {
		r.write(output)
	}
	r.run(words)
}

func (r *reader) skipHeredocs() {
	for _, delimiter := range r.heredocs {
		body := r.pos
		found := false
		for r.pos < len(r.text) && !found {
			end := strings.IndexByte(r.text[r.pos:], '\n')
			line := r.text[r.pos:]
			if end >= 0 {
				line = r.text[r.pos : r.pos+end]
				r.pos += end + 1
			} else {
				r.pos = len(r.text)
			}
			found = strings.TrimLeft(line, "\t") == delimiter
		}
		if !found || strings.Contains(r.text[body:r.pos], "$(") || strings.Contains(r.text[body:r.pos], "`") {
			r.scope.Unknown = true
		}
	}
	r.heredocs = nil
}

func closing(text string, start int) int {
	depth := 1
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '\'':
			end := strings.IndexByte(text[i+1:], '\'')
			if end < 0 {
				return -1
			}
			i += end + 1
		case '"':
			for i++; i < len(text) && text[i] != '"'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
