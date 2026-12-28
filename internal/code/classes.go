package code

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type cls struct {
	name, parent  string
	traits, inter []string
	f             *source
	l             int
	notes         []call
	methods       map[string]*method
	props         map[string]string
	table         string
	iface         bool
	isAbstract    bool
	signature     string
	observedBy    []string
}

type method struct {
	n        string
	c        *cls
	f        *source
	a, b, l  int
	params   map[string]string
	paramsEn map[string]int
	returns  string
	notes    []call
}

type project struct {
	r         *Result
	sources   map[string]*source
	classes   map[string]*cls
	functions map[string]*method
	providers map[string]string
	listeners map[string][]*method
	observers map[string][]*cls
	trace     *tracer
	tables    map[string]string
	groups    map[string][]string
	alias     map[string]string
	views     map[string]bool
	loaded    map[string]bool
	loading   map[string]bool
	home      string
	apart     []string
}

func (f *source) site(i int) string { return f.route + ":" + strconv.Itoa(int(f.ts[i].l)) }

func (p *project) indexFile(f *source) {
	for i := 0; i < len(f.ts); i++ {
		if f.k(i) != 'i' || f.is(i-1, "->") || f.is(i-1, "::") {
			continue
		}
		switch strings.ToLower(f.ts[i].t) {
		case "namespace":
			if f.k(i+1) == 'i' {
				f.ns = f.ts[i+1].t
			}
		case "use":
			i = f.imports(i + 1)
		case "class", "trait", "interface", "enum":
			if f.k(i+1) == 'i' && !f.is(i-1, "new") {
				i = p.cls(f, i)
			}
		case "function":
			j := i + 1
			if f.is(j, "&") {
				j++
			}
			if f.k(j) == 'i' && f.is(j+1, "(") {
				m, end := f.method(j, nil)
				if m != nil {
					p.functions[strings.ToLower(m.n)] = m
				}
				i = end
			}
		}
	}
}

func (f *source) imports(i int) int {
	if f.is(i, "(") || f.is(i, "function") || f.is(i, "const") {
		return i
	}
	put := func(base string, x stretch) {
		if f.k(x.a) != 'i' {
			return
		}
		n := strings.Trim(base+strings.Trim(f.ts[x.a].t, `\`), `\`)
		alias := short(n)
		if f.is(x.a+1, "as") && f.k(x.a+2) == 'i' {
			alias = f.ts[x.a+2].t
		}
		f.uses[strings.ToLower(alias)] = n
	}
	for i < len(f.ts) && !f.is(i, ";") {
		if f.k(i) == 'i' && f.is(i+1, "{") {
			for _, x := range f.parts(i + 1) {
				put(f.ts[i].t, x)
			}
			i = f.par[i+1] + 1
			continue
		}
		put("", stretch{"", i, i + 1})
		for i < len(f.ts) && !f.is(i, ",") && !f.is(i, ";") {
			i++
		}
		if f.is(i, ",") {
			i++
		}
	}
	return i
}

func (f *source) method(i int, c *cls) (*method, int) {
	m := &method{n: f.ts[i].t, c: c, f: f, l: int(f.ts[i].l), params: map[string]string{}, paramsEn: map[string]int{}, notes: f.attributes(i - 1)}
	for _, x := range f.parts(i + 1) {
		if v := f.param(x); v.name != "" {
			m.params[v.name], m.paramsEn[v.name] = v.kind, v.at
			if v.keeps && c != nil {
				c.props[v.name[1:]] = v.kind
			}
		}
	}
	j := f.par[i+1] + 1
	for j < len(f.ts) && !f.is(j, "{") && !f.is(j, ";") {
		if f.k(j) == 'i' && !f.is(j, "null") && m.returns == "" {
			m.returns = f.resolve(f.ts[j].t)
		}
		j++
	}
	if j >= len(f.ts) || f.is(j, ";") {
		return nil, j
	}
	m.a, m.b = j+1, f.par[j]
	for k := m.a; c != nil && k+4 < m.b; k++ {
		if f.is(k, "$this") && f.is(k+1, "->") && f.is(k+3, "=") && f.k(k+4) == 'v' && c.props[f.ts[k+2].t] == "" {
			c.props[f.ts[k+2].t] = m.params[f.ts[k+4].t]
		} else if f.is(k, "$this") && f.is(k+1, "->") && f.is(k+3, "=") && f.is(k+4, "new") && f.k(k+5) == 'i' && c.props[f.ts[k+2].t] == "" {
			c.props[f.ts[k+2].t] = f.resolve(f.ts[k+5].t)
		}
	}
	return m, f.par[j]
}

type param struct {
	name, kind string
	at         int
	keeps      bool
}

func (f *source) param(x stretch) (r param) {
	for j := x.a; j < x.b; j++ {
		if f.is(j, "#[") {
			j = f.par[j]
		} else if f.k(j) == 'i' {
			switch strings.ToLower(f.ts[j].t) {
			case "public", "protected", "private", "readonly":
				r.keeps = true
			case "null":
			default:
				r.kind = f.resolve(f.ts[j].t)
			}
		} else if f.k(j) == 'v' {
			r.name, r.at = f.ts[j].t, j
			return r
		}
	}
	return r
}

func (p *project) cls(f *source, i int) int {
	c := &cls{f: f, l: int(f.ts[i].l), name: f.ts[i+1].t, methods: map[string]*method{}, props: map[string]string{}, iface: f.is(i, "interface"), isAbstract: f.is(i-1, "abstract"), notes: f.attributes(i)}
	if f.ns != "" {
		c.name = f.ns + `\` + c.name
	}
	for _, n := range c.notes {
		switch short(n.n) {
		case "Table":
			if len(n.args) > 0 {
				c.table, _ = f.text(n.args[0])
			}
		case "ObservedBy":
			for _, x := range n.args {
				c.observedBy = append(c.observedBy, f.texts(x)...)
			}
		}
	}
	j, mode := i+2, ""
	for ; j < len(f.ts) && !f.is(j, "{"); j++ {
		if f.is(j, "extends") || f.is(j, "implements") {
			mode = f.ts[j].t
		} else if f.k(j) == 'i' && mode == "extends" && !c.iface {
			c.parent = f.resolve(f.ts[j].t)
		} else if f.k(j) == 'i' && mode != "" {
			c.inter = append(c.inter, f.resolve(f.ts[j].t))
		}
	}
	if j >= len(f.ts) {
		return j
	}
	end := f.par[j]
	for j++; j < end; j++ {
		switch {
		case f.is(j, "use"):
			for j++; j < end && !f.is(j, ";") && !f.is(j, "{"); j++ {
				if f.k(j) == 'i' {
					c.traits = append(c.traits, f.resolve(f.ts[j].t))
				}
			}
			j = max(j, f.par[j])
		case f.is(j, "function"):
			if f.is(j+1, "&") {
				j++
			}
			if f.k(j+1) == 'i' && f.is(j+2, "(") {
				m, h := f.method(j+1, c)
				if m != nil {
					c.methods[strings.ToLower(m.n)] = m
				}
				j = h
			}
		case f.k(j) == 'v':
			if f.k(j-1) == 'i' && !isModifier.MatchString(f.ts[j-1].t) {
				c.props[f.ts[j].t[1:]] = f.resolve(f.ts[j-1].t)
			}
			if f.ts[j].t == "$table" && f.is(j+1, "=") && f.k(j+2) == 's' {
				c.table = f.ts[j+2].t
			}
			if f.ts[j].t == "$signature" && f.is(j+1, "=") && f.k(j+2) == 's' {
				c.signature = f.ts[j+2].t
			}
			for j < end && !f.is(j, ";") {
				j = max(j, f.par[j]) + 1
			}
		default:
			j = max(j, f.par[j])
		}
	}
	p.classes[strings.ToLower(c.name)] = c
	return end
}

func (p *project) lookup(n string) *cls { return p.classes[strings.ToLower(n)] }

func (p *project) lineage(c *cls) (r []*cls) {
	for c != nil && !slices.Contains(r, c) && len(r) < 40 {
		r = append(r, c)
		for _, x := range c.traits {
			if y := p.lookup(x); y != nil && !slices.Contains(r, y) {
				r = append(r, y)
			}
		}
		c = p.lookup(c.parent)
	}
	return r
}

func (p *project) method(c *cls, n string) *method {
	if c != nil && c.iface {
		if x := p.lookup(p.providers[strings.ToLower(c.name)]); x != nil {
			c = x
		}
	}
	for _, x := range p.lineage(c) {
		if m := x.methods[strings.ToLower(n)]; m != nil {
			return m
		}
	}
	return nil
}

func (p *project) isModel(c *cls) bool {
	if c == nil {
		return false
	}
	for _, x := range p.lineage(c) {
		if x.parent != "" && p.lookup(x.parent) == nil {
			switch short(x.parent) {
			case "Model", "Pivot", "MorphPivot", "Authenticatable":
				return true
			case "User":
				return strings.HasPrefix(x.parent, "Illuminate")
			}
		}
	}
	return false
}

var isModifier = regexp.MustCompile(`(?i)^(public|protected|private|readonly|static|var)$`)

var upper = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func (p *project) tableOf(c *cls) (string, bool) {
	for _, x := range p.lineage(c) {
		if x.table != "" {
			return x.table, false
		}
	}
	t := plural(snake(c.name))
	return t, p.tables[t] == ""
}

func plural(s string) string {
	i := strings.LastIndex(s, "_") + 1
	a, u := s[:i], s[i:]
	switch u {
	case "person":
		return a + "people"
	case "child":
		return a + "children"
	case "news", "media", "data", "information", "equipment", "series", "feedback", "metadata":
		return s
	}
	n := len(u)
	switch {
	case n > 1 && u[n-1] == 'y' && !strings.ContainsRune("aeiou", rune(u[n-2])):
		return a + u[:n-1] + "ies"
	case strings.HasSuffix(u, "is"):
		return a + u[:n-2] + "es"
	case strings.HasSuffix(u, "s"), strings.HasSuffix(u, "x"), strings.HasSuffix(u, "ch"), strings.HasSuffix(u, "sh"):
		return s + "es"
	}
	return s + "s"
}

func newProject(r *Result) *project {
	return &project{
		r: r, sources: map[string]*source{}, classes: map[string]*cls{}, functions: map[string]*method{},
		providers: map[string]string{}, listeners: map[string][]*method{}, observers: map[string][]*cls{},
		tables: map[string]string{}, groups: map[string][]string{}, alias: map[string]string{},
		views: map[string]bool{}, loaded: map[string]bool{}, loading: map[string]bool{},
	}
}
