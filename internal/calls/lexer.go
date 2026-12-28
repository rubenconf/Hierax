package calls

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type cls byte

const (
	name cls = iota
	text
	number
	symbol
)

type token struct {
	cls  cls
	t    string
	line int
}

func isLetter(c byte) bool {
	return c == '_' || c >= 0x80 || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
}

type scanner struct {
	s         string
	i, line   int
	lineStart bool
	tokens    []token
}

func tokenize(s string) []token {
	x := &scanner{s: s, line: 1, lineStart: true}
	for x.i < len(x.s) {
		if !x.skip() {
			x.token()
			x.lineStart = false
		}
	}
	return x.tokens
}

func (x *scanner) advance(n int) {
	n = min(n, len(x.s)-x.i)
	x.line += strings.Count(x.s[x.i:x.i+n], "\n")
	x.i += n
}

func (x *scanner) put(c cls, text string, length int) {
	x.tokens = append(x.tokens, token{c, text, x.line})
	x.advance(length)
}

func (x *scanner) skip() bool {
	c, rest := x.s[x.i], x.s[x.i:]
	switch {
	case c == '\n':
		x.lineStart = true
		x.advance(1)
	case c == ' ' || c == '\t' || c == '\r':
		x.advance(1)
	case c == '#' && x.lineStart:
		x.advance(len(directive.FindString(rest)))
	case strings.HasPrefix(rest, "//"):
		line, _, _ := strings.Cut(rest, "\n")
		x.advance(len(line))
	case strings.HasPrefix(rest, "/*"):
		if n := strings.Index(rest[2:], "*/"); n >= 0 {
			x.advance(n + 4)
		} else {
			x.advance(len(rest))
		}
	default:
		return false
	}
	return true
}

func (x *scanner) token() {
	c, rest := x.s[x.i], x.s[x.i:]
	switch {
	case strings.HasPrefix(rest, `R"`):
		mark, _, found := strings.Cut(rest[2:], "(")
		end := strings.Index(rest, ")"+mark+`"`)
		if !found || end < 0 {
			x.advance(len(rest))
			return
		}
		x.put(text, rest[3+len(mark):end], end+len(mark)+2)
	case c == '"' || c == '\'':
		end := 1
		for end < len(rest) && rest[end] != c && rest[end] != '\n' {
			if rest[end] == '\\' {
				end++
			}
			end++
		}
		x.put(text, rest[1:min(end, len(rest))], end+1)
	case c >= '0' && c <= '9':
		x.word(number, func(c byte) bool { return isLetter(c) || c == '.' || c == '\'' })
	case isLetter(c):
		x.word(name, isLetter)
	default:
		n := 1
		if len(rest) > 1 && slices.Contains([]string{"::", "->", "==", "!=", "<=", ">=", "&&", "||"}, rest[:2]) {
			n = 2
		}
		x.put(symbol, rest[:n], n)
	}
}

func (x *scanner) word(c cls, belongs func(byte) bool) {
	n := 1
	for x.i+n < len(x.s) && belongs(x.s[x.i+n]) {
		n++
	}
	x.put(c, x.s[x.i:x.i+n], n)
}

var directive = regexp.MustCompile(`^(?:\\\r?\n|\\[^\n]|[^\n\\])*`)

var pair = map[string]string{"(": ")", "[": "]", "{": "}"}

func endOf(f []token, i int) int {
	deep := 0
	for ; i < len(f); i++ {
		if f[i].cls != symbol {
			continue
		}
		switch f[i].t {
		case "(", "[", "{":
			deep++
		case ")", "]", "}":
			if deep--; deep == 0 {
				return i
			}
		}
	}
	return len(f) - 1
}

func angles(f []token, i int) int {
	deep := 0
	for ; i < len(f); i++ {
		if f[i].cls != symbol {
			continue
		}
		switch f[i].t {
		case "<":
			deep++
		case ">":
			if deep--; deep == 0 {
				return i
			}
		case "(", "[", "{":
			i = endOf(f, i)
		case ";", ")", "]", "}", "&&", "||":
			return -1
		}
	}
	return -1
}

func is(f []token, i int, t string) bool {
	return i >= 0 && i < len(f) && f[i].cls != text && f[i].t == t
}
func isName(f []token, i int) bool { return i >= 0 && i < len(f) && f[i].cls == name }

func balance(f []token) []token {
	r, pile := make([]token, 0, len(f)), []string{}
	for _, x := range f {
		if x.cls == symbol {
			if c := pair[x.t]; c != "" {
				pile = append(pile, c)
			} else if x.t == ")" || x.t == "]" || x.t == "}" {
				if len(pile) == 0 || pile[len(pile)-1] != x.t {
					continue
				}
				pile = pile[:len(pile)-1]
			}
		}
		r = append(r, x)
	}
	for i := len(pile) - 1; i >= 0; i-- {
		r = append(r, token{symbol, pile[i], 0})
	}
	return r
}

func chunk(f []token, a, b int) []token {
	if b = min(b, len(f)); a < 0 || a >= b {
		return []token{}
	}
	return f[a:b]
}
