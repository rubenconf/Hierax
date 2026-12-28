package calls

import (
	"slices"
	"strings"
)

var wrappers = map[string]bool{"unique_ptr": true, "shared_ptr": true, "weak_ptr": true, "optional": true, "vector": true, "array": true, "deque": true, "span": true, "reference_wrapper": true, "Expected": true, "expected": true, "atomic": true}

var ornaments = map[string]bool{"const": true, "static": true, "mutable": true, "inline": true, "constexpr": true, "virtual": true, "explicit": true, "volatile": true, "typename": true, "struct": true, "class": true, "nodiscard": true}

var reserved = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "return": true, "sizeof": true, "catch": true, "new": true, "delete": true, "else": true, "do": true, "case": true, "default": true, "break": true, "continue": true, "throw": true, "try": true, "goto": true, "co_return": true, "decltype": true, "noexcept": true, "static_cast": true, "dynamic_cast": true, "reinterpret_cast": true, "const_cast": true, "true": true, "false": true, "nullptr": true, "operator": true, "using": true}

func (l *reader) lookup(n string, cameFrom *Class) *Class {
	cs := l.classes[n]
	for d := cameFrom; d != nil; d = d.inside {
		for _, c := range cs {
			if c.inside == d {
				return c
			}
		}
	}
	if len(cs) == 1 {
		return cs[0]
	}
	for _, c := range cs {
		if strings.HasPrefix(c.Site, l.file+":") {
			return c
		}
	}
	return nil
}

func (l *reader) route(r string, cameFrom *Class) kind {
	parts := strings.Split(r, "::")
	for _, p := range parts[:len(parts)-1] {
		if !l.namespaces[p] && l.classes[p] == nil {
			return kind{foreign: r}
		}
	}
	if c := l.lookup(parts[len(parts)-1], cameFrom); c != nil {
		return kind{cls: c}
	}
	return kind{foreign: r}
}

func (l *reader) written(f []token, cameFrom *Class) kind {
	for i := 0; i < len(f); i++ {
		if is(f, i, "[") {
			i = endOf(f, i)
			continue
		}
		if !isName(f, i) || ornaments[f[i].t] {
			continue
		}
		for is(f, i+1, "::") && isName(f, i+2) {
			i += 2
		}
		if is(f, i+1, "<") && wrappers[f[i].t] {
			return l.written(f[i+2:], cameFrom)
		}
		t := l.route(pathUntil(f, i), cameFrom)
		t.queue = queueOf(f, i)
		return t
	}
	return kind{}
}

func (l *reader) field(c *Class, n string, deep int) (kind, bool) {
	for d := c; d != nil && deep < 6; d = d.inside {
		if t, found := d.fields[n]; found {
			k := l.written(t, d)
			if !slices.ContainsFunc(t, func(x token) bool { return x.t == "&" || x.t == "*" }) {
				k.field = d.Name + "." + n
			}
			return k, true
		}
		for _, p := range d.parents {
			if k := l.route(p, d).cls; k != nil && k != d {
				if t, found := l.field(k, n, deep+1); found {
					return t, true
				}
			}
		}
	}
	return kind{}, false
}

func (l *reader) method(c *Class, n string, deep int) (targets []*Function, declared *Function) {
	if c == nil || deep > 6 {
		return nil, nil
	}
	for _, f := range l.functions[n] {
		if f.cls == c {
			if f.code != nil {
				return []*Function{f}, f
			}
			declared = f
		}
	}
	if declared != nil {
		for _, h := range c.inner {
			g, _ := l.method(h, n, deep+1)
			for _, x := range g {
				if !slices.Contains(targets, x) && x.cls != c {
					targets = append(targets, x)
				}
			}
		}
		return targets, declared
	}
	for _, p := range c.parents {
		if targets, declared = l.method(l.route(p, c).cls, n, deep+1); declared != nil {
			return targets, declared
		}
	}
	return nil, nil
}

type walker struct {
	l         *reader
	fn        *Function
	vars      map[string]kind
	locals    map[string]*Function
	sometimes int
	spawns    bool
	deep      int
}

func (l *reader) traverse(fn *Function) {
	l.file = fn.file
	b := &walker{l: l, fn: fn, vars: map[string]kind{}, locals: map[string]*Function{}}
	for k, v := range fn.variables {
		b.vars[k] = v
	}
	b.parameters(fn.params)
	b.walk(fn.begins)
	b.walk(fn.code)
}

func (b *walker) parameters(f []token) {
	for begin := 0; begin < len(f); {
		i, deep := begin, 0
		for ; i < len(f) && (deep > 0 || !is(f, i, ",")); i++ {
			switch {
			case is(f, i, "<") || is(f, i, "("):
				deep++
			case is(f, i, ">") || is(f, i, ")"):
				deep--
			}
		}
		p := chunk(f, begin, i)
		if k := slices.IndexFunc(p, func(t token) bool { return t.t == "=" }); k >= 0 {
			p = p[:k]
		}
		if len(p) >= 2 && isName(p, len(p)-1) {
			b.vars[p[len(p)-1].t] = b.l.written(p[:len(p)-1], b.fn.cls)
		}
		begin = i + 1
	}
}

func (b *walker) jot(targets []*Function, line int) {
	for _, a := range targets {
		if a == b.fn {
			continue
		}
		b.fn.CallsTo = append(b.fn.CallsTo, Call{To: a, Site: site(b.fn.file, line), Sometimes: b.sometimes > 0, Unsure: len(targets) > 1, Spawns: b.spawns})
	}
}

func (b *walker) foreign(n string) {
	if !slices.Contains(b.fn.Foreign, n) {
		b.fn.Foreign = append(b.fn.Foreign, n)
	}
}

func (b *walker) walk(f []token) {
	if b.deep++; b.deep > 60 {
		b.deep--
		return
	}
	defer func() { b.deep-- }()
	for i := 0; i < len(f); {
		switch {
		case (is(f, i, "if") || is(f, i, "while") || is(f, i, "switch") || is(f, i, "for") || is(f, i, "catch")) && (is(f, i+1, "(") || is(f, i+1, "constexpr")):
			for !is(f, i, "(") {
				i++
			}
			end := endOf(f, i)
			b.loop(chunk(f, i+1, end))
			i = b.block(f, end+1)
		case is(f, i, "else") && !is(f, i+1, "if"):
			i = b.block(f, i+1)
		default:
			if n := b.declares(f, i); n > i {
				i = n
				continue
			}
			_, i = b.expression(f, i)
		}
	}
}

func (b *walker) block(f []token, i int) int {
	end := i
	if is(f, i, "{") {
		end = endOf(f, i)
		i++
	} else {
		end = untilDot(f, i) - 1
	}
	b.sometimes++
	b.walk(f[min(i, len(f)):min(end, len(f))])
	b.sometimes--
	return end + 1
}

func (b *walker) loop(f []token) {
	for i := range f {
		if is(f, i, ":") && isName(f, i-1) {
			t, _ := b.expression(f, i+1)
			if written := b.l.written(f[:i-1], b.fn.cls); written.cls != nil {
				t = written
			}
			b.vars[f[i-1].t] = t
			return
		}
	}
	b.walk(f)
}

func (b *walker) declares(f []token, i int) int {
	if i > 0 && !is(f, i-1, ";") && !is(f, i-1, "{") && !is(f, i-1, "}") && !is(f, i-1, ")") || !isName(f, i) || reserved[f[i].t] {
		return i
	}
	j := i
	for isName(f, j) && ornaments[f[j].t] {
		j++
	}
	t := j
	for isName(f, j) && is(f, j+1, "::") {
		j += 2
	}
	if !isName(f, j) {
		return i
	}
	j++
	if is(f, j, "<") {
		k := angles(f, j)
		if k < 0 {
			return i
		}
		j = k + 1
	}
	for is(f, j, "&") || is(f, j, "*") || is(f, j, "&&") || is(f, j, "const") {
		j++
	}
	if j == t+1 && !isName(f, j) || !isName(f, j) || reserved[f[j].t] {
		return i
	}
	n, written := f[j].t, b.l.written(chunk(f, i, j), b.fn.cls)
	auto := is(f, t, "auto")
	switch {
	case is(f, j+1, "="):
		if is(f, j+2, "[") {
			g, end := b.anonymous(f, j+2, n)
			b.locals[n] = g
			return end
		}
		v, end := b.expression(f, j+2)
		if auto {
			b.vars[n] = v
		} else {
			b.vars[n] = written
		}
		return end
	case (is(f, j+1, "{") || is(f, j+1, "(")) && !auto:
		b.vars[n] = written
		end := endOf(f, j+1)
		b.callArgs(f, j+1, end, "", written)
		b.creates(written, f[j].line)
		return end + 1
	case is(f, j+1, ";"):
		b.vars[n] = written
		return j + 2
	}
	return i
}

func (b *walker) creates(t kind, line int) {
	if t.cls == nil {
		return
	}
	targets, _ := b.l.method(t.cls, t.cls.Name, 0)
	b.jot(targets, line)
}

func (b *walker) anonymous(f []token, i int, n string) (*Function, int) {
	j := endOf(f, i)
	g := &Function{Name: n, Site: site(b.fn.file, f[i].line), cls: b.fn.cls, file: b.fn.file, variables: b.vars}
	capture := chunk(f, i+1, j)
	j++
	if is(f, j, "(") {
		end := endOf(f, j)
		g.params = chunk(f, j+1, end)
		j = end + 1
	}
	for j < len(f) && !is(f, j, "{") {
		j++
	}
	if j >= len(f) {
		return g, j
	}
	end := endOf(f, j)
	g.code = chunk(f, j+1, end)
	for k := range capture {
		if is(capture, k, "=") && isName(capture, k-1) {
			t, _ := b.expression(capture, k+1)
			b.vars[capture[k-1].t] = t
		}
	}
	b.l.allOf = append(b.l.allOf, g)
	h := &walker{l: b.l, fn: g, vars: map[string]kind{}, locals: b.locals, deep: b.deep}
	for k, v := range b.vars {
		h.vars[k] = v
	}
	h.parameters(g.params)
	h.walk(g.code)
	return g, end + 1
}

func (b *walker) inline(f []token, i int) int {
	j := endOf(f, i) + 1
	if is(f, j, "(") {
		end := endOf(f, j)
		b.parameters(chunk(f, j+1, end))
		j = end + 1
	}
	for j < len(f) && !is(f, j, "{") {
		if is(f, j, ",") || is(f, j, ";") || is(f, j, ")") {
			return j
		}
		j++
	}
	end := endOf(f, j)
	if j < len(f) {
		b.walk(chunk(f, j+1, end))
	}
	return end + 1
}

func (b *walker) callArgs(f []token, opens, end int, call string, from kind) {
	when := moment(call, from)
	path := ""
	for i := opens + 1; i < end; {
		switch {
		case f[i].cls == text && path == "" && strings.HasPrefix(f[i].t, "/") && verbs[strings.ToUpper(call)]:
			path, when = strings.ToUpper(call)+" "+f[i].t, "request"
			b.handles(chunk(f, i, end), path)
			i++
		case is(f, i, "[") && (i == opens+1 || !isName(f, i-1) && !is(f, i-1, "]") && !is(f, i-1, ")")):
			if when == "" {
				b.sometimes++
				i = b.inline(f, i)
				b.sometimes--
				continue
			}
			g, n := b.anonymous(f, i, when)
			b.fires(g, when, path, f[opens].line)
			i = n
		default:
			_, i = b.expression(f, i)
		}
	}
}

func (b *walker) handles(f []token, path string) {
	for i := range f {
		if !isName(f, i) || is(f, i+1, "(") || is(f, i+1, "::") {
			continue
		}
		g := b.locals[f[i].t]
		for _, x := range b.l.functions[f[i].t] {
			if g == nil && x.cls == nil && x.code != nil && x.file == b.fn.file {
				g = x
			}
		}
		if g != nil {
			b.fires(g, "request", path, f[i].line)
			return
		}
	}
}

var verbs = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}

func (t kind) name() string {
	if t.cls != nil {
		return t.cls.Name
	}
	return t.foreign[strings.LastIndex(t.foreign, ":")+1:]
}

func moment(call string, t kind) string {
	from := t.name()
	save := t.cls != nil && (call == "" || strings.HasPrefix(call, "set") || strings.HasPrefix(call, "add"))
	switch {
	case from == "jthread" || from == "thread" || call == "async":
		return "thread"
	case call == "callAfterDelay" || call == "callAsync":
		return "later"
	case strings.HasSuffix(from, "Timer") && call != "":
		return "repeats"
	case save || t.foreign != "" && !strings.HasPrefix(t.foreign, "std"):
		return "notice"
	}
	return ""
}

func (b *walker) fires(g *Function, when, text string, line int) {
	b.fn.CallsTo = append(b.fn.CallsTo, Call{To: g, Site: site(b.fn.file, line), Sometimes: b.sometimes > 0, Spawns: when == "thread" || when == "later", SetsUp: when != "thread" && when != "later"})
	if when != "later" {
		b.l.triggers = append(b.l.triggers, Trigger{Kind: when, Text: text, F: g})
	}
}

func (b *walker) expression(f []token, i int) (kind, int) {
	for is(f, i, "*") || is(f, i, "&") || is(f, i, "!") || is(f, i, "return") {
		i++
	}
	switch {
	case i >= len(f):
		return kind{}, i
	case f[i].cls == symbol && pair[f[i].t] != "":
		return b.enclosed(f, i)
	case !isName(f, i) || reserved[f[i].t]:
		return kind{}, i + 1
	}
	for is(f, i+1, "::") && isName(f, i+2) {
		i += 2
	}
	path, name, line := pathUntil(f, i), f[i].t, f[i].line
	i++
	var template []token
	if is(f, i, "<") {
		if k := angles(f, i); k > 0 && (is(f, k+1, "(") || is(f, k+1, "{")) {
			template = chunk(f, i+1, k)
			i = k + 1
		}
	}
	isSimple := path == name
	field, isField := b.l.field(b.fn.cls, name, 0)
	variable, isVariable := b.vars[name]
	t := kind{}
	switch {
	case is(f, i, "("), is(f, i, "{") && (template != nil || !isSimple || b.l.lookup(name, b.fn.cls) != nil || b.isField(name)):
		t = b.call(f, i, path, name, template, line)
		i = endOf(f, i) + 1
	case name == "this":
		t = kind{cls: b.fn.cls}
	case isSimple && b.locals[name] != nil:
		b.jot([]*Function{b.locals[name]}, line)
	case isSimple && isVariable:
		t = variable
	case isSimple && isField:
		t = field
	}
	return b.chainOf(f, i, t, name)
}

func (b *walker) enclosed(f []token, i int) (kind, int) {
	if is(f, i, "[") {
		if i == 0 || !isName(f, i-1) && !is(f, i-1, "]") && !is(f, i-1, ")") {
			return kind{}, max(b.inline(f, i), i+1)
		}
		return kind{}, i + 1
	}
	end, isGroup := endOf(f, i), is(f, i, "(")
	if isGroup && (is(f, end+1, ".") || is(f, end+1, "->")) {
		t, _ := b.expression(f, i+1)
		return b.chain(f, end+1, t)
	}
	b.walk(chunk(f, i+1, end))
	if isGroup {
		return kind{}, end + 1
	}
	return b.chain(f, end+1, kind{})
}

func (b *walker) call(f []token, i int, path, name string, template []token, line int) kind {
	end, isSimple := endOf(f, i), path == name
	created := b.l.route(path, b.fn.cls)
	field, isField := b.l.field(b.fn.cls, name, 0)
	switch {
	case strings.HasPrefix(name, "make_") && template != nil:
		created = b.l.written(template, b.fn.cls)
	case created.cls != nil:
	case isField && isSimple:
		created = field
	default:
		b.callUnknown(f, i, end, path, name)
		return b.release(path, name, isSimple, line)
	}
	b.callArgs(f, i, end, "", created)
	b.creates(created, line)
	return created
}

func (b *walker) callUnknown(f []token, i, end int, path, name string) {
	switch {
	case !is(f, i, "("):
		b.callArgs(f, i, end, "", kind{foreign: path})
	case path == name:
		b.callArgs(f, i, end, name, kind{})
	default:
		b.callArgs(f, i, end, name, kind{foreign: path})
	}
}

func (b *walker) isField(n string) bool {
	_, found := b.l.field(b.fn.cls, n, 0)
	return found
}

func (b *walker) release(r, n string, simple bool, line int) kind {
	if g := b.locals[n]; g != nil && simple {
		b.jot([]*Function{g}, line)
		return kind{}
	}
	c := b.fn.cls
	if parts := strings.Split(r, "::"); len(parts) > 1 {
		if k := b.l.lookup(parts[len(parts)-2], b.fn.cls); k != nil {
			c = k
		}
	}
	for d := c; d != nil; d = d.inside {
		if targets, declared := b.l.method(d, n, 0); declared != nil {
			b.jot(targets, line)
			return b.l.written(declared.givesBack, declared.cls)
		}
	}
	var unclaimed []*Function
	for _, g := range b.l.functions[n] {
		if g.cls == nil && g.code != nil {
			unclaimed = append(unclaimed, g)
		}
	}
	if k := slices.IndexFunc(unclaimed, func(g *Function) bool { return g.file == b.fn.file }); k >= 0 {
		unclaimed = unclaimed[k : k+1]
	}
	if len(unclaimed) > 1 {
		return kind{}
	}
	parts := strings.Split(r, "::")
	if len(unclaimed) == 0 || !simple && !b.l.namespaces[parts[len(parts)-2]] {
		b.foreign(r)
		return kind{}
	}
	b.jot(unclaimed, line)
	return b.l.written(unclaimed[0].givesBack, nil)
}

func (b *walker) chain(f []token, i int, t kind) (kind, int) { return b.chainOf(f, i, t, "") }

func (b *walker) chainOf(f []token, i int, t kind, lastItem string) (kind, int) {
	before := lastItem
	for i < len(f) {
		switch {
		case is(f, i, "["):
			end := endOf(f, i)
			b.walk(chunk(f, i+1, end))
			i = end + 1
		case (is(f, i, ".") || is(f, i, "->")) && isName(f, i+1):
			n, line := f[i+1].t, f[i+1].line
			i += 2
			if is(f, i, "<") {
				if k := angles(f, i); k > 0 && is(f, k+1, "(") {
					i = k + 1
				}
			}
			if !is(f, i, "(") {
				t, _ = b.l.field(t.cls, n, 0)
				before, lastItem = lastItem, n
				continue
			}
			end := endOf(f, i)
			b.callArgs(f, i, end, n, t)
			b.useQueue(t, n, line)
			if v, found := b.l.field(t.cls, n, 0); found {
				t = v
			} else if targets, declared := b.l.method(t.cls, n, 0); declared != nil {
				b.jot(targets, line)
				t = b.l.written(declared.givesBack, declared.cls)
			} else if t.foreign != "" {
				if t.name() != "" && n != "get" && n != "value" {
					b.foreign(t.name() + "." + n)
				}
				t = kind{}
			} else if n != "get" && n != "value" && n != "front" && n != "back" && n != "at" {
				t = kind{}
			}
			i = end + 1
		case is(f, i, "=") && strings.HasPrefix(lastItem, "on") && len(lastItem) > 2 && lastItem[2] >= 'A' && lastItem[2] <= 'Z':
			k := i + 1
			if is(f, k, "[") {
				g, end := b.anonymous(f, k, lastItem)
				b.fires(g, "click", before, f[i].line)
				return t, end
			}
			return t, k
		case is(f, i, "=") && is(f, i+1, "[") && !is(f, i-1, "]"):
			return t, b.inline(f, i+1)
		default:
			return t, max(i, 1)
		}
	}
	return t, i
}
