package scripts

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/mcp"
	"hierax/internal/network"
)

const fieldsTold = 14

var (
	itsBody   = regexp.MustCompile(`^(body|data|json|params|query|variables|searchParams|form|files|arguments)$`)
	itsConfig = regexp.MustCompile(`^(headers|method|timeout|signal|credentials|mode|cache|baseURL|auth|responseType|withCredentials|redirect|next|url|uri|verify|stream)$`)
	isKeyName = regexp.MustCompile(`(?i)auth|key|token|secret|cookie|session`)
	withBody  = regexp.MustCompile(`^(post|put|patch)$`)
	callsTool = regexp.MustCompile(`^(callTool|call_tool)$`)
	isLiteral = regexp.MustCompile(`^(True|False|None|true|false|null|undefined)$`)
	inQuery   = regexp.MustCompile(`[?&]([\w.\[\]-]+)=`)
)

type names []string

func (n *names) add(more ...string) {
	for _, s := range more {
		if s != "" && !slices.Contains(*n, s) {
			*n = append(*n, s)
		}
	}
}

func (n names) text() string {
	if len(n) > fieldsTold {
		n = append(slices.Clone(n[:fieldsTold]), "…")
	}
	return strings.Join(n, ", ")
}

func (a *asker) given(i int, ask Ask) (sends, keys string) {
	var sent, shown names
	args := a.f.parts(i + 1)
	if ask.Library != "" {
		for _, x := range args {
			if options := a.f.fields(x); a.f.py && len(options) > 0 && !a.f.is(x.a, "{") {
				sent.add(options[0].key)
				continue
			}
			sent.add(a.fieldsOf(x, 2)...)
		}
		return sent.text(), ""
	}
	if len(args) > 0 {
		for _, m := range inQuery.FindAllStringSubmatch(a.written(args[0]), -1) {
			sent.add(m[1])
		}
	}
	for n, x := range args {
		options := a.options(x)
		isConfig := slices.ContainsFunc(options, func(o field) bool { return itsConfig.MatchString(o.key) || itsBody.MatchString(o.key) })
		if !isConfig {
			if n == 1 && withBody.MatchString(a.f.ts[i].t) && !a.f.is(x.a+1, "=") {
				sent.add(a.fieldsOf(x, 2)...)
			}
			continue
		}
		for _, o := range options {
			switch {
			case itsBody.MatchString(o.key):
				sent.add(a.fieldsOf(o.span, 2)...)
			case o.key == "headers":
				shown.add(a.headers(o.span)...)
			case o.key == "auth":
				shown.add("user and password")
			case o.key == "credentials" && a.written(o.span) == "include", o.key == "withCredentials" && a.f.textAt(o.span.a) == "true":
				shown.add("cookies")
			}
		}
	}
	if made, known := a.made(a.f, a.f.chainOr(i), i); known && ask.Host+ask.Variable != "" {
		shown.add(made.keys()...)
	}
	return sent.text(), shown.text()
}

func (f *source) chainOr(i int) []string {
	if chain := f.chainTo(i); len(chain) > 0 {
		return chain
	}
	return []string{f.ts[i].t}
}

func (a *asker) headers(s span) []string {
	if a.f.k(s.a) == 'i' {
		set, _ := a.lastSet(a.f.ts[s.a].t, s.a)
		if s.b != s.a+1 || set < 0 || !a.f.is(set+2, "{") {
			return nil
		}
	}
	return slices.DeleteFunc(a.fieldsOf(s, 1), func(name string) bool { return !isKeyName.MatchString(name) })
}

func (o origin) keys() []string {
	for i := o.span.a; i < o.span.b; i++ {
		if !o.a.f.is(i, "(") {
			continue
		}
		for _, x := range o.a.f.parts(i) {
			for _, k := range o.a.options(x) {
				if k.key == "headers" {
					return o.a.headers(k.span)
				}
			}
		}
		return nil
	}
	return nil
}

func (a *asker) written(s span) (text string) {
	for i := s.a; i < s.b; i++ {
		if a.f.k(i) == 's' {
			text += a.f.ts[i].t
		}
	}
	return text
}

func (a *asker) fieldsOf(s span, left int) (r names) {
	f := a.f
	for f.is(s.a, "await") || f.is(s.a, "new") {
		s.a++
	}
	switch {
	case left == 0 || s.a >= s.b:
	case f.is(s.a, "{"):
		for _, x := range f.parts(s.a) {
			r.add(a.fieldIn(x, left)...)
		}
	case f.k(s.a) == 'i':
		return a.fieldsOfName(s, left)
	}
	return r
}

func (a *asker) fieldsOfName(s span, left int) (r names) {
	f := a.f
	for i := s.a; i < s.b; i++ {
		if f.is(i, "(") {
			for _, x := range f.parts(i) {
				r.add(a.fieldsOf(x, left)...)
			}
			return r
		}
	}
	if s.b > s.a+1 && !f.is(s.a+1, ".") {
		if f.py && f.is(s.a+1, "=") {
			return a.fieldsOf(span{s.a + 2, s.b}, left)
		}
		return nil
	}
	name := f.ts[s.b-1].t
	if isLiteral.MatchString(name) {
		return nil
	}
	if s.b == s.a+1 {
		if set, isParameter := a.lastSet(name, s.a); !isParameter && set >= 0 && !a.open[set] && f.is(set+2, "{") {
			a.open[set] = true
			defer delete(a.open, set)
			return a.fieldsOf(a.value(set), left)
		}
	}
	return names{name}
}

func (a *asker) fieldIn(x span, left int) []string {
	f := a.f
	if f.is(x.a, "...") {
		return a.fieldsOf(span{x.a + 1, x.b}, left)
	}
	if f.k(x.a) != 'i' && f.k(x.a) != 's' {
		return nil
	}
	name := f.ts[x.a].t
	if left > 1 && f.is(x.a+1, ":") && f.is(x.a+2, "{") {
		var inside []string
		for _, s := range a.fieldsOf(span{x.a + 2, x.b}, left-1) {
			inside = append(inside, name+"."+s)
		}
		if inside != nil {
			return inside
		}
	}
	return []string{name}
}

func (p *project) toolCalls(servers []mcp.Server, in map[string][]string) []mcp.Server {
	const unknown = "Server not known"
	put := func(name string, call mcp.Call) {
		i := slices.IndexFunc(servers, func(s mcp.Server) bool { return s.Name == name })
		if i < 0 {
			servers, i = append(servers, mcp.Server{Name: name, Site: call.Site, Keys: []string{}, Written: []string{}}), len(servers)
		}
		servers[i].Calls = append(servers[i].Calls, call)
	}
	all := askersOf(p)
	for _, n := range sorted(p.files) {
		a := all[p.files[n]]
		for i := range a.f.ts {
			if !callsTool.MatchString(a.f.ts[i].t) || !a.f.is(i+1, "(") || !a.f.is(i-1, ".") {
				continue
			}
			call, to := a.toolCall(i), unknown
			if len(in[n]) == 1 {
				to = in[n][0]
			} else if len(in[n]) == 0 && len(servers) == 1 {
				to = servers[0].Name
			}
			put(to, call)
		}
	}
	return servers
}

func (x *body) services(s span) {
	if x.p.asks == nil {
		x.p.asks = askersOf(x.p)
	}
	a := x.p.asks[x.f]
	if a == nil {
		return
	}
	for i := s.a; i < s.b; i++ {
		ask, is := a.at(i)
		if host := cmp.Or(ask.Host, network.HostOfLibrary(ask.Library)); is && host != "" && !slices.ContainsFunc(x.fn.CallsTo, func(c calls.Call) bool { return c.To.Owner == host }) {
			x.to(x.put("external", host, ask.Path, x.f.site(i)), i, false)
		}
	}
}

func (a *asker) toolCall(i int) mcp.Call {
	call, sent := mcp.Call{Tool: "a tool decided at run time", Site: a.f.site(i)}, names{}
	for n, x := range a.f.parts(i + 1) {
		options := a.options(x)
		for _, o := range options {
			if o.key == "name" {
				if t, ok := a.p.constant(a.f, o.span, deep); ok {
					call.Tool = t
				}
			} else if itsBody.MatchString(o.key) {
				sent.add(a.fieldsOf(o.span, 2)...)
			}
		}
		if t, ok := a.p.constant(a.f, x, deep); ok && n == 0 {
			call.Tool = t
		} else if n == 1 && a.f.py && a.f.is(x.a, "{") {
			sent.add(a.fieldsOf(x, 2)...)
		}
	}
	call.Sends = sent.text()
	return call
}
