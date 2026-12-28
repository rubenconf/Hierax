package scripts

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/secret"
)

type Ask struct {
	Method, Path, Site      string
	Sends, Keys             string
	Host, Variable, Library string
}

var (
	asksDirectly = regexp.MustCompile(`^(fetch|\$fetch|ofetch|axios|ky|got|urlopen|EventSource|WebSocket|sendBeacon)$`)
	makesClient  = regexp.MustCompile(`^(create(Browser|Server)?Client|GraphQLClient|createHttpLink|HttpLink|ApolloClient)$`)
	askVerb      = regexp.MustCompile(`^(get|post|put|patch|delete|head|request|stream)$`)
	aVerb        = regexp.MustCompile(`(?i)^(get|post|put|patch|delete|head|options)$`)
	itsBase      = regexp.MustCompile(`^(baseURL|baseUrl|base_url|prefixUrl|prefix)$`)
	aGap         = regexp.MustCompile(`\{[^{}]*\}`)
	fullURL      = regexp.MustCompile(`^(?:https?|wss?)://(?:[^/@]*@)?([a-zA-Z0-9.-]+)(?::\d+)?([/?#].*)?$`)
	fromSetting  = regexp.MustCompile(`^\{([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)\}(.*)$`)
	usualMethod  = map[string]string{"WebSocket": "WS", "sendBeacon": "POST"}
)

type asker struct {
	p    *project
	f    *source
	sets map[string][]int
	all  map[*source]*asker
	open map[int]bool
}

func askersOf(p *project) map[*source]*asker {
	all := map[*source]*asker{}
	for _, f := range p.files {
		a := &asker{p: p, f: f, sets: map[string][]int{}, all: all, open: map[int]bool{}}
		for i := range f.ts {
			if f.k(i) == 'i' && f.is(i+1, "=") {
				a.sets[f.ts[i].t] = append(a.sets[f.ts[i].t], i)
			}
		}
		all[f] = a
	}
	return all
}

func Asks(files []File) (r []Ask) {
	p := newProject(files)
	all := askersOf(p)
	for _, n := range sorted(p.files) {
		a := all[p.files[n]]
		for i := range a.f.ts {
			ask, is := a.at(i)
			if !is {
				continue
			}
			ask.Sends, ask.Keys = a.given(i, ask)
			if !slices.Contains(r, ask) {
				r = append(r, ask)
			}
		}
	}
	return r
}

func (a *asker) at(i int) (Ask, bool) {
	f := a.f
	if f.k(i) != 'i' || !f.is(i+1, "(") {
		return Ask{}, false
	}
	name, args := f.ts[i].t, f.parts(i+1)
	names := f.chainTo(i)
	ask := Ask{Site: f.site(i)}
	switch {
	case len(args) == 0 && !asksDirectly.MatchString(name):
	case asksDirectly.MatchString(name) && len(args) > 0:
		ask.Method = cmp.Or(a.method(args), usualMethod[name], "GET")
		return ask.to(a.target(args))
	case makesClient.MatchString(name) && len(args) > 0:
		made, is := ask.to(a.target(args))
		made.Path = name
		return made, is
	case name == "open" && len(args) > 1 && a.verb(args[0]) != "":
		ask.Method = a.verb(args[0])
		return ask.to(a.text(args[1], deep))
	case askVerb.MatchString(name) && len(names) > 1:
		ask.Method = strings.ToUpper(name)
		if name == "request" || name == "stream" {
			ask.Method = cmp.Or(a.method(args), a.verb(args[0]))
			if ask.Method != "" && len(args) > 1 && a.verb(args[0]) != "" {
				args = args[1:]
			}
		}
		address := a.target(args)
		if made, known := a.made(f, names, i); known && !strings.Contains(address, "://") {
			base := made.base()
			if base == "" {
				break
			}
			address = join(base, address)
		}
		if ask, is := ask.to(address); is {
			return ask, true
		}
	}
	if len(names) < 2 {
		return ask, false
	}
	if made, known := a.made(f, names, i); known && len(names) > 1 {
		if ask.Library = made.library(); ask.Library != "" {
			ask.Method, ask.Path = "", strings.Join(withoutThis(names)[1:], ".")
			return ask, ask.Path != ""
		}
	}
	return ask, false
}

func (f *source) chainTo(i int) []string {
	names := []string{f.ts[i].t}
	for f.is(i-1, ".") && f.k(i-2) == 'i' {
		i -= 2
		names = append(names, f.ts[i].t)
	}
	if f.is(i-1, ".") {
		return nil
	}
	slices.Reverse(names)
	return names
}

func withoutThis(names []string) []string {
	if len(names) > 2 && (names[0] == "this" || names[0] == "self") {
		return names[1:]
	}
	return names
}

func (k Ask) to(address string) (Ask, bool) {
	rest := ""
	if m := fullURL.FindStringSubmatch(address); m != nil {
		k.Host, rest = strings.ToLower(m[1]), m[2]
	} else if m := fromSetting.FindStringSubmatch(address); m != nil {
		k.Variable, rest = m[1], m[2]
	} else {
		return k, false
	}
	rest, _, _ = strings.Cut(rest, "#")
	rest, _, _ = strings.Cut(rest, "?")
	parts := strings.Split(rest, "/")
	for i, part := range parts {
		parts[i] = secret.Mask(part)
	}
	k.Path = cmp.Or(strings.Join(parts, "/"), "/")
	return k, true
}

func (a *asker) verb(s span) string {
	if t, ok := a.p.constant(a.f, s, deep); ok && aVerb.MatchString(t) {
		return strings.ToUpper(t)
	}
	return ""
}

func (a *asker) method(args []span) string {
	for _, x := range args {
		for _, o := range a.options(x) {
			if o.key == "method" || o.key == "type" {
				return a.verb(o.span)
			}
		}
	}
	return ""
}

func (a *asker) options(x span) []field {
	if a.f.is(x.a, "{") {
		return a.f.fields(span{x.a + 1, a.f.par[x.a]})
	}
	return a.f.fields(x)
}

func (a *asker) target(args []span) string {
	first := args[0]
	if !a.f.is(first.a, "{") {
		return a.text(first, deep)
	}
	base, address := "", ""
	for _, o := range a.options(first) {
		if o.key == "url" || o.key == "uri" {
			address = a.text(o.span, deep)
		} else if itsBase.MatchString(o.key) {
			base = a.text(o.span, deep)
		}
	}
	return join(base, address)
}

func join(base, address string) string {
	if base == "" || address == "" || strings.Contains(address, "://") {
		return base + address
	}
	return strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(address, "/")
}

type origin struct {
	a    *asker
	span span
	from string
}

func (a *asker) made(f *source, names []string, i int) (origin, bool) {
	name := withoutThis(names)[0]
	if name != names[0] {
		set := a.memberSet(name)
		return origin{a: a, span: a.value(max(set, 0))}, set >= 0
	}
	set, isParameter := a.lastSet(name, i)
	if isParameter {
		return origin{}, false
	}
	if set >= 0 {
		return origin{a: a, span: a.value(set)}, true
	}
	if t := a.p.lookup(f, name, deep); t.f != nil && t.cls == nil {
		return origin{a: a.all[t.f], span: t.value}, true
	}
	if m, brought := f.imports[name]; brought {
		return origin{a: a, from: m.from}, true
	}
	return origin{}, false
}

func (a *asker) value(set int) span {
	f, end := a.f, set+2
	for ; end < len(f.ts); end++ {
		if f.is(end, "(") || f.is(end, "[") || f.is(end, "{") {
			end = f.par[end]
			continue
		}
		if f.is(end, ",") || f.is(end, ";") || f.is(end, ")") || f.is(end, "}") || f.is(end, "]") || end > set+2 && f.ts[end].first && (f.py || f.k(end) == 'i') {
			break
		}
	}
	return span{set + 2, min(end, len(f.ts))}
}

func (o origin) base() string {
	f := o.a.f
	for i := o.span.a; i < o.span.b; i++ {
		if !f.is(i, "(") {
			continue
		}
		for _, x := range f.parts(i) {
			for _, k := range o.a.options(x) {
				if itsBase.MatchString(k.key) {
					return o.a.text(k.span, deep)
				}
			}
		}
		return ""
	}
	return ""
}

func (o origin) library() string {
	if o.from != "" {
		return o.from
	}
	f, i := o.a.f, o.span.a
	for f.is(i, "new") || f.is(i, "await") {
		i++
	}
	if f.is(i, "require") {
		return f.textAt(i + 2)
	}
	if f.k(i) != 'i' || !f.has(o.span, "(") {
		return ""
	}
	if from := f.imports[f.ts[i].t].from; from != "" {
		return from
	}
	if set, _ := o.a.lastSet(f.ts[i].t, i); set >= 0 && f.is(set+2, "require") && f.is(set+3, "(") {
		return f.textAt(set + 4)
	}
	return ""
}

func (a *asker) text(s span, left int) string {
	f := a.f
	if left == 0 || s.a >= s.b {
		return ""
	}
	for _, or := range []string{"??", "||", "or"} {
		if sides := f.split(s, or); len(sides) > 1 {
			for _, x := range slices.Backward(sides) {
				if t := a.text(x, left-1); strings.Contains(t, "://") {
					return t
				}
			}
			return a.text(sides[0], left-1)
		}
	}
	if sides := f.split(s, "+"); len(sides) > 1 {
		whole := ""
		for _, x := range sides {
			whole += a.text(x, left-1)
		}
		return whole
	}
	switch {
	case f.k(s.a) == 's':
		return a.filled(s.a, left)
	case f.is(s.a, "new") && (f.is(s.a+1, "URL") || f.is(s.a+1, "Request")):
		args := f.parts(s.a + 2)
		if len(args) == 0 {
			return ""
		}
		address := a.text(args[0], left-1)
		if f.is(s.a+1, "URL") && len(args) > 1 {
			return join(a.text(args[1], left-1), address)
		}
		return address
	}
	return a.named(s, left)
}

func (a *asker) filled(i, left int) string {
	f, gaps := a.f, []span{}
	if f.is(i+1, "(") {
		gaps = f.parts(i + 1)
	}
	n := 0
	return aGap.ReplaceAllStringFunc(f.ts[i].t, func(string) string {
		if n++; n <= len(gaps) {
			return a.text(gaps[n-1], left-1)
		}
		return "{…}"
	})
}

func (a *asker) named(s span, left int) string {
	f, last := a.f, ""
	for i := s.a; i < s.b; i++ {
		if f.is(i, "(") && f.k(i+1) == 's' && inEnv.MatchString(f.ts[i+1].t) {
			if args := f.parts(i); len(args) > 1 {
				if t := a.text(args[1], left-1); strings.Contains(t, "://") {
					return t
				}
			}
			return "{" + f.ts[i+1].t + "}"
		}
		if f.is(i, "(") || f.is(i, "[") {
			i = f.par[i]
		} else if f.k(i) == 'i' {
			last = f.ts[i].t
		}
	}
	if f.has(s, "env") && last != "env" {
		return "{" + last + "}"
	}
	if s.b == s.a+1 {
		set, isParameter := a.lastSet(last, s.a)
		if isParameter {
			return "{" + last + "}"
		}
		if set >= 0 && set+2 != s.a {
			if t := a.text(a.value(set), left-1); strings.Contains(t, "://") || fromSetting.MatchString(t) {
				return t
			}
		}
	}
	if t := a.p.lookup(f, f.textAt(s.a), deep); s.b == s.a+1 && t.f != nil && t.cls == nil && t.f != f {
		if t := a.all[t.f].text(t.value, left-1); strings.Contains(t, "://") || fromSetting.MatchString(t) {
			return t
		}
	} else if t, ok := a.p.constant(f, s, deep); ok {
		return t
	}
	if last == "" {
		last = "…"
	}
	return "{" + strings.ToLower(last[:1]) + last[1:] + "}"
}
