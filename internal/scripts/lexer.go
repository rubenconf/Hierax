package scripts

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type token struct {
	t     string
	l     int32
	col   int32
	k     byte
	first bool
	maybe bool
}

type lexer struct {
	s    string
	i, l int
	at   int
	py   bool
	out  []token
	open bool
}

func lex(s string, py bool) []token {
	x := &lexer{s: s, l: 1, py: py, open: true, out: make([]token, 0, len(s)/8)}
	x.read(len(s))
	return x.out
}

func (x *lexer) add(k byte, t string) {
	x.out = append(x.out, token{k: k, t: t, l: int32(x.l), col: int32(x.i - x.at), first: x.open})
	x.open = false
}

func (x *lexer) read(end int) {
	for x.i < end {
		c := x.s[x.i]
		rest := x.s[x.i:end]
		switch {
		case c == '\n':
			x.i++
			x.l++
			x.at, x.open = x.i, true
		case c <= ' ' || c == '\\':
			x.i++
		case x.py && c == '#':
			x.skip(rest, "\n", 0)
		case !x.py && strings.HasPrefix(rest, "//"):
			x.skip(rest, "\n", 0)
		case !x.py && strings.HasPrefix(rest, "/*"):
			x.skip(rest, "*/", 2)
		case c == '"' || c == '\'' || c == '`' && !x.py:
			x.text("", end)
		case c == '/' && !x.py && x.canBeRegexp() && x.regexp(rest):
		case isLetter(rest):
			n := 1
			for n < len(rest) && (isLetter(rest[n:]) || isDigit(rest[n])) {
				n++
			}
			w := rest[:n]
			if x.py && n <= 2 && n < len(rest) && (rest[n] == '"' || rest[n] == '\'') && strings.Trim(strings.ToLower(w), "rbfu") == "" {
				x.text(strings.ToLower(w), end)
				continue
			}
			x.add('i', w)
			x.i += n
		case isDigit(c):
			n := 1
			for n < len(rest) && (isLetter(rest[n:]) || isDigit(rest[n]) || rest[n] == '.' && n+1 < len(rest) && isDigit(rest[n+1])) {
				n++
			}
			x.add('n', rest[:n])
			x.i += n
		default:
			x.sign(rest)
		}
	}
}

func (x *lexer) sign(rest string) {
	if !x.py {
		switch {
		case strings.HasPrefix(rest, "?.(") || strings.HasPrefix(rest, "?.["):
			x.i += 2
			return
		case strings.HasPrefix(rest, "?.") && len(rest) > 2 && !isDigit(rest[2]):
			x.add('p', ".")
			x.out[len(x.out)-1].maybe = true
			x.i += 2
			return
		case strings.HasPrefix(rest, "!."):
			x.i++
			return
		}
	}
	for _, s := range []string{"...", "===", "!==", "=>", "->", "==", "!=", "<=", ">=", "&&", "||", "??", ":=", "+=", "-="} {
		if strings.HasPrefix(rest, s) {
			x.add('p', s)
			x.i += len(s)
			return
		}
	}
	_, n := utf8.DecodeRuneInString(rest)
	if x.py && strings.Contains(")]}", rest[:n]) {
		x.open = false
	}
	x.add('p', rest[:n])
	x.i += n
}

func (x *lexer) skip(rest, end string, more int) {
	n := strings.Index(rest, end)
	if n < 0 {
		x.i += len(rest)
		return
	}
	if lines := strings.Count(rest[:n], "\n"); lines > 0 {
		x.l += lines
		x.at = x.i + strings.LastIndex(rest[:n], "\n") + 1
	}
	x.i += n + more
}

func (x *lexer) canBeRegexp() bool {
	if len(x.out) == 0 {
		return true
	}
	b := x.out[len(x.out)-1]
	return b.k == 'p' && !strings.Contains(")]}<", b.t) || b.t == "return" || b.t == "typeof"
}

func (x *lexer) regexp(rest string) bool {
	class := false
	for n := 1; n < len(rest) && rest[n] != '\n'; n++ {
		switch rest[n] {
		case '\\':
			n++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				for n++; n < len(rest) && isLetter(rest[n:]); n++ {
				}
				x.add('n', rest[:n])
				x.i += n
				return true
			}
		}
	}
	return false
}

func (x *lexer) text(prefix string, end int) {
	start, line, at, open := x.i, x.l, x.at, x.open
	i := x.i + len(prefix)
	q := x.s[i : i+1]
	if x.py && strings.HasPrefix(x.s[i:end], strings.Repeat(q, 3)) {
		q = strings.Repeat(q, 3)
	}
	var b strings.Builder
	var inside [][3]int
	formatted := q == "`" || strings.Contains(prefix, "f")
	for i += len(q); i < end; i++ {
		c := x.s[i]
		switch {
		case strings.HasPrefix(x.s[i:end], q):
			i += len(q)
			x.out = append(x.out, token{k: 's', t: b.String(), l: int32(line), col: int32(start - at), first: open})
			x.open = false
			if len(inside) > 0 {
				after, afterLine, afterAt := i, x.l, x.at
				x.out = append(x.out, token{k: 'p', t: "(", l: int32(line)})
				for _, s := range inside {
					x.i, x.l = s[0], s[2]
					x.read(s[1])
					x.out = append(x.out, token{k: 'p', t: ",", l: int32(x.l)})
				}
				x.out = append(x.out, token{k: 'p', t: ")", l: int32(afterLine)})
				i, x.l, x.at, x.open = after, afterLine, afterAt, false
			}
			x.i = i
			return
		case c == '\\' && i+1 < end:
			if x.s[i+1] == '\n' {
				x.l++
				x.at = i + 2
			} else {
				b.WriteByte(x.s[i+1])
			}
			i++
		case c == '\n' && len(q) == 1 && q != "`":
			x.l, x.at = line, at
			x.i = start
			x.add('p', x.s[start:start+1])
			x.i = start + 1
			return
		case formatted && (c == '$' && i+1 < end && x.s[i+1] == '{' || c == '{' && x.py):
			from := i + 1
			if c == '$' {
				from++
			}
			if x.py && x.s[from:min(from+1, end)] == "{" {
				b.WriteByte('{')
				i++
				continue
			}
			to, depth := from, 1
			for ; to < end; to++ {
				if x.s[to] == '{' {
					depth++
				} else if x.s[to] == '}' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			inside = append(inside, [3]int{from, to, x.l})
			x.l += strings.Count(x.s[from:to], "\n")
			b.WriteString("{}")
			i = to
		default:
			if c == '\n' {
				x.l++
				x.at = i + 1
			}
			b.WriteByte(c)
		}
	}
	x.i = end
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isLetter(s string) bool {
	c := s[0]
	if c < utf8.RuneSelf {
		return c == '_' || c == '$' || c == '#' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || !utf8.RuneStart(c)
}

func pairs(ts []token) (par, up []int) {
	par, up = make([]int, len(ts)), make([]int, len(ts))
	var open []int
	closes := map[string]string{")": "(", "]": "[", "}": "{"}
	for i, t := range ts {
		par[i], up[i] = i, -1
		if len(open) > 0 {
			up[i] = open[len(open)-1]
		}
		if t.k != 'p' {
			continue
		}
		switch t.t {
		case "(", "[", "{":
			open = append(open, i)
			par[i] = len(ts) - 1
		case ")", "]", "}":
			for n := len(open) - 1; n >= 0 && n >= len(open)-3; n-- {
				if ts[open[n]].t == closes[t.t] {
					par[open[n]], par[i] = i, open[n]
					open = open[:n]
					up[i] = -1
					if n > 0 {
						up[i] = open[n-1]
					}
					break
				}
			}
		}
	}
	return par, up
}
