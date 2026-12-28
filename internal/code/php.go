package code

import (
	"regexp"
	"strings"
)

type tok struct {
	t            string
	l            int32
	k            byte
	interpolated bool
}

func letter(c byte) bool {
	return c == '_' || c >= 0x80 || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

var (
	docStart = regexp.MustCompile(`^<<<[ \t]*(["']?)([A-Za-z_]\w*)["']?\r?\n`)
	withVar  = regexp.MustCompile(`(?:^|[^\\])(?:\$[A-Za-z_{]|\{\$)`)
)

type lexing struct {
	s    string
	i, l int
	r    []tok
}

func lexer(text string) []tok {
	x := &lexing{s: text, l: 1, r: make([]tok, 0, len(text)/8)}
	x.skipHTML()
	for x.i < len(x.s) {
		if !x.skip() {
			x.token()
		}
	}
	return x.r
}

func (x *lexing) advance(n int) {
	n = min(n, len(x.s)-x.i)
	x.l += strings.Count(x.s[x.i:x.i+n], "\n")
	x.i += n
}

func (x *lexing) until(end string) int {
	if n := strings.Index(x.s[x.i:], end); n >= 0 {
		return n + len(end)
	}
	return len(x.s) - x.i
}

func (x *lexing) skipHTML() {
	for x.i < len(x.s) {
		x.advance(x.until("<?"))
		for _, opens := range []string{"php", "="} {
			if strings.HasPrefix(x.s[x.i:], opens) {
				x.advance(len(opens))
				return
			}
		}
	}
}

func (x *lexing) skip() bool {
	c, rest := x.s[x.i], x.s[x.i:]
	switch {
	case strings.IndexByte(" \t\r\n", c) >= 0:
		x.advance(1)
	case strings.HasPrefix(rest, "?>"):
		x.advance(2)
		x.skipHTML()
	case strings.HasPrefix(rest, "/*"):
		x.advance(2)
		x.advance(x.until("*/"))
	case strings.HasPrefix(rest, "//") || c == '#' && !strings.HasPrefix(rest, "#["):
		line, _, _ := strings.Cut(rest, "\n")
		line, _, _ = strings.Cut(line, "?>")
		x.advance(len(line))
	default:
		return false
	}
	return true
}

func (x *lexing) token() {
	c, rest := x.s[x.i], x.s[x.i:]
	beginsName := len(rest) > 1 && letter(rest[1])
	switch {
	case c == '\'' || c == '"' || c == '`':
		x.quoted(c)
	case strings.HasPrefix(rest, "<<<") && docStart.MatchString(rest):
		x.document(docStart.FindStringSubmatch(rest))
	case c == '$' && beginsName:
		x.word('v', func(i int) bool { return isWord(rest[i]) })
	case letter(c) || c == '\\' && beginsName:
		x.word('i', func(i int) bool { return isWord(rest[i]) || rest[i] == '\\' })
	case isDigit(c):
		x.word('n', func(i int) bool { return isWord(rest[i]) || rest[i] == '.' && i+1 < len(rest) && isDigit(rest[i+1]) })
	default:
		x.operator()
	}
}

func isWord(c byte) bool { return letter(c) || isDigit(c) }

func (x *lexing) word(kind byte, belongs func(i int) bool) {
	n := 1
	for x.i+n < len(x.s) && belongs(n) {
		n++
	}
	x.add(kind, x.s[x.i:x.i+n], n, false)
}

func (x *lexing) add(kind byte, text string, length int, dynamic bool) {
	x.r = append(x.r, tok{text, int32(x.l), kind, dynamic})
	x.advance(length)
}

func (x *lexing) quoted(quote byte) {
	rest, end := x.s[x.i:], 1
	for end < len(rest) && rest[end] != quote {
		if rest[end] == '\\' {
			end++
		}
		end++
	}
	end = min(end, len(rest))
	text, escaped := rest[1:end], `"`
	if quote == '\'' {
		escaped = `'`
	}
	dynamic := quote != '\'' && withVar.MatchString(text)
	x.add('s', strings.NewReplacer(`\`+escaped, escaped, `\\`, `\`).Replace(text), end+1, dynamic)
}

func (x *lexing) document(start []string) {
	opening, quote, name := start[0], start[1], start[2]
	body := x.s[x.i+len(opening):]
	end, after, at := len(body), len(body), 0
	for _, line := range strings.SplitAfter(body, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if left, ok := strings.CutPrefix(trimmed, name); ok && (left == "" || !isWord(left[0])) {
			end, after = at, at+len(line)-len(left)
			break
		}
		at += len(line)
	}
	text := body[:end]
	x.add('s', strings.TrimSuffix(text, "\n"), len(opening)+after, quote != "'" && withVar.MatchString(text))
}

func (x *lexing) operator() {
	for _, o := range []string{"?->", "->", "::", "=>", "#["} {
		if strings.HasPrefix(x.s[x.i:], o) {
			x.add('o', strings.TrimPrefix(o, "?"), len(o), false)
			return
		}
	}
	x.add('o', string(x.s[x.i]), 1, false)
}

type source struct {
	route string
	ts    []tok
	par   []int
	uses  map[string]string
	ns    string
}

func newSource(route, text string) *source {
	f := &source{route: route, ts: lexer(text), uses: map[string]string{}}
	f.par = make([]int, len(f.ts))
	var pile []int
	for i, t := range f.ts {
		f.par[i] = i
		if t.k != 'o' {
			continue
		}
		switch t.t {
		case "(", "[", "{", "#[":
			pile = append(pile, i)
		case ")", "]", "}":
			if n := len(pile); n > 0 {
				f.par[i], f.par[pile[n-1]] = pile[n-1], i
				pile = pile[:n-1]
			}
		}
	}
	for _, i := range pile {
		f.par[i] = len(f.ts) - 1
	}
	return f
}

func (f *source) is(i int, t string) bool {
	return i >= 0 && i < len(f.ts) && f.ts[i].k != 's' && f.ts[i].t == t
}
func (f *source) k(i int) byte {
	if i < 0 || i >= len(f.ts) {
		return 0
	}
	return f.ts[i].k
}

type stretch struct {
	n    string
	a, b int
}

func (f *source) parts(opens int) (r []stretch) {
	end := f.par[opens]
	put := func(a, b int) {
		if a < b {
			n := ""
			if f.k(a) == 'i' && f.is(a+1, ":") {
				n, a = f.ts[a].t, a+2
			}
			r = append(r, stretch{n, a, b})
		}
	}
	a := opens + 1
	for i := a; i < end; i++ {
		if f.ts[i].k == 'o' {
			switch f.ts[i].t {
			case "(", "[", "{", "#[":
				i = max(i, f.par[i])
			case ",":
				put(a, i)
				a = i + 1
			}
		}
	}
	put(a, end)
	return r
}

type call struct {
	n    string
	args []stretch
	i    int
	prop bool
}

func (f *source) chain(i int) (r []call, end int) {
	for (f.is(i, "->") || f.is(i, "::")) && f.k(i+1) == 'i' {
		c := call{n: f.ts[i+1].t, i: i + 1, prop: true}
		i += 2
		if f.is(i, "(") {
			c.prop, c.args = false, f.parts(i)
			i = f.par[i] + 1
		}
		r = append(r, c)
	}
	return r, i
}

func short(n string) string { return n[strings.LastIndex(n, `\`)+1:] }

func (f *source) resolve(n string) string {
	if strings.HasPrefix(n, `\`) {
		return n[1:]
	}
	a, rest, found := strings.Cut(n, `\`)
	if u, ok := f.uses[strings.ToLower(a)]; ok {
		if found {
			return u + `\` + rest
		}
		return u
	}
	if f.ns != "" {
		return f.ns + `\` + n
	}
	return n
}

func (f *source) text(x stretch) (string, bool) {
	if x.b-x.a == 3 && f.k(x.a) == 'i' && f.is(x.a+1, "::") && f.is(x.a+2, "class") {
		return f.resolve(f.ts[x.a].t), true
	}
	s := ""
	for i := x.a; i < x.b; i++ {
		if (i-x.a)%2 == 1 && f.is(i, ".") {
			continue
		}
		if (i-x.a)%2 == 1 || f.k(i) != 's' || f.ts[i].interpolated {
			return "", false
		}
		s += f.ts[i].t
	}
	return s, x.a < x.b
}

type par struct {
	key string
	v   stretch
}

func (f *source) list(x stretch) (r []par) {
	if !f.is(x.a, "[") && !(f.is(x.a, "array") && f.is(x.a+1, "(")) {
		return []par{{"", x}}
	}
	if !f.is(x.a, "[") {
		x.a++
	}
	for _, p := range f.parts(x.a) {
		k := ""
		for i := p.a; i < p.b; i++ {
			if f.is(i, "=>") {
				k, _ = f.text(stretch{"", p.a, i})
				p.a = i + 1
				break
			}
			if f.par[i] > i {
				i = f.par[i]
			}
		}
		r = append(r, par{k, p})
	}
	return r
}

func (f *source) texts(x stretch) (r []string) {
	for _, p := range f.list(x) {
		if s, ok := f.text(p.v); ok {
			r = append(r, s)
		}
	}
	return r
}
