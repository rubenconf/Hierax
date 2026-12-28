package code

import (
	"hash/fnv"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/schema"
)

var (
	writes   = regexp.MustCompile(`(?i)^(create|insert|update|upsert|delete|destroy|truncate|save|forceDelete|restore|increment|decrement|push|touch|sync|attach|detach|toggle|firstOrCreate|updateOrCreate|createOrFirst|insertGetId|insertOrIgnore|updateOrInsert|forceCreate|saveMany|createMany|updateExistingPivot)(Quietly|OrFail|WithoutDetaching)?$`)
	inPivot  = regexp.MustCompile(`^(attach|detach|sync|syncWithoutDetaching|syncWithPivotValues|toggle|updateExistingPivot|newPivotQuery)$`)
	onlySets = regexp.MustCompile(`^(associate|dissociate|fill|forceFill)$`)
	relation = regexp.MustCompile(`^(hasOne|hasMany|belongsTo|belongsToMany|morphMany|morphOne|morphToMany|morphedByMany|hasOneThrough|hasManyThrough)$`)
	isSQL    = regexp.MustCompile(`(?is)^[\s(]*(select\s.*\sfrom|insert\s+(?:ignore\s+)?into|update\s+\S+\s+(?:as\s+\w+\s+|\w+\s+)?set|delete\s+from|replace\s+into|truncate\s+table)\s`)
	inSQL    = regexp.MustCompile("(?i)\\b(from|join|into|update|table)\\s+[`\"\\[]?(\\d*[A-Za-z_][\\w.]*)")
	isJoin   = regexp.MustCompile(`^(from|join|leftJoin|rightJoin|crossJoin|joinSub)$`)
)

type tracer struct {
	p        *project
	done     map[visit]*calls.Function
	named    map[string]*calls.Function
	order    []*calls.Function
	sites    map[string]string
	repeated map[string]int
	owners   map[string]string
	builders map[*cls]*cls
}

type visit struct {
	m *method
	k *cls
}

func (p *project) tracer() *tracer {
	t := &tracer{p: p, done: map[visit]*calls.Function{}, named: map[string]*calls.Function{}, sites: map[string]string{}, repeated: map[string]int{}, owners: map[string]string{}, builders: map[*cls]*cls{}}
	for _, c := range p.classes {
		t.repeated[strings.ToLower(short(c.name))]++
	}
	for _, n := range sorted(p.classes) {
		if c := p.classes[n]; p.isModel(c) && !c.isAbstract {
			for _, m := range c.methods {
				if b := p.lookup(m.returns); p.is(b, "Builder") {
					t.builders[b] = c
				}
			}
			table, _ := p.tableOf(c)
			if _, another := t.owners[table]; another {
				t.owners[table] = ""
			} else {
				t.owners[table] = t.name(c)
			}
		}
	}
	return t
}

func (t *tracer) name(c *cls) string {
	n := short(c.name)
	if t.repeated[strings.ToLower(n)] > 1 {
		if parts := strings.Split(c.name, `\`); len(parts) > 1 {
			return parts[len(parts)-2] + "/" + n
		}
	}
	return n
}

func (t *tracer) put(kind, owner, name, site string) *calls.Function {
	k := kind + " " + owner + "." + name
	if t.named[k] == nil {
		t.named[k] = t.add(&calls.Function{Method: true, Kind: kind, Owner: owner, Name: name, Site: site})
	}
	return t.named[k]
}

func (t *tracer) add(fn *calls.Function) *calls.Function {
	if t.sites[fn.Owner] == "" {
		t.sites[fn.Owner] = fn.Site
	}
	t.order = append(t.order, fn)
	return fn
}

func (t *tracer) method(m *method, k *cls) *calls.Function {
	if k == nil || !slices.Contains(t.p.lineage(k), m.c) {
		k = m.c
	}
	v := visit{m, k}
	if t.done[v] != nil {
		return t.done[v]
	}
	owner := path0(m.f.route)
	if k != nil {
		owner = t.name(k)
		if t.sites[owner] == "" {
			t.sites[owner] = k.f.route + ":" + itoa(k.l)
		}
	}
	fn := t.add(&calls.Function{Owner: owner, Name: m.n, Site: m.f.route + ":" + itoa(m.l)})
	if t.p.isModel(k) {
		fn.Kind = "data"
	} else if k == nil {
		fn.Kind = "helper"
	}
	t.done[v] = fn
	t.trace(fn, m.f, m.a, m.b, k, m.c, m.params)
	fn.Method = k != nil || len(fn.CallsTo) > 0
	return fn
}

func (t *tracer) entry(f *source, name, site string) *calls.Function {
	return t.add(&calls.Function{Method: true, Kind: "start", Owner: f.route[strings.LastIndex(f.route, "/")+1:], Name: name, Site: site})
}

func (t *tracer) file(f *source) *calls.Function {
	fn := t.named["file "+f.route]
	if fn != nil {
		return fn
	}
	fn = t.add(&calls.Function{Method: true, Owner: f.route, Name: "include", Site: f.route + ":1"})
	t.named["file "+f.route] = fn
	a := 0
	for i := 0; i < len(f.ts); i++ {
		if (f.is(i, "function") && f.k(i+1) == 'i' || f.is(i, "class") && f.k(i+1) == 'i' && !f.is(i-1, "::")) && !f.is(i-1, "->") {
			t.trace(fn, f, a, i, nil, nil, nil)
			for i < len(f.ts) && !f.is(i, "{") && !f.is(i, ";") {
				i++
			}
			if i < len(f.ts) {
				i = f.par[i]
			}
			a = i + 1
		}
	}
	if a < len(f.ts) {
		t.trace(fn, f, a, len(f.ts), nil, nil, nil)
	}
	return fn
}

func (t *tracer) trace(fn *calls.Function, f *source, a, b int, k, def *cls, params map[string]string) {
	x := &body{tracer: t, fn: fn, f: f, a: a, b: b, k: k, def: def, vars: map[string]*cls{}, waits: map[int]string{}}
	for v, n := range params {
		x.vars[v] = t.p.lookup(n)
	}
	x.walk()
	h := fnv.New64a()
	for _, s := range f.ts[a:b] {
		h.Write([]byte{s.k})
		h.Write([]byte(s.t))
		h.Write([]byte{0})
	}
	fn.Print += h.Sum64()
}

type body struct {
	*tracer
	fn     *calls.Function
	f      *source
	a, b   int
	k, def *cls
	vars   map[string]*cls
	waits  map[int]string
	maybes [][2]int
}

func (x *body) walk() {
	for i := x.a; i < x.b; i++ {
		v, waits := x.waits[i]
		if k := x.at(i); waits {
			x.vars[v] = k
		}
	}
}

func (x *body) calls(to *calls.Function, i int, later bool) {
	if to == nil {
		return
	}
	c := calls.Call{To: to, Site: x.f.site(i), Spawns: later, Sometimes: slices.ContainsFunc(x.maybes, func(r [2]int) bool { return i > r[0] && i < r[1] })}
	if !slices.ContainsFunc(x.fn.CallsTo, func(o calls.Call) bool { return o.To == to && o.Site == c.Site }) {
		x.fn.CallsTo = append(x.fn.CallsTo, c)
	}
}

func (x *body) invoke(k *cls, name string, i int) *method {
	m := x.p.method(k, name)
	if m != nil {
		if k.iface {
			k = m.c
		}
		x.calls(x.method(m, k), i, false)
	}
	return m
}

func (x *body) at(i int) *cls {
	f, t := x.f, x.f.ts[i]
	switch t.k {
	case 's':
		x.sql(i)
	case 'v':
		if f.is(i+1, "=") && !f.is(i+2, "=") {
			x.waits[i+2] = t.t
			return nil
		}
		k := x.vars[t.t]
		if t.t == "$this" {
			k = x.k
		}
		cs, _ := f.chain(i + 1)
		return x.along(k, cs, false)
	case 'i':
		if !f.is(i-1, "->") && !f.is(i-1, "::") {
			return x.word(i)
		}
	}
	return nil
}

func (x *body) word(i int) *cls {
	f, n := x.f, strings.ToLower(x.f.ts[i].t)
	switch n {
	case "if", "elseif", "while", "catch":
		if f.is(i+1, "(") {
			x.maybe(f.par[i+1] + 1)
		}
		return nil
	case "else":
		x.maybe(i + 1)
		return nil
	case "switch", "match":
		if f.is(i+1, "(") {
			x.maybe(f.par[i+1] + 1)
		}
		return nil
	case "foreach":
		x.each(i + 1)
		return nil
	case "function", "fn":
		for j := i + 1; j < min(i+3, x.b); j++ {
			if f.is(j, "(") {
				for _, s := range f.parts(j) {
					if v := f.param(s); v.kind != "" {
						x.vars[v.name] = x.p.lookup(v.kind)
					}
				}
			}
		}
		return nil
	case "require", "require_once", "include", "include_once":
		if g := x.p.included(f, i); g != nil {
			x.calls(x.file(g), i, false)
		}
		return nil
	case "new":
		return x.creates(i + 1)
	}
	switch {
	case f.is(i+1, "("):
		return x.function(i, n)
	case f.is(i+1, "::"):
		cs, _ := f.chain(i + 1)
		if len(cs) == 0 {
			return nil
		}
		return x.static(i, n, cs)
	}
	return nil
}

func (x *body) maybe(i int) {
	end := i
	if x.f.is(i, "{") {
		end = x.f.par[i]
	} else {
		for end < x.b && !x.f.is(end, ";") {
			end = max(end, x.f.par[end]) + 1
		}
	}
	x.maybes = append(x.maybes, [2]int{i - 1, end})
}

func (x *body) each(open int) {
	if !x.f.is(open, "(") {
		return
	}
	for j := open + 1; j < x.f.par[open]; j = max(j, x.f.par[j]) + 1 {
		if x.f.is(j, "as") {
			if end := x.f.par[open] - 1; x.f.k(end) == 'v' {
				x.waits[open+1] = x.f.ts[end].t
			}
			return
		}
	}
}

func (x *body) function(i int, n string) *cls {
	f := x.f
	switch {
	case f.is(i-1, "function"):
	case n == "view" && f.k(i+2) == 's':
		x.shows(f.ts[i+2].t, i)
	case n == "app" || n == "resolve":
		if s := f.texts(stretch{"", i + 2, f.par[i+1]}); len(s) > 0 {
			cs, _ := f.chain(f.par[i+1] + 1)
			return x.along(x.p.implements(s[0]), cs, false)
		}
	case strings.HasPrefix(n, "dispatch") && f.k(i+2) == 'i' && !f.is(i+2, "new"):
		x.fires(x.p.lookup(f.resolve(f.ts[i+2].t)), i, !strings.HasSuffix(n, "sync"))
	default:
		if m := x.p.functions[strings.ToLower(short(f.ts[i].t))]; m != nil {
			x.calls(x.method(m, nil), i, false)
			return x.p.lookup(m.returns)
		}
	}
	return nil
}

func (x *body) creates(i int) *cls {
	f := x.f
	if f.k(i) != 'i' {
		return nil
	}
	k := x.p.lookup(f.resolve(f.ts[i].t))
	if n := strings.ToLower(f.ts[i].t); n == "self" || n == "static" {
		k = x.k
	}
	if k == nil {
		return nil
	}
	if !x.p.isModel(k) && !x.fires(k, i, !strings.HasSuffix(strings.ToLower(x.around(i)), "sync")) {
		x.invoke(k, "__construct", i)
	}
	end := i + 1
	if f.is(end, "(") {
		end = f.par[end] + 1
	}
	if f.is(i-2, "(") && f.is(end, ")") {
		end++
	}
	cs, _ := f.chain(end)
	return x.along(k, cs, false)
}

func (x *body) around(i int) string {
	if x.f.is(i-2, "(") && x.f.k(i-3) == 'i' {
		return x.f.ts[i-3].t
	}
	return ""
}

func (x *body) fires(k *cls, i int, canWait bool) bool {
	if k == nil {
		return false
	}
	queued := func(k *cls) bool { return canWait && x.p.is(k, "ShouldQueue") }
	if x.p.is(k, "Mailable") || x.p.is(k, "Notification") {
		x.calls(x.put("external", x.name(k), "send", k.f.route+":"+itoa(k.l)), i, queued(k))
		return true
	}
	if ls := x.p.listeners[strings.ToLower(k.name)]; len(ls) > 0 {
		for _, m := range ls {
			x.calls(x.method(m, m.c), i, queued(m.c))
		}
		return true
	}
	if m := x.p.method(k, "handle"); m != nil {
		x.calls(x.method(m, k), i, queued(k))
		return true
	}
	return false
}

func (x *body) static(i int, n string, cs []call) *cls {
	f, first := x.f, cs[0]
	switch s := short(f.ts[i].t); {
	case first.prop:
		return nil
	case (s == "Inertia" || s == "View") && len(first.args) > 0:
		v, _ := f.text(first.args[0])
		x.shows(v, i)
		return nil
	case s == "DB":
		x.table(cs)
		return nil
	case s == "Http" || s == "Storage":
		x.service(s, cs)
		return nil
	}
	k := x.p.lookup(f.resolve(f.ts[i].t))
	if n == "self" || n == "static" {
		k = x.k
	}
	if n == "parent" && x.def != nil {
		if m := x.p.method(x.p.lookup(x.def.parent), first.n); m != nil {
			x.calls(x.method(m, x.k), i, false)
			return nil
		}
		if x.p.isModel(x.k) && writes.MatchString(first.n) {
			x.record(x.k, first.n, i)
		}
		return x.k
	}
	if k == nil {
		return nil
	}
	if strings.HasPrefix(first.n, "dispatch") && x.fires(k, i, !strings.HasSuffix(first.n, "Sync")) {
		return nil
	}
	return x.along(k, cs, true)
}

func (x *body) along(k *cls, cs []call, fresh bool) *cls {
	last, pivot := -1, ""
	for n, l := range cs {
		if k == nil {
			return nil
		}
		m := x.p.method(k, l.n)
		if model := x.builders[k]; model != nil && m == nil && !l.prop {
			if last = n; writes.MatchString(l.n) {
				x.record(model, l.n, l.i)
				fresh = false
			}
			continue
		}
		if !x.p.isModel(k) {
			if l.prop {
				k = x.p.property(k, l.n)
			} else if m = x.invoke(k, l.n, l.i); m == nil {
				return nil
			} else {
				k = x.p.gives(m, k)
			}
			continue
		}
		if m == nil && !l.prop {
			m = x.p.method(k, "scope"+l.n)
		}
		if m != nil {
			if another := x.p.related(m); another != nil {
				pivot = x.p.pivot(m, k, another)
				k, fresh, last = another, true, n
				continue
			}
			if !l.prop {
				x.calls(x.method(m, k), l.i, false)
				k = x.p.gives(m, k)
				fresh, last = x.builders[k] != nil, n
				continue
			}
		}
		if l.prop {
			k = nil
			break
		}
		if inPivot.MatchString(l.n) {
			if pivot != "" {
				x.loose(pivot, l.n, l.i)
			}
			return nil
		}
		if onlySets.MatchString(l.n) {
			fresh = false
			continue
		}
		last = n
		if writes.MatchString(l.n) {
			x.record(k, l.n, l.i)
			fresh = false
		}
	}
	model := k
	if b := x.builders[k]; b != nil {
		model = b
	}
	if x.p.isModel(model) && fresh && last >= 0 {
		x.record(model, cs[last].n, cs[last].i)
	}
	return k
}

func (x *body) record(k *cls, name string, i int) {
	table, guess := x.p.tableOf(k)
	if guess && k.isAbstract {
		return
	}
	fn := x.put("data", x.name(k), name, k.f.route+":"+itoa(k.l))
	if fn.Table == "" {
		fn.Table, fn.Guess, fn.Writes = table, guess, writes.MatchString(name)
		x.observers(fn, k, name)
	}
	x.calls(fn, i, false)
}

var fired = map[string][]string{
	"create": {"creating", "created", "saving", "saved"}, "save": {"creating", "created", "updating", "updated", "saving", "saved"},
	"update": {"updating", "updated", "saving", "saved"}, "delete": {"deleting", "deleted"}, "destroy": {"deleting", "deleted"},
	"restore": {"restoring", "restored"}, "forceDelete": {"deleting", "deleted", "forceDeleted"},
}

func (x *body) observers(fn *calls.Function, k *cls, name string) {
	for _, o := range x.p.observers[strings.ToLower(k.name)] {
		for _, n := range fired[name] {
			if m := x.p.method(o, n); m != nil {
				to := x.method(m, o)
				fn.CallsTo = append(fn.CallsTo, calls.Call{To: to, Site: to.Site, Sometimes: name == "save", Unsure: name == "update" || name == "delete"})
			}
		}
	}
}

func (x *body) loose(table, name string, i int) {
	owner := x.owners[table]
	if owner == "" {
		owner = table
	}
	fn := x.put("data", owner, name, x.f.site(i))
	if fn.Table == "" {
		fn.Table, fn.Writes, fn.Guess = table, writes.MatchString(name) || strings.HasPrefix(name, "syncW"), x.p.tables[table] == "" && inPivot.MatchString(name)
		if s := x.p.tables[table]; s != "" && owner == table {
			fn.Site, x.sites[owner] = s, s
		}
	}
	x.calls(fn, i, false)
}

func (x *body) table(cs []call) {
	name := cs[len(cs)-1].n
	if w := slices.IndexFunc(cs, func(c call) bool { return !c.prop && writes.MatchString(c.n) }); w >= 0 {
		name = cs[w].n
	}
	for _, l := range cs {
		if len(l.args) == 0 || l.n != "table" && !isJoin.MatchString(l.n) {
			continue
		}
		if s, ok := x.f.text(l.args[0]); ok {
			s, _, _ = strings.Cut(s, " ")
			if l.n == "table" {
				x.loose(s, name, l.i)
			} else {
				x.loose(s, "join", l.i)
			}
		}
	}
}

func (x *body) sql(i int) {
	s := x.f.ts[i].t
	if !isSQL.MatchString(s + " ") {
		return
	}
	for j := i + 1; j+1 < x.b && x.f.is(j, ".") && x.f.k(j+1) == 's'; j += 2 {
		s += x.f.ts[j+1].t
	}
	verb := strings.ToLower(strings.Trim(strings.Fields(s)[0], "("))
	if verb == "replace" {
		verb = "insert"
	}
	columns := schema.Selected(s)
	for n, m := range inSQL.FindAllStringSubmatch(s, -1) {
		if v := verb; n > 0 && verb != "select" {
			x.loose(m[2], "select", i)
		} else {
			x.loose(m[2], v, i)
		}
		x.takes(m[2], columns[m[2]], i)
	}
}

func (x *body) takes(table string, columns []string, i int) {
	for n := range x.fn.CallsTo {
		if c := &x.fn.CallsTo[n]; c.To.Table == table && c.Site == x.f.site(i) {
			c.Columns = schema.WithColumns(c.Columns, columns...)
		}
	}
}

func (x *body) service(name string, cs []call) {
	kind, owner, last := "data", name, cs[len(cs)-1]
	if name == "Http" {
		kind = "external"
		for _, l := range cs {
			for _, a := range l.args {
				if s, ok := x.f.text(a); ok {
					if m := hostPart.FindStringSubmatch(s); m != nil {
						owner = m[1]
					}
				}
			}
			if verbs[l.n] != "" {
				last = l
			}
		}
	}
	x.calls(x.put(kind, owner, last.n, x.f.site(last.i)), last.i, false)
}

func (x *body) shows(name string, i int) {
	if v := x.p.viewOf(name); v != "" {
		x.calls(x.screen(v), i, false)
	}
}

func (t *tracer) screen(view string) *calls.Function {
	n := strings.TrimPrefix(view, t.p.home)
	for _, s := range []string{"resources/views/", "resources/js/Pages/", "resources/js/pages/"} {
		n = strings.TrimPrefix(n, s)
	}
	return t.put("screen", strings.TrimSuffix(n, ".blade.php"), "show", view+":1")
}
