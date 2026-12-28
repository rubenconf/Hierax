package scripts

import (
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
)

type project struct {
	files  map[string]*source
	ends   map[string][]string
	html   []File
	models map[string]string
	sites  map[string]string
	is     map[*class]string
	named  map[string]string
	unique map[string]int
	only   map[string]*class
	mcp    bool
	asks   map[*source]*asker
}

type target struct {
	fn    *function
	cls   *class
	file  *source
	value span
	f     *source
	name  string
	of    string
	inst  bool
}

func (t target) none() bool { return t.fn == nil && t.cls == nil && t.file == nil && t.f == nil }

func noExt(p string) string { return strings.TrimSuffix(p, path.Ext(p)) }

func readAll(files []File) []*source {
	read, wait, turn := make([]*source, len(files)), sync.WaitGroup{}, make(chan bool, runtime.NumCPU())
	for i, a := range files {
		if !isSource[path.Ext(a.Path)] || strings.HasSuffix(a.Path, ".d.ts") {
			continue
		}
		wait.Add(1)
		turn <- true
		go func() {
			defer func() { <-turn; wait.Done() }()
			read[i] = newSource(a)
		}()
	}
	wait.Wait()
	return read
}

var isSource = map[string]bool{".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".ts": true, ".tsx": true, ".vue": true, ".svelte": true, ".py": true}

func newProject(files []File) *project {
	p := &project{files: map[string]*source{}, ends: map[string][]string{}, models: map[string]string{}, sites: map[string]string{}, is: map[*class]string{}, named: map[string]string{}, unique: map[string]int{}, only: map[string]*class{}}
	read := readAll(files)
	for i, a := range files {
		if f := read[i]; f != nil {
			f.p = p
			p.mcp = p.mcp || f.mcp
			p.files[a.Path] = f
			n := noExt(a.Path)
			if b := path.Base(n); b == "index" || b == "__init__" {
				n = path.Dir(n)
			}
			for s, more := n, true; more; _, s, more = strings.Cut(s, "/") {
				p.ends[s] = append(p.ends[s], a.Path)
			}
			p.unique[p.short(f)]++
		}
		switch path.Ext(a.Path) {
		case ".prisma":
			p.prisma(a)
		case ".html", ".jinja", ".jinja2", ".ejs", ".hbs":
			p.html = append(p.html, a)
		}
	}
	several := map[string]bool{}
	for _, r := range sorted(p.files) {
		for _, n := range sorted(p.files[r].classes) {
			c := p.files[r].classes[n]
			p.unique[n]++
			for j := c.body.a - 1; j > 0 && int(c.f.ts[j].l) >= c.l && !c.object; j-- {
				if c.f.is(j, "implements") {
					for _, i := range c.f.split(span{j + 1, c.body.a}, ",") {
						k := c.f.ts[i.a].t
						several[k] = several[k] || p.only[k] != nil
						p.only[k] = c
					}
				}
			}
		}
	}
	for k, v := range several {
		if v {
			delete(p.only, k)
		}
	}
	p.tables()
	return p
}

func (p *project) short(f *source) string {
	n := noExt(f.path)
	b := path.Base(n)
	if b == "index" || b == "__init__" || b == "route" || b == "page" || b == "main" && path.Dir(n) != "." {
		b = path.Base(path.Dir(n)) + "/" + b
	}
	return b
}

func (p *project) owner(f *source, c *class) string {
	n := p.short(f)
	if c != nil && c.name != "default" {
		n = c.name
	}
	if p.unique[n] > 1 {
		if c != nil {
			return p.short(f) + "/" + n
		}
		return path.Base(path.Dir(f.path)) + "/" + path.Base(f.path)
	}
	return n
}

func (p *project) file(f *source, spec string) *source {
	if f.py {
		folder := path.Dir(f.path)
		if dots := len(spec) - len(strings.TrimLeft(spec, ".")); dots > 0 {
			for range dots - 1 {
				folder = path.Dir(folder)
			}
			return p.exact(path.Join(folder, strings.ReplaceAll(spec[dots:], ".", "/")))
		}
		spec = strings.ReplaceAll(spec, ".", "/")
		if x := p.exact(path.Join(folder, spec)); x != nil && x != f {
			return x
		}
		return p.nearest(f, spec)
	}
	if strings.HasPrefix(spec, ".") {
		return p.exact(path.Join(path.Dir(f.path), spec))
	}
	head, tail, more := strings.Cut(spec, "/")
	if !more {
		return nil
	}
	if head == "@" || head == "~" || head == "$lib" || head == "src" || strings.HasPrefix(head, "#") {
		if x := p.nearest(f, "src/"+tail); x != nil {
			return x
		}
		return p.nearest(f, tail)
	}
	if strings.HasPrefix(head, "@") {
		if x := p.nearest(f, head[1:]+"/"+tail); x != nil {
			return x
		}
	}
	return p.nearest(f, spec)
}

func (p *project) exact(n string) *source {
	for _, e := range []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".py", "/index.ts", "/index.tsx", "/index.js", "/index.mjs", "/__init__.py"} {
		if f := p.files[n+e]; f != nil {
			return f
		}
	}
	if e := path.Ext(n); e == ".js" || e == ".mjs" || e == ".jsx" {
		return p.exact(strings.TrimSuffix(n, e))
	}
	return nil
}

func (p *project) nearest(f *source, tail string) *source {
	best, points, tie := "", -1, false
	for _, c := range p.ends[strings.Trim(noScript(tail), "/")] {
		a, b, n := strings.Split(f.path, "/"), strings.Split(c, "/"), 0
		for n < len(a) && n < len(b) && a[n] == b[n] {
			n++
		}
		if n > points {
			best, points, tie = c, n, false
		} else if n == points {
			tie = true
		}
	}
	if best == "" || tie {
		return nil
	}
	return p.files[best]
}

func noScript(s string) string {
	if e := path.Ext(s); e == ".js" || e == ".ts" || e == ".tsx" || e == ".mjs" || e == ".vue" {
		return strings.TrimSuffix(s, e)
	}
	return s
}

const deep = 8

func (p *project) lookup(f *source, n string, left int) target {
	if left == 0 {
		return target{}
	}
	if m := f.funcs[n]; m != nil {
		return target{fn: m}
	}
	if c := f.classes[n]; c != nil {
		return target{cls: c, inst: c.object}
	}
	if v, is := f.vars[n]; is {
		if v.b == v.a+1 && f.k(v.a) == 'i' && f.ts[v.a].t != n {
			if t := p.lookup(f, f.ts[v.a].t, left-1); !t.none() {
				return t
			}
		}
		if from, is := f.required(v.a); is && v.b == v.a+4 && left > 1 {
			if x := p.file(f, from); x != nil && x != f {
				return p.from(x, "default", left-1)
			}
		}
		return target{f: f, value: v, name: n}
	}
	if m, is := f.imports[n]; is {
		if f.py && m.name != "*" {
			spec := m.from + "." + m.name
			if strings.Trim(m.from, ".") == "" {
				spec = m.from + m.name
			}
			if x := p.file(f, spec); x != nil {
				return target{file: x}
			}
		}
		x := p.file(f, m.from)
		if x == nil {
			return target{}
		}
		if m.name == "*" {
			return target{file: x}
		}
		return p.from(x, m.name, left-1)
	}
	if f.py {
		return p.fromAgain(f, n, left)
	}
	return target{}
}

func (p *project) fromAgain(f *source, n string, left int) target {
	for _, s := range f.again {
		if y := p.file(f, s); y != nil && y != f {
			if t := p.from(y, n, left-1); !t.none() {
				return t
			}
		}
	}
	return target{}
}

func (p *project) from(x *source, n string, left int) target {
	if left <= 0 {
		return target{}
	}
	if in, is := x.exports[n]; is && in != n {
		return p.lookup(x, in, left)
	}
	if t := p.lookup(x, n, left); !t.none() {
		return t
	}
	if t := p.fromAgain(x, n, left); !t.none() {
		return t
	}
	if n == "default" {
		return target{file: x}
	}
	return target{}
}

func (p *project) typed(f *source, k kind, left int) target {
	if k.name == "" || left <= 0 {
		return target{}
	}
	t := p.lookup(f, k.name, deep)
	if t.f != nil && t.value.b > t.value.a+1 && t.f.k(t.value.a) == 'i' && t.f.is(t.value.a+1, "[") {
		return p.typed(t.f, t.f.typeAt(t.value.a, t.value.b), left-1)
	}
	if t.cls == nil {
		if c := p.only[k.name]; c != nil {
			return target{cls: c, inst: true}
		}
		if k.of != "" {
			return target{of: k.of, f: f}
		}
		return target{}
	}
	return target{cls: t.cls, inst: true}
}

func (p *project) lineage(c *class) []*class {
	r := []*class{c}
	for n := 0; n < len(r) && len(r) < 20; n++ {
		for _, s := range r[n].parents {
			for i := s.a; i < s.b; i++ {
				if r[n].f.k(i) == 'i' {
					if t := p.lookup(r[n].f, r[n].f.ts[i].t, deep); t.cls != nil && !slices.Contains(r, t.cls) {
						r = append(r, t.cls)
					}
				}
			}
		}
	}
	return r
}

func (p *project) parentNamed(c *class, is func(string) bool) bool {
	for _, x := range p.lineage(c) {
		for _, s := range x.parents {
			for i := s.a; i < s.b; i++ {
				if x.f.k(i) == 'i' && is(x.f.ts[i].t) {
					return true
				}
			}
		}
	}
	return false
}

func (p *project) method(c *class, n string) *function {
	for _, x := range p.lineage(c) {
		if m := x.methods[n]; m != nil {
			return m
		}
	}
	return nil
}

func (p *project) constant(f *source, s span, left int) (string, bool) {
	if left <= 0 {
		return "", false
	}
	if t, ok := f.text(s); ok {
		return t, true
	}
	if s.b <= s.a || f.k(s.a) != 'i' {
		return "", false
	}
	t := p.lookup(f, f.ts[s.a].t, deep)
	for i := s.a + 1; i+1 < s.b && f.is(i, "."); i += 2 {
		t = p.member(t, f.ts[i+1].t)
	}
	if t.f == nil {
		return "", false
	}
	return p.constant(t.f, t.value, left-1)
}

func (p *project) member(t target, n string) target {
	if t.file != nil {
		return p.from(t.file, n, deep)
	}
	if t.f != nil && t.cls == nil && t.of == "" {
		t = p.worth(t.f, t.value.a, nil, deep)
	}
	if t.cls == nil {
		return target{}
	}
	if m := p.method(t.cls, n); m != nil {
		return target{fn: m}
	}
	for _, x := range p.lineage(t.cls) {
		if k, is := x.props[n]; is {
			if r := p.typed(x.f, k, deep); !r.none() {
				return r
			}
		}
		if s, is := x.attrs[n]; is {
			if s.b == s.a+1 && x.f.k(s.a) == 'i' {
				if r := p.lookup(x.f, x.f.textAt(s.a), deep); !r.none() {
					return r
				}
			}
			return target{f: x.f, value: s, name: n}
		}
	}
	return target{}
}

func (p *project) worth(f *source, i int, local map[string]target, left int) target {
	if left <= 0 {
		return target{}
	}
	created := false
	for f.is(i, "await") || f.is(i, "new") || f.is(i, "(") {
		created = created || f.is(i, "new")
		i++
	}
	if f.k(i) != 'i' {
		return target{}
	}
	t, known := local[f.ts[i].t]
	if !known {
		t = p.lookup(f, f.ts[i].t, deep)
	}
	if f.py && f.is(i+1, ".") && f.is(i+2, "get") && f.is(i+3, "(") && f.k(i+4) == 'i' || f.py && f.is(i, "get_object_or_404") && f.k(i+2) == 'i' {
		j := i + 2
		if !f.is(i, "get_object_or_404") {
			j = i + 4
		}
		if c := p.lookup(f, f.ts[j].t, deep).cls; c != nil && p.is[c] != "" {
			return target{cls: c, inst: true}
		}
	}
	for {
		i = f.generic(i)
		if f.is(i+1, "(") {
			t = p.result(t, created || f.py, left)
			created = false
			i = f.par[i+1]
		}
		if !f.is(i+1, ".") || f.k(i+2) != 'i' {
			break
		}
		if c := t.cls; c != nil && p.is[c] != "" && p.method(c, f.ts[i+2].t) == nil && (asks.MatchString(f.ts[i+2].t) || changes.MatchString(f.ts[i+2].t) || strings.HasPrefix(f.ts[i+2].t, "model_") || f.is(i+2, "objects")) {
			t.inst = true
			i += 2
			continue
		}
		t = p.member(t, f.ts[i+2].t)
		i += 2
	}
	if t.f != nil && t.of == "" && t.cls == nil {
		if r := p.worth(t.f, t.value.a, nil, left-1); r.cls != nil || r.of != "" {
			return r
		}
	}
	return t
}

func (p *project) result(t target, creates bool, left int) target {
	switch {
	case t.cls != nil && !t.inst && creates:
		return target{cls: t.cls, inst: true}
	case t.cls != nil && t.inst && p.is[t.cls] != "":
		return t
	case t.fn != nil && t.fn.gives != "":
		if t.fn.gives == "this" || t.fn.gives == "Self" {
			return target{cls: t.fn.cls, inst: true}
		}
		return p.typed(t.fn.f, kind{name: t.fn.gives}, left-1)
	}
	return target{}
}

func (f *source) generic(i int) int {
	if f.py || !f.is(i+1, "<") {
		return i
	}
	depth := 0
	for j := i + 1; j < min(i+60, len(f.ts)); j++ {
		switch {
		case f.is(j, "<"):
			depth++
		case f.is(j, ">"):
			if depth--; depth == 0 {
				if f.is(j+1, "(") {
					return j
				}
				return i
			}
		case f.is(j, ";") || f.is(j, "&&") || f.is(j, "||") || f.is(j, "(") || f.is(j, ")"):
			return i
		}
	}
	return i
}
