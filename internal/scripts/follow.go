package scripts

import (
	"hash/fnv"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

var (
	talks    = regexp.MustCompile(`^(fetch|axios|ky|got|requests|httpx|http|https|session|client|urllib|request|superagent|urlopen|aiohttp|\$fetch|ofetch)$`)
	itsHost  = regexp.MustCompile(`^(?:https?|wss?)://([^/{}:?#\s]+)`)
	later    = regexp.MustCompile(`^(delay|apply_async|send_task|add_task)$`)
	prisma   = regexp.MustCompile(`^(find(Unique|First|Many)(OrThrow)?|create(Many|ManyAndReturn)?|update(Many|ManyAndReturn)?|upsert|delete(Many)?|count|aggregate|groupBy)$`)
	isSerial = regexp.MustCompile(`(Serializer|ModelForm|UserCreationForm)$`)
	shows    = regexp.MustCompile(`^(render|render_template|TemplateResponse|get_template)$`)
)

type tracer struct {
	p     *project
	done  map[visit]*calls.Function
	named map[string]*calls.Function
	order []*calls.Function
	sites map[string]string
	asked func(x *body, i int)
}

type visit struct {
	m *function
	k *class
}

func (p *project) tracer() *tracer {
	return &tracer{p: p, done: map[visit]*calls.Function{}, named: map[string]*calls.Function{}, sites: map[string]string{}}
}

func (t *tracer) add(fn *calls.Function) *calls.Function {
	if t.sites[fn.Owner] == "" {
		t.sites[fn.Owner] = fn.Site
	}
	t.order = append(t.order, fn)
	return fn
}

func (t *tracer) put(kind, owner, name, site string) *calls.Function {
	k := kind + " " + owner + "." + name
	if t.named[k] == nil {
		t.named[k] = t.add(&calls.Function{Method: true, Kind: kind, Owner: owner, Name: name, Site: site})
	}
	return t.named[k]
}

func (t *tracer) function(m *function, k *class) *calls.Function {
	if m.cls == nil || k != nil && !slices.Contains(t.p.lineage(k), m.cls) {
		k = m.cls
	}
	v := visit{m, k}
	if t.done[v] != nil {
		return t.done[v]
	}
	owner := t.p.owner(m.f, k)
	if k != nil && t.sites[owner] == "" {
		t.sites[owner] = k.f.path + ":" + itoa(k.l)
	}
	name := m.name
	if name == "default" {
		name = "default export"
	}
	fn := t.add(&calls.Function{Owner: owner, Name: name, Site: m.f.path + ":" + itoa(m.l)})
	if k != nil && t.p.is[k] != "" {
		fn.Kind = "data"
	}
	t.done[v] = fn
	t.follow(fn, m, k)
	fn.Method = k != nil && !k.object || len(fn.CallsTo) > 0
	if !fn.Method {
		fn.Kind = "helper"
	}
	return fn
}

type body struct {
	*tracer
	fits   func(int) int
	f      *source
	k      *class
	fn     *calls.Function
	span   span
	local  map[string]target
	when   []span
	passes bool
}

func (t *tracer) follow(fn *calls.Function, m *function, k *class) {
	x := &body{tracer: t, f: m.f, k: k, fn: fn, span: m.body, local: map[string]target{}}
	for n, of := range m.f.params(m) {
		if r := t.p.typed(m.f, of, deep); !r.none() {
			x.local[n] = r
		}
	}
	x.needs(m.params)
	x.fits = m.skips
	x.run(m.body)
	h := fnv.New64a()
	for _, s := range []span{m.params, m.body} {
		for i := s.a; i < s.b; i++ {
			h.Write([]byte{m.f.ts[i].k})
			h.Write([]byte(m.f.ts[i].t))
			h.Write([]byte{0})
		}
	}
	fn.Print = h.Sum64()
}

func (x *body) needs(s span) {
	if !x.f.py {
		return
	}
	for _, d := range x.p.depends(x.f, s, deep) {
		if d.fn != nil {
			x.calls(x.function(d.fn, nil), d.at, false)
		}
	}
}

type dependency struct {
	fn *function
	at string
	is string
}

func (p *project) classDepends(c *class) (r []dependency) {
	if c == nil || !c.f.py {
		return nil
	}
	seen := map[string]bool{}
	for _, x := range p.lineage(c) {
		for _, n := range sorted(x.attrs) {
			if !seen[n] {
				seen[n] = true
				r = append(r, p.depends(x.f, x.attrs[n], deep)...)
			}
		}
	}
	return r
}

func (p *project) depends(f *source, s span, left int) (r []dependency) {
	if left <= 0 {
		return nil
	}
	for i := s.a; i < s.b; i++ {
		if f.k(i) != 'i' {
			continue
		}
		if (f.is(i, "Depends") || f.is(i, "Security")) && f.is(i+1, "(") {
			if ar := f.parts(i + 1); len(ar) > 0 {
				j := ar[0].a
				if f.is(j+1, "=") {
					j += 2
				}
				t := p.lookup(f, f.ts[j].t, deep)
				n := f.ts[j].t
				for f.is(j+1, ".") {
					j += 2
					n = f.ts[j].t
					t = p.member(t, n)
				}
				if t.cls != nil && t.cls.methods["__call__"] != nil {
					t.fn = t.cls.methods["__call__"]
				}
				r = append(r, dependency{t.fn, f.site(i), n})
			}
			i = f.par[i+1]
			continue
		}
		if f.is(i-1, ":") {
			if t := p.lookup(f, f.ts[i].t, deep); t.f != nil && t.cls == nil && t.f.has(t.value, "Depends") {
				for _, d := range p.depends(t.f, t.value, left-1) {
					d.at = f.site(i)
					r = append(r, d)
				}
			}
		}
	}
	return r
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

func (x *body) calls(to *calls.Function, site string, unsure bool) {
	if to == x.fn {
		return
	}
	i := slices.IndexFunc(x.fn.CallsTo, func(c calls.Call) bool { return c.To == to })
	if i >= 0 {
		x.fn.CallsTo[i].Unsure = x.fn.CallsTo[i].Unsure && unsure
		return
	}
	x.fn.CallsTo = append(x.fn.CallsTo, calls.Call{To: to, Site: site, Unsure: unsure})
}

func (x *body) to(to *calls.Function, i int, unsure bool) {
	had := len(x.fn.CallsTo)
	x.calls(to, x.f.site(i), unsure)
	sometimes := slices.ContainsFunc(x.when, func(s span) bool { return i >= s.a && i < s.b })
	for n := range x.fn.CallsTo {
		if x.fn.CallsTo[n].To == to {
			x.fn.CallsTo[n].Sometimes = sometimes && (n >= had || x.fn.CallsTo[n].Sometimes)
		}
	}
}

func (x *body) run(s span) {
	f := x.f
	x.conditions(s)
	defer x.mcpServers(s)
	defer x.services(s)
	for i := s.a; i < s.b; i++ {
		if x.fits != nil {
			i = x.fits(i)
		}
		switch f.k(i) {
		case 's':
			x.sql(i)
			if x.asked != nil {
				x.asked(x, i)
			}
		case 'i':
			if f.is(i+1, "=") && !f.is(i-1, ".") && f.up[i] < 0 || f.is(i-1, "const") || f.is(i-1, "let") || f.is(i-1, "var") || f.is(i+1, "=") && !f.py && f.ts[i].first {
				x.assigned(i, s.b)
			}
			if !f.is(i-1, ".") && !(f.is(i+1, "=") && f.up[i] >= 0 && f.py) && !f.is(i-1, "def") && !f.is(i-1, "function") {
				x.chain(i)
			}
		}
	}
}

func (x *body) assigned(i, end int) {
	f := x.f
	n, j := f.ts[i].t, i+1
	if f.is(j, ":") {
		k := f.typeAt(j+1, end)
		if t := x.p.typed(f, k, deep); !t.none() {
			x.local[n] = t
			return
		}
		for j < end && !f.is(j, "=") && !f.ts[j].first {
			j++
		}
	}
	if !f.is(j, "=") {
		return
	}
	if t := x.p.worth(f, j+1, x.scope(), deep); t.cls != nil || t.of != "" {
		x.local[n] = t
	} else {
		delete(x.local, n)
	}
}

func (x *body) scope() map[string]target {
	if x.k != nil {
		x.local["this"], x.local["self"], x.local["cls"] = target{cls: x.k, inst: true}, target{cls: x.k, inst: true}, target{cls: x.k}
	}
	return x.local
}

func (x *body) conditions(s span) {
	f := x.f
	for i := s.a; i < s.b; i++ {
		if f.k(i) != 'i' {
			continue
		}
		if f.py {
			if f.ts[i].first && f.up[i] < 0 && (f.is(i, "if") || f.is(i, "elif") || f.is(i, "else") || f.is(i, "except") || f.is(i, "case")) {
				x.when = append(x.when, f.block(i))
			}
			continue
		}
		j := i + 1
		switch f.ts[i].t {
		case "if", "catch", "switch":
			if f.is(j, "(") {
				j = f.par[j] + 1
			}
		case "else":
		default:
			continue
		}
		if f.is(j, "{") {
			x.when = append(x.when, span{j, f.par[j]})
		} else {
			x.when = append(x.when, span{j, f.ends(j)})
		}
	}
}

func (x *body) chain(i int) {
	f, first := x.f, x.f.ts[i].t
	isSuper := f.is(i, "super")
	if notNames.MatchString(first) && !isSuper && !f.is(i, "delete") {
		return
	}
	t, known := x.scope()[first]
	if isSuper {
		t = x.parent(t)
		if f.is(i+1, "(") && f.is(f.par[i+1]+1, ".") {
			i = f.par[i+1]
		}
	} else if !known {
		t = x.p.lookup(f, first, deep)
	}
	names := []string{first}
	creates, done := f.is(i-1, "new") && !isSuper, false
	for {
		i = f.generic(i)
		if f.is(i+1, "(") {
			done = x.special(names, i) || done
			t = x.called(t, names, i, creates)
			creates = false
			i = f.par[i+1]
		} else if len(names) > 1 && t.fn != nil && !f.is(i+1, ".") && x.passes {
			x.to(x.function(t.fn, nil), i, false)
		}
		if !f.is(i+1, ".") || f.k(i+2) != 'i' {
			return
		}
		i += 2
		name := f.ts[i].t
		names = append(names, name)
		if x.handsOver(t, name, i) {
			t = target{}
			continue
		}
		if m := x.modelOf(t, name); m != nil {
			if m.table != "" && !done && f.is(f.generic(i)+1, "(") && (changes.MatchString(name) || asks.MatchString(name)) {
				x.table(m.owner, m.table, name, m.site, i)
				done = true
			}
			continue
		}
		t = x.p.member(t, name)
	}
}

func (x *body) parent(own target) target {
	if x.k != nil {
		if line := x.p.lineage(x.k); len(line) > 1 {
			return target{cls: line[1], inst: true}
		}
	}
	return own
}

func (x *body) called(t target, names []string, i int, creates bool) target {
	creates = creates || x.f.py
	switch {
	case t.fn != nil:
		x.to(x.function(t.fn, x.on(t.fn, names)), i, false)
	case t.cls != nil && !t.inst && creates && x.p.is[t.cls] == "":
		for _, name := range []string{"constructor", "__init__"} {
			if g := x.p.method(t.cls, name); g != nil {
				if to := x.function(g, t.cls); len(to.CallsTo) > 0 {
					x.to(to, i, false)
				}
			}
		}
	}
	x.given(i + 1)
	r := x.p.result(t, creates, deep)
	isAlone := len(names) == 1 && !x.f.py
	isModel := names[len(names)-1] != "" && x.p.is[t.cls] != ""
	if r.none() && t.cls != nil && (isAlone || isModel) {
		return t
	}
	return r
}

func (x *body) handsOver(t target, name string, i int) bool {
	switch {
	case t.fn != nil && later.MatchString(name):
		fn := x.function(t.fn, nil)
		x.to(fn, i, false)
		for c := range x.fn.CallsTo {
			if x.fn.CallsTo[c].To == fn {
				x.fn.CallsTo[c].Spawns = true
			}
		}
	case t.fn != nil && (name == "bind" || name == "call" || name == "apply"):
		x.to(x.function(t.fn, nil), i, name == "bind" && !x.passes)
	case x.f.py && name == "save" && t.cls != nil && t.inst && x.p.is[t.cls] == "" && x.p.method(t.cls, name) == nil && x.p.parentNamed(t.cls, isSerial.MatchString):
		x.saves(t.cls, i)
	default:
		return false
	}
	return true
}

type model struct{ owner, table, site string }

func (x *body) modelOf(t target, name string) *model {
	c := t.cls
	if c == nil && t.of != "" {
		c = x.p.lookup(t.f, t.of, deep).cls
		if c == nil || x.p.is[c] == "" {
			return &model{}
		}
	} else if c != nil && x.p.method(c, name) != nil {
		return nil
	}
	if c != nil && x.p.is[c] != "" {
		return &model{x.p.owner(c.f, c), x.p.is[c], c.f.path + ":" + itoa(c.l)}
	}
	if c == nil && t.f != nil {
		if table := x.p.named[t.f.path+"#"+t.name]; table != "" {
			return &model{table, table, t.f.site(t.value.a)}
		}
	}
	return nil
}

func (x *body) saves(c *class, i int) {
	any := false
	for _, n := range []string{"create", "update"} {
		if m := x.p.method(c, n); m != nil {
			x.to(x.function(m, c), i, true)
			any = true
		}
	}
	for _, k := range x.p.lineage(c) {
		if s, is := k.attrs["model"]; is && !any {
			if t := x.p.lookup(k.f, k.f.textAt(s.a), deep); t.cls != nil && x.p.is[t.cls] != "" {
				x.table(x.p.owner(t.cls.f, t.cls), x.p.is[t.cls], "save", t.cls.f.path+":"+itoa(t.cls.l), i)
			}
			return
		}
	}
}

func (x *body) on(m *function, names []string) *class {
	if len(names) == 2 && (names[0] == "this" || names[0] == "self") {
		return x.k
	}
	return m.cls
}

func (x *body) given(open int) {
	f := x.f
	for _, a := range f.parts(open) {
		if f.py && f.is(a.a+1, "=") {
			a.a += 2
		}
		if f.k(a.a) != 'i' || (a.b-a.a)%2 == 0 {
			continue
		}
		t, known := x.scope()[f.ts[a.a].t]
		if !known {
			t = x.p.lookup(f, f.ts[a.a].t, deep)
		}
		i := a.a + 1
		for ; i+1 < a.b && f.is(i, "."); i += 2 {
			t = x.p.member(t, f.ts[i+1].t)
		}
		if i == a.b && t.fn != nil {
			x.to(x.function(t.fn, nil), a.a, !x.passes)
		}
	}
}

func (x *body) table(owner, table, name, site string, i int) {
	fn := x.put("data", owner, name, site)
	if fn.Table == "" {
		fn.Table, fn.Writes = table, changes.MatchString(name)
	}
	x.to(fn, i, false)
}

func (x *body) special(names []string, i int) bool {
	f, name := x.f, names[len(names)-1]
	if len(names) > 2 && !f.py && prisma.MatchString(name) {
		if m := names[len(names)-2]; x.p.models[m] != "" {
			x.table(m, x.p.models[m], name, x.p.sites[m], i)
			return true
		}
	}
	args := f.parts(i + 1)
	if len(args) == 0 || shows.MatchString(name) && x.showsScreen(args, i) {
		return false
	}
	text, isText := f.text(args[0])
	if h := itsHost.FindStringSubmatch(text); h != nil && (talks.MatchString(names[0]) || talks.MatchString(name)) {
		if len(names) == 1 {
			name = "request"
		}
		x.to(x.put("external", h[1], name, f.site(i)), i, false)
		return false
	}
	if isText && text != "" && !strings.ContainsAny(text, " /{}.") && x.takesTable(names) {
		x.table(text, text, x.verb(i, "select"), f.site(i), i)
		return true
	}
	if !f.py {
		if table, verb := x.collectionOf(names, args, i); table != "" {
			x.table(table, table, verb, f.site(i), i)
			return true
		}
	}
	verb := x.verbOnModel(names)
	if f.k(args[0].a) != 'i' || verb == "" {
		return false
	}
	m := x.modelAt(args[0].a)
	if m == nil {
		return false
	}
	x.table(m.owner, m.table, verb, m.site, i)
	return true
}

func (x *body) showsScreen(args []span, i int) bool {
	for _, s := range args {
		if x.f.py && x.f.is(s.a+1, "=") {
			s.a += 2
		}
		if v, ok := x.f.text(s); ok {
			x.screen(v, i)
			return true
		}
	}
	return false
}

func (x *body) takesTable(names []string) bool {
	name := names[len(names)-1]
	if len(names) == 1 {
		return name == "knex" || name == "db"
	}
	return !x.f.py && (name == "from" || name == "table" || name == "into")
}

func (x *body) verbOnModel(names []string) string {
	name, isMethod := names[len(names)-1], len(names) > 1
	switch {
	case x.f.py:
		if byAlch.MatchString(name) && name != "refresh" || isMethod && (name == "add" || name == "merge") {
			return name
		}
	case isMethod && (name == "from" || strings.HasSuffix(name, "Join")):
		return "select"
	case isMethod && (name == "insert" || name == "update" || name == "delete"):
		return name
	}
	return ""
}

func (x *body) modelAt(i int) *model {
	r, known := x.scope()[x.f.ts[i].t]
	if !known {
		r = x.p.lookup(x.f, x.f.ts[i].t, deep)
	}
	for x.f.is(i+1, ".") && r.file != nil {
		i += 2
		r = x.p.member(r, x.f.ts[i].t)
	}
	if r.cls != nil && x.p.is[r.cls] != "" {
		return &model{x.p.owner(r.cls.f, r.cls), x.p.is[r.cls], r.cls.f.path + ":" + itoa(r.cls.l)}
	}
	if r.f != nil {
		if table := x.p.named[r.f.path+"#"+r.name]; table != "" {
			return &model{table, table, r.f.site(r.value.a)}
		}
	}
	return nil
}

func (x *body) verb(i int, or string) string {
	f := x.f
	for i = f.par[i+1]; f.is(i+1, ".") && f.k(i+2) == 'i'; {
		i += 2
		if changes.MatchString(f.ts[i].t) {
			return f.ts[i].t
		}
		if i = f.generic(i); f.is(i+1, "(") {
			i = f.par[i+1]
		}
	}
	return or
}

func (x *body) sql(i int) {
	s := x.f.ts[i].t
	if len(s) < 12 || !isSQL.MatchString(s) {
		return
	}
	verb := strings.ToLower(strings.Fields(strings.Trim(s, " \n\t("))[0])
	for _, m := range inSQL.FindAllStringSubmatch(s, -1) {
		n := verb
		if k := strings.ToLower(m[1]); k == "join" || k == "from" && verb != "delete" {
			n = "select"
		} else if n == "with" || n == "replace" {
			n = "insert"
		}
		x.table(m[2], m[2], n, x.f.site(i), i)
	}
}

func (x *body) screen(v string, i int) {
	if v == "" || strings.ContainsAny(v, "{} <") {
		return
	}
	site := x.f.site(i)
	for _, h := range x.p.html {
		if strings.HasSuffix(noExt(h.Path), "/"+noExt(v)) || noExt(h.Path) == noExt(v) {
			site = h.Path + ":1"
			break
		}
	}
	x.to(x.put("screen", noExt(v), "show", site), i, false)
}
