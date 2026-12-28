package calls

import (
	"slices"
	"strings"
)

type kind struct {
	cls     *Class
	foreign string
	queue   string
	field   string
}

type Class struct {
	Name    string
	Site    string
	inside  *Class
	parents []string
	fields  map[string][]token
	inner   []*Class
}

func (c *Class) owner() *Class {
	for c.inside != nil {
		c = c.inside
	}
	return c
}

type Function struct {
	Owner   string
	Name    string
	Site    string
	CallsTo []Call
	Foreign []string
	Says    string

	ReadsOnly bool
	Loose     bool
	Starts    bool

	Print uint64

	Method bool
	Kind   string
	Table  string
	Writes bool
	Guess  bool

	Token, TokenSite string

	cls       *Class
	file      string
	givesBack []token
	params    []token
	begins    []token
	code      []token
	replaces  bool
	variables map[string]kind
}

type Call struct {
	To        *Function
	Site      string
	Sometimes bool
	Unsure    bool
	Spawns    bool
	SetsUp    bool
	Asks      bool
	Queue     string
	Columns   []string
}

type reader struct {
	file       string
	namespaces map[string]bool
	classes    map[string][]*Class
	functions  map[string][]*Function
	allOf      []*Function
	boots      []string
	triggers   []Trigger
	queues     []queueUse
}

func site(file string, line int) string { return file + ":" + itoa(line) }

func base(route string) string {
	route = route[strings.LastIndex(route, "/")+1:]
	b, _, _ := strings.Cut(route, ".")
	return b
}

func (l *reader) declarations(f []token, c *Class) {
	for i := 0; i < len(f); {
		switch {
		case is(f, i, ";") || is(f, i, "}"):
			i++
		case is(f, i, "namespace"):
			for i++; i < len(f) && !is(f, i, "{") && !is(f, i, ";") && !is(f, i, "="); i++ {
				if isName(f, i) {
					l.namespaces[f[i].t] = true
				}
			}
			if is(f, i, "{") {
				end := endOf(f, i)
				l.declarations(chunk(f, i+1, end), c)
				i = end + 1
			} else {
				i = untilDot(f, i)
			}
		case is(f, i, "extern") && i+2 < len(f) && f[i+1].cls == text && is(f, i+2, "{"):
			end := endOf(f, i+2)
			l.declarations(chunk(f, i+3, end), c)
			i = end + 1
		case is(f, i, "template") && is(f, i+1, "<"):
			i = max(angles(f, i+1), i+1) + 1
		case (is(f, i, "public") || is(f, i, "private") || is(f, i, "protected")) && is(f, i+1, ":"):
			i += 2
		case is(f, i, "using") || is(f, i, "typedef") || is(f, i, "friend") || is(f, i, "enum") || is(f, i, "static_assert"):
			i = untilDot(f, i)
		case is(f, i, "class") || is(f, i, "struct"):
			i = l.oneClass(f, i, c)
		default:
			i = l.member(f, i, c)
		}
	}
}

func untilDot(f []token, i int) int {
	for ; i < len(f) && !is(f, i, ";"); i++ {
		if f[i].cls == symbol && pair[f[i].t] != "" {
			i = endOf(f, i)
		}
	}
	return i + 1
}

func (l *reader) oneClass(f []token, i int, foreign *Class) int {
	j, n := i+1, ""
	for ; j < len(f) && !is(f, j, "{") && !is(f, j, ";") && !is(f, j, ":"); j++ {
		if is(f, j, "[") {
			j = endOf(f, j)
		} else if isName(f, j) && f[j].t != "final" {
			if n != "" && !is(f, j-1, "::") {
				return untilDot(f, i)
			}
			if is(f, j+1, "::") {
				if k := l.lookup(f[j].t, nil); k != nil {
					foreign = k
				}
			}
			n = f[j].t
		}
	}
	if !is(f, j, "{") && !is(f, j, ":") {
		return j + 1
	}
	c := &Class{Name: n, Site: site(l.file, f[i].line), inside: foreign, fields: map[string][]token{}}
	for ; j < len(f) && !is(f, j, "{"); j++ {
		if is(f, j, "<") {
			j = max(j, angles(f, j))
		} else if isName(f, j) && !is(f, j+1, "::") && !slices.Contains([]string{"public", "private", "protected", "virtual"}, f[j].t) {
			c.parents = append(c.parents, pathUntil(f, j))
		}
	}
	l.classes[n] = append(l.classes[n], c)
	if j >= len(f) {
		return j
	}
	end := endOf(f, j)
	l.declarations(chunk(f, j+1, end), c)
	return untilDot(f, end)
}

func pathUntil(f []token, j int) string {
	r := f[j].t
	for is(f, j-1, "::") {
		if !isName(f, j-2) {
			break
		}
		r = f[j-2].t + "::" + r
		j -= 2
	}
	return r
}

func (l *reader) member(f []token, i int, c *Class) int {
	begin := i
	for ; i < len(f); i++ {
		switch {
		case is(f, i, "<") && isName(f, i-1):
			if k := angles(f, i); k > 0 {
				i = k
			}
		case is(f, i, "["):
			i = endOf(f, i)
		case is(f, i, ";") || is(f, i, "=") || is(f, i, "{"):
			if c != nil && isName(f, i-1) && i-begin >= 2 {
				c.fields[f[i-1].t] = chunk(f, begin, i-1)
			}
			return untilDot(f, i)
		case is(f, i, "}"):
			return i + 1
		case is(f, i, "(") && isName(f, i-1):
			if strings.HasPrefix(f[i-1].t, "START_JUCE_APPLICATION") && isName(f, i+1) {
				l.boots = append(l.boots, f[i+1].t)
				return endOf(f, i) + 1
			}
			return l.fnName(f, begin, i, c)
		case is(f, i, "("):
			i = endOf(f, i)
		}
	}
	return i
}

func (l *reader) qualified(f []token, from, name int) (c *Class) {
	for ; from < name; from += 2 {
		if k := l.lookup(f[from].t, c); k != nil {
			c = k
		}
	}
	return c
}

func (l *reader) fnName(f []token, begin, i int, c *Class) int {
	n, from := f[i-1].t, i-1
	for is(f, from-1, "::") && isName(f, from-2) {
		from -= 2
	}
	if c == nil {
		c = l.qualified(f, from, i-1)
	}
	if is(f, i-2, "~") {
		n = "~" + n
		from--
	}
	end := endOf(f, i)
	x := &Function{Name: n, Site: site(l.file, f[i-1].line), cls: c, file: l.file, givesBack: chunk(f, begin, from), params: chunk(f, i+1, end)}
	j := end + 1
	for ; j < len(f) && !is(f, j, "{") && !is(f, j, ";"); j++ {
		switch {
		case is(f, j, "const"):
			x.ReadsOnly = true
		case is(f, j, "override") || is(f, j, "final"):
			x.replaces = true
		case is(f, j, "->"):
			x.givesBack = f[j+1:]
			if k := slices.IndexFunc(x.givesBack, func(t token) bool { return t.t == "{" || t.t == ";" }); k >= 0 {
				x.givesBack = x.givesBack[:k]
			}
		case is(f, j, "="):
			j = untilDot(f, j) - 2
		case is(f, j, "("):
			j = endOf(f, j)
		case is(f, j, ":"):
			k := j + 1
			for k < len(f) {
				for k < len(f) && !is(f, k, "(") && !is(f, k, "{") {
					k++
				}
				k = endOf(f, k) + 1
				if !is(f, k, ",") {
					break
				}
				k++
			}
			x.begins = f[j+1 : min(k, len(f))]
			j = k - 1
		}
	}
	if is(f, j, "{") {
		end := endOf(f, j)
		x.code = chunk(f, j+1, end)
		if x.code == nil {
			x.code = []token{}
		}
		j = end
	}
	l.functions[n] = append(l.functions[n], x)
	l.allOf = append(l.allOf, x)
	return j + 1
}
