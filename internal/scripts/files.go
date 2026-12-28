package scripts

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type File struct{ Path, Text string }

type span struct{ a, b int }

type source struct {
	p        *project
	path     string
	py       bool
	ts       []token
	par, up  []int
	imports  map[string]imported
	funcs    map[string]*function
	classes  map[string]*class
	vars     map[string]span
	inner    map[string]span
	exports  map[string]string
	again    []string
	isScreen bool
	mcp      bool
}

type imported struct{ from, name string }

type function struct {
	f      *source
	name   string
	cls    *class
	params span
	body   span
	gives  string
	l      int
	decos  []int
	others []span
}

type class struct {
	f       *source
	name    string
	l       int
	parents []span
	methods map[string]*function
	props   map[string]kind
	attrs   map[string]span
	decos   []int
	body    span
	isTable bool
	object  bool
}

type kind struct{ name, of string }

func (f *source) is(i int, t string) bool {
	return i >= 0 && i < len(f.ts) && f.ts[i].t == t && f.ts[i].k != 's'
}
func (f *source) k(i int) byte {
	if i < 0 || i >= len(f.ts) {
		return 0
	}
	return f.ts[i].k
}
func (f *source) site(i int) string {
	return f.path + ":" + strconv.Itoa(int(f.ts[min(i, len(f.ts)-1)].l))
}

var (
	script   = regexp.MustCompile(`(?is)<script[^>]*>(.*?)</script>`)
	notNames = regexp.MustCompile(`^(if|for|while|switch|catch|return|function|class|new|await|typeof|else|do|try|with|elif|and|or|not|in|is|lambda|yield|raise|assert|import|from|export|default|const|let|var|async|def|del|print|super|throw|void|case|delete|instanceof|of)$`)
	modifier = regexp.MustCompile(`^(public|private|protected|readonly|static|async|override|abstract|declare|get|set|accessor)$`)
)

func newSource(a File) *source {
	f := &source{path: a.Path, py: path.Ext(a.Path) == ".py", imports: map[string]imported{}, funcs: map[string]*function{}, classes: map[string]*class{},
		vars: map[string]span{}, inner: map[string]span{}, exports: map[string]string{}}
	text := a.Text
	f.mcp = aboutMCP.MatchString(text)
	switch path.Ext(a.Path) {
	case ".vue", ".svelte":
		f.isScreen = true
		var b strings.Builder
		at := 0
		for _, m := range script.FindAllStringSubmatchIndex(text, -1) {
			b.WriteString(strings.Repeat("\n", strings.Count(text[at:m[2]], "\n")))
			b.WriteString(text[m[2]:m[3]])
			at = m[3]
		}
		text = b.String()
	case ".tsx", ".jsx":
		f.isScreen = true
	}
	f.ts = lex(text, f.py)
	f.par, f.up = pairs(f.ts)
	if f.py {
		f.python()
	} else {
		f.javascript()
	}
	return f
}

func (f *source) parts(open int) []span {
	if open < 0 || open >= len(f.ts) {
		return nil
	}
	return f.split(span{open + 1, f.par[open]}, ",")
}

func (f *source) split(s span, by string) (r []span) {
	a := s.a
	for i := s.a; i < s.b; i++ {
		if f.is(i, "(") || f.is(i, "[") || f.is(i, "{") {
			i = f.par[i]
		} else if f.is(i, by) {
			if i > a {
				r = append(r, span{a, i})
			}
			a = i + 1
		}
	}
	if a < s.b {
		r = append(r, span{a, s.b})
	}
	return r
}

func (f *source) text(s span) (string, bool) {
	if s.a >= s.b || s.b > len(f.ts) {
		return "", false
	}
	r, any := "", false
	for i := s.a; i < s.b; i++ {
		switch {
		case f.k(i) == 's':
			r, any = r+f.ts[i].t, true
			if f.is(i+1, "(") {
				i = f.par[i+1]
			}
		case f.is(i, "+"):
		case i > s.a && f.is(i-1, "+") || i == s.a && f.k(i) == 'i' && f.has(s, "+"):
			r += "{}"
			for i+1 < s.b && !f.is(i+1, "+") {
				i++
			}
		case f.is(i, "as") && f.is(i+1, "const"):
			return r, any
		default:
			return "", false
		}
	}
	return r, any
}

func (f *source) has(s span, t string) bool {
	for i := s.a; i < s.b; i++ {
		if f.is(i, t) {
			return true
		}
	}
	return false
}

func (f *source) typeAt(i, end int) kind {
	var r kind
	for ; i < end; i++ {
		if f.k(i) == 's' && f.py {
			return kind{name: f.ts[i].t}
		}
		if f.k(i) != 'i' {
			if r.name != "" {
				return r
			}
			continue
		}
		n := f.ts[i].t
		for f.is(i+1, ".") && f.k(i+2) == 'i' {
			i += 2
			n = f.ts[i].t
		}
		if !f.is(i+1, "<") && !f.is(i+1, "[") {
			if r.name = n; r.name != "None" {
				return r
			}
			r.name = ""
			continue
		}
		inside := f.typeAt(i+2, end)
		switch n {
		case "Promise", "Annotated", "Optional", "Awaited", "Readonly", "Partial", "Awaitable", "Mapped":
			return inside
		}
		return kind{n, inside.name}
	}
	return r
}

func (f *source) decorators(i int) (r []int) {
	for i--; i > 0; i-- {
		for i > 0 && f.k(i) == 'i' && (modifier.MatchString(f.ts[i].t) || f.is(i, "export") || f.is(i, "default")) && !f.is(i-1, "@") && !f.is(i-1, ".") {
			i--
		}
		if f.is(i, ")") {
			i = f.par[i] - 1
		}
		for f.is(i-1, ".") {
			i -= 2
		}
		if f.k(i) != 'i' || !f.is(i-1, "@") {
			return r
		}
		r = append(r, i)
		i--
	}
	return r
}

func (f *source) javascript() {
	for i := 0; i < len(f.ts); i++ {
		if f.k(i) != 'i' || f.is(i-1, ".") {
			continue
		}
		top := f.up[i] < 0
		switch f.ts[i].t {
		case "import":
			if top && !f.is(i+1, "(") {
				i = f.imported(i)
			}
		case "export":
			if top {
				f.exported(i)
			}
		case "function":
			n := i + 1
			if f.is(n, "*") {
				n++
			}
			if f.k(n) != 'i' || !top {
				continue
			}
			f.funcs[f.ts[n].t] = f.functionAt(n, f.ts[n].t, nil)
		case "class":
			if f.k(i+1) == 'i' && !f.is(i+1, "extends") {
				i = f.classAt(i)
			}
		case "enum":
			if f.k(i+1) == 'i' {
				f.object(f.ts[i+1].t, i+2)
			}
		case "const", "let", "var":
			f.declared(i+1, top)
		case "module":
			if f.is(i+1, ".") && f.is(i+2, "exports") && f.is(i+3, "=") {
				f.value("default", i+4)
			}
		case "exports":
			if f.is(i+1, ".") && f.is(i+3, "=") {
				f.value(f.ts[i+2].t, i+4)
			}
		}
		if f.is(i-1, "exports") && f.is(i+1, "=") {
			f.value(f.ts[i].t, i+2)
		}
	}
	for i := range f.ts {
		if f.is(i, "exports") && f.is(i-1, ".") && f.is(i+1, ".") && f.is(i+3, "=") {
			f.value(f.ts[i+2].t, i+4)
		}
	}
}

func (f *source) functionAt(n int, name string, c *class) *function {
	m := &function{f: f, name: name, cls: c, l: int(f.ts[n].l)}
	open := n
	for open < len(f.ts) && !f.is(open, "(") {
		open++
	}
	if open >= len(f.ts) {
		return m
	}
	m.params = span{open + 1, f.par[open]}
	i := f.par[open] + 1
	if f.is(i, ":") {
		m.gives = f.typeAt(i+1, len(f.ts)).name
		for i++; i < len(f.ts); i++ {
			if f.is(i, ";") || f.is(i, "=>") {
				break
			}
			if f.is(i, "{") {
				if b := f.ts[i-1]; b.k == 'i' || strings.Contains(">]})", b.t) {
					break
				}
			}
			if f.is(i, "{") || f.is(i, "(") || f.is(i, "[") {
				i = f.par[i]
			}
		}
	}
	if f.is(i, "=>") {
		i++
	}
	if f.is(i, "{") {
		m.body = span{i, f.par[i]}
	} else if f.is(i-1, "=>") {
		m.body = span{i, f.ends(i)}
	}
	return m
}

func (f *source) ends(i int) int {
	from := f.up[min(i, len(f.ts)-1)]
	for a := i; i < len(f.ts); i++ {
		t := f.ts[i]
		if f.is(i, ";") || f.is(i, ",") || i > a && f.up[i] != from && strings.Contains(")]}", t.t) && t.k == 'p' {
			return i
		}
		if t.first && i > a && !(t.k == 'p' && !strings.Contains("@({[", t.t)) {
			if b := f.ts[i-1]; b.k != 'p' || strings.Contains(")]}", b.t) {
				return i
			}
		}
		if f.is(i, "(") || f.is(i, "[") || f.is(i, "{") {
			i = f.par[i]
		}
	}
	return i
}

func (f *source) declared(i int, top bool) {
	if f.is(i, "{") || f.is(i, "[") {
		if j := f.par[i] + 1; f.is(j, "=") && top {
			if from, ok := f.required(j + 1); ok {
				for _, p := range f.parts(i) {
					f.imports[f.ts[p.b-1].t] = imported{from, f.ts[p.a].t}
				}
			}
		}
		return
	}
	if f.k(i) != 'i' {
		return
	}
	n, j := f.ts[i].t, i+1
	if f.is(j, ":") {
		for j < len(f.ts) && !f.is(j, "=") && !f.is(j, ";") && !(f.ts[j].first && f.up[j] == f.up[i]) {
			if f.is(j, "{") || f.is(j, "(") {
				j = f.par[j]
			}
			j++
		}
	}
	if !f.is(j, "=") {
		return
	}
	if !top {
		if _, already := f.inner[n]; !already {
			f.inner[n] = span{j + 1, f.ends(j + 1)}
		}
		return
	}
	if from, ok := f.required(j + 1); ok && f.par[j+2]+1 >= f.ends(j+1) {
		f.imports[n] = imported{from, "default"}
		return
	}
	f.value(n, j+1)
}

func (f *source) required(i int) (string, bool) {
	if f.is(i, "require") && f.is(i+1, "(") && f.k(i+2) == 's' {
		return f.ts[i+2].t, true
	}
	return "", false
}

func (f *source) value(n string, i int) {
	s := span{i, f.ends(i)}
	f.vars[n] = s
	if f.is(i, "{") {
		f.object(n, i)
		return
	}
	if f.is(i, "class") {
		f.classNamed(n, i, i+1)
		return
	}
	for j := i; j < s.b; j++ {
		if f.is(j, "(") && f.is(f.par[j]+1, "=>") {
			j = f.par[j] + 1
		}
		if f.is(j, "=>") || f.is(j, "function") {
			m := &function{f: f, name: n, l: int(f.ts[max(0, i-2)].l), body: s}
			if f.is(i, "async") {
				i++
			}
			if f.is(i, "function") || f.is(i, "(") {
				if g := f.functionAt(i, n, nil); g.body.b > 0 {
					g.l = m.l
					m = g
				}
			}
			f.funcs[n] = m
			return
		}
		if f.is(j, "{") && j > i {
			j = f.par[j]
		}
	}
}

func (f *source) object(n string, i int) {
	if !f.is(i, "{") {
		return
	}
	c := &class{f: f, name: n, l: int(f.ts[i].l), methods: map[string]*function{}, props: map[string]kind{}, attrs: map[string]span{}, body: span{i, f.par[i]}, object: true}
	for _, p := range f.parts(i) {
		j := p.a
		for f.is(j, "async") || f.is(j, "*") {
			j++
		}
		if f.k(j) != 'i' {
			continue
		}
		name := f.ts[j].t
		switch {
		case f.is(j+1, "("):
			c.methods[name] = f.functionAt(j, name, c)
		case f.is(j+1, ":") || f.is(j+1, "="):
			c.attrs[name] = span{j + 2, p.b}
			if k := j + 2; f.has(span{k, p.b}, "=>") || f.is(k, "function") || f.is(k, "async") {
				if f.is(k, "async") {
					k++
				}
				m := f.functionAt(k, name, c)
				m.l = int(f.ts[j].l)
				if m.body.b == 0 || m.body.b > p.b {
					m.body = span{j + 2, p.b}
				}
				c.methods[name] = m
			}
		case p.b == j+1:
			c.attrs[name] = span{j, p.b}
		}
	}
	f.classes[n] = c
}

func (f *source) classAt(i int) int { return f.classNamed(f.ts[i+1].t, i, i+2) }

func (f *source) classNamed(n string, i, j int) int {
	c := &class{f: f, name: n, l: int(f.ts[i].l), methods: map[string]*function{}, props: map[string]kind{}, attrs: map[string]span{}, decos: f.decorators(i)}
	for ; j < len(f.ts) && !f.is(j, "{"); j++ {
		if f.is(j, "extends") || f.is(j, "implements") {
			e := j + 1
			for e < len(f.ts) && !f.is(e, "{") && !f.is(e, "implements") {
				e++
			}
			if f.is(j, "extends") {
				c.parents = append(c.parents, span{j + 1, e})
			}
			j = e - 1
		}
	}
	if j >= len(f.ts) {
		return j
	}
	c.body = span{j, f.par[j]}
	for k := j + 1; k < c.body.b; k++ {
		if f.is(k, "@") {
			for k++; f.is(k+1, "."); k += 2 {
			}
			if f.is(k+1, "(") {
				k = f.par[k+1]
			}
			continue
		}
		if f.k(k) != 'i' || modifier.MatchString(f.ts[k].t) && f.k(k+1) == 'i' {
			continue
		}
		name := f.ts[k].t
		if f.is(k+1, "(") || f.is(k+1, "<") {
			m := f.functionAt(k, name, c)
			m.decos = f.decorators(k)
			if m.body.b > 0 {
				c.methods[name] = m
				if name == "constructor" {
					f.injected(c, m)
				}
				k = m.body.b
			}
			continue
		}
		e := f.ends(k)
		if f.is(k+1, ":") || f.is(k+1, "?") {
			c.props[name] = f.typeAt(k+2, e)
		}
		for v := k; v < e; v++ {
			if f.is(v, "=") {
				c.attrs[name] = span{v + 1, e}
				if f.has(span{v, e}, "=>") {
					a := v + 1
					if f.is(a, "async") {
						a++
					}
					m := f.functionAt(a, name, c)
					if m.l = int(f.ts[k].l); m.body.b == 0 {
						m.body = span{v + 1, e}
					}
					c.methods[name] = m
				}
				break
			}
		}
		k = max(k, e-1)
	}
	f.classes[n] = c
	return c.body.b
}

func (f *source) injected(c *class, m *function) {
	for _, p := range f.split(m.params, ",") {
		for i := p.a; i < p.b; i++ {
			if f.is(i, ":") && f.k(i-1) == 'i' {
				n := f.ts[i-1].t
				t := f.typeAt(i+1, p.b)
				if modifier.MatchString(f.ts[max(0, i-2)].t) {
					c.props[n] = t
				}
				for k := m.body.a; k < m.body.b; k++ {
					if f.is(k, "this") && f.is(k+3, "=") && f.is(k+4, n) {
						c.props[f.ts[k+2].t] = t
					}
				}
				break
			}
		}
	}
}

func (f *source) imported(i int) int {
	from, end := "", i
	for ; end < len(f.ts) && end < i+400; end++ {
		if f.k(end) == 's' {
			from = f.ts[end].t
			break
		}
	}
	if from == "" || f.is(i+1, "type") && !f.is(i+2, ",") && !f.is(i+2, "from") {
		return i
	}
	for j := i + 1; j < end; j++ {
		switch {
		case f.is(j, "*") && f.is(j+1, "as"):
			f.imports[f.ts[j+2].t] = imported{from, "*"}
			j += 2
		case f.is(j, "{"):
			for _, p := range f.parts(j) {
				f.imports[f.ts[p.b-1].t] = imported{from, f.ts[p.b-1].t}
				if p.b-p.a >= 3 && f.is(p.b-2, "as") {
					f.imports[f.ts[p.b-1].t] = imported{from, f.ts[p.b-3].t}
				}
			}
			j = f.par[j]
		case f.k(j) == 'i' && !f.is(j, "from"):
			f.imports[f.ts[j].t] = imported{from, "default"}
		}
	}
	return end
}

func (f *source) exported(i int) {
	switch {
	case f.is(i+1, "default"):
		j := i + 2
		if f.is(j, "async") {
			j++
		}
		switch {
		case (f.is(j, "function") || f.is(j, "class")) && f.k(j+1) == 'i':
			f.exports["default"] = f.ts[j+1].t
		case f.k(j) == 'i' && f.ends(j) == j+1:
			f.exports["default"] = f.ts[j].t
		default:
			f.value("default", i+2)
		}
	case f.is(i+1, "*") && f.k(i+3) == 's':
		f.again = append(f.again, f.ts[i+3].t)
	case f.is(i+1, "{"):
		e := f.par[i+1]
		for _, p := range f.parts(i + 1) {
			out, in := f.ts[p.b-1].t, f.ts[p.a].t
			if f.is(e+1, "from") && f.k(e+2) == 's' {
				f.imports[out] = imported{f.ts[e+2].t, in}
			} else {
				f.exports[out] = in
			}
		}
	}
}

func (f *source) python() {
	for i := 0; i < len(f.ts); i++ {
		t := f.ts[i]
		if !t.first || f.up[i] >= 0 || t.k != 'i' {
			continue
		}
		j := i
		if t.t == "async" {
			j++
		}
		top := t.col == 0
		switch f.ts[j].t {
		case "from", "import":
			f.pythonImport(i)
		case "def":
			if top {
				m := f.defAt(j, nil)
				f.funcs[m.name] = m
				i = max(i, m.body.a-1)
			}
		case "class":
			f.pythonClass(j)
		default:
			if s, n, _ := f.assigned(i); n != "" {
				if top {
					f.vars[n] = s
				} else if _, already := f.inner[n]; !already {
					f.inner[n] = s
				}
			}
		}
	}
}

func (f *source) line(i int) int {
	for i++; i < len(f.ts); i++ {
		if f.ts[i].first && f.up[i] < 0 {
			break
		}
	}
	return min(i, len(f.ts))
}

func (f *source) assigned(i int) (span, string, kind) {
	if f.k(i) != 'i' || notNames.MatchString(f.ts[i].t) {
		return span{}, "", kind{}
	}
	e, of := f.line(i), kind{}
	j := i + 1
	if f.is(j, ":") {
		for j < e && !f.is(j, "=") {
			if f.is(j, "[") || f.is(j, "(") {
				j = f.par[j]
			}
			j++
		}
		of = f.typeAt(i+2, j)
	}
	if j < e && f.is(j, "=") {
		return span{j + 1, e}, f.ts[i].t, of
	}
	return span{}, "", of
}

func (f *source) block(i int) span {
	col, j := f.ts[i].col, f.line(i)
	a := j
	for j < len(f.ts) && !(f.ts[j].first && f.up[j] < 0 && f.ts[j].col <= col) {
		j++
	}
	if a == j {
		for a = i; a < j && !f.is(a, ":"); a++ {
		}
	}
	return span{a, j}
}

func (f *source) defAt(j int, c *class) *function {
	m := &function{f: f, name: "", cls: c, l: int(f.ts[j].l)}
	if f.k(j+1) != 'i' || !f.is(j+2, "(") {
		return m
	}
	m.name, m.params = f.ts[j+1].t, span{j + 3, f.par[j+2]}
	start := j
	if f.is(j-1, "async") {
		start--
	}
	m.body, m.decos = f.block(start), f.decorators(start)
	if e := f.par[j+2] + 1; f.is(e, "->") {
		m.gives = f.typeAt(e+1, f.line(start)).name
	}
	return m
}

func (f *source) pythonClass(i int) {
	if f.k(i+1) != 'i' {
		return
	}
	c := &class{f: f, name: f.ts[i+1].t, l: int(f.ts[i].l), methods: map[string]*function{}, props: map[string]kind{}, attrs: map[string]span{}, decos: f.decorators(i), body: f.block(i)}
	if f.is(i+2, "(") {
		for _, p := range f.parts(i + 2) {
			if f.is(p.a+1, "=") {
				c.isTable = c.isTable || f.is(p.a, "table") && f.is(p.a+2, "True")
			} else {
				c.parents = append(c.parents, p)
			}
		}
	}
	col := int32(-1)
	for j := c.body.a; j < c.body.b; j++ {
		t := f.ts[j]
		if !t.first || f.up[j] >= 0 || t.k != 'i' {
			continue
		}
		if col < 0 {
			col = t.col
		}
		k := j
		if t.t == "async" {
			k++
		}
		if t.col == col && f.is(k, "def") {
			m := f.defAt(k, c)
			c.methods[m.name] = m
			if m.name == "__init__" {
				f.pythonInit(c, m)
			}
		} else if s, n, of := f.assigned(j); n != "" || of.name != "" {
			if _, already := c.attrs[t.t]; !already && n != "" {
				c.attrs[t.t] = s
			}
			if of.name != "" && t.col == col {
				c.props[t.t] = of
			}
		}
	}
	f.classes[c.name] = c
}

func (f *source) pythonInit(c *class, m *function) {
	types := f.params(m)
	for k := m.body.a; k < m.body.b; k++ {
		if f.is(k, "self") && f.is(k+1, ".") && f.is(k+3, "=") && f.k(k+4) == 'i' {
			if t := types[f.ts[k+4].t]; t.name != "" && f.line(k+4) == k+5 {
				c.props[f.ts[k+2].t] = t
			} else {
				c.attrs[f.ts[k+2].t] = span{k + 4, f.line(k + 4)}
			}
		}
	}
}

func (f *source) params(m *function) map[string]kind {
	r := map[string]kind{}
	for _, p := range f.split(m.params, ",") {
		for i := p.a; i < p.b; i++ {
			if f.is(i, ":") && f.k(i-1) == 'i' {
				end := i + 1
				for end < p.b && !f.is(end, "=") {
					end++
				}
				r[f.ts[i-1].t] = f.typeAt(i+1, end)
				break
			}
			if f.is(i, "?") && f.is(i+1, ":") {
				r[f.ts[i-1].t] = f.typeAt(i+2, p.b)
				break
			}
		}
	}
	return r
}

func (f *source) pythonImport(i int) {
	e := f.line(i)
	from, j := "", i+1
	dotted := func(to string) string {
		s := ""
		for ; j < e && !f.is(j, to) && !f.is(j, ",") && !f.is(j, "as"); j++ {
			s += f.ts[j].t
		}
		return s
	}
	if f.is(i, "from") {
		from = dotted("import")
		j++
		if f.is(j, "(") {
			e = f.par[j]
			j++
		}
	}
	for _, p := range f.split(span{j, e}, ",") {
		n := ""
		for k := p.a; k < p.b && !f.is(k, "as"); k++ {
			n += f.ts[k].t
		}
		as := f.ts[p.b-1].t
		if from != "" {
			if n == "*" {
				f.again = append(f.again, from)
				continue
			}
			f.imports[as] = imported{from, n}
		} else if as != n && !strings.HasSuffix(n, "."+as) || !strings.Contains(n, ".") {
			f.imports[as] = imported{n, "*"}
		}
	}
}

func sorted[V any](m map[string]V) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	slices.Sort(r)
	return r
}
