package scripts

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

type Asked struct {
	Route int
	Site  string
	Sends []string
}

type Part struct {
	File   string
	Fields []string
	Asks   []Asked
}

type Address struct{ Method, Path string }

var (
	markup  = regexp.MustCompile(`<([A-Z]\w*[\s/>.]|(div|form|input|button|section|main|span|p|a|ul|h[1-6])\b)`)
	control = regexp.MustCompile(`(?i)<([\w.-]*(?:field|input|select|textarea|password|checkbox)[\w.-]*)\b((?:[^<>{}]|=>|\{[^{}]*\})*)`)
	called  = []*regexp.Regexp{regexp.MustCompile(`(?:^|\s)(?:name|formControlName)=\{?["']([\w.\[\]-]+)["']`), regexp.MustCompile(`(?:register|getFieldProps|getInputProps)\(\s*["']([\w.]+)["']`),
		regexp.MustCompile(`(?:v-model(?:\.\w+)*=["']|bind:value=\{|[\s]value=\{)\s*(?:[\w$]+\.)*(\w+)\s*["'}]`), regexp.MustCompile(`(?:^|\s)id=["']([\w-]+)["']`)}
	unseen  = regexp.MustCompile(`(?i)type=["'](hidden|submit|button|reset)`)
	handles = regexp.MustCompile(`^on[A-Z]`)
	carries = regexp.MustCompile(`^(stringify|send|FormData|URLSearchParams)$`)
	sendsBy = regexp.MustCompile(`^(get|post|put|patch|delete|del)$`)
)

type front struct {
	p       *project
	byPath  map[string][]int
	routes  []Address
	seen    map[*source]bool
	fields  map[*source][]string
	given   map[*source][]gift
	doing   map[string]bool
	reached map[string]reach
	within  map[*source]map[string]span
}

type gift struct {
	name  string
	from  *source
	value span
}

type reach struct {
	asks []Asked
	open []string
}

func Parts(files []File, routes []Address) (r []Part) {
	x := &front{p: newProject(files), routes: routes, byPath: map[string][]int{}, seen: map[*source]bool{}, fields: map[*source][]string{},
		given: map[*source][]gift{}, doing: map[string]bool{}, reached: map[string]reach{}, within: map[*source]map[string]span{}}
	for i, a := range routes {
		k := address(a.Path)
		x.byPath[k] = append(x.byPath[k], i)
	}
	for _, a := range files {
		if f := x.p.files[a.Path]; f != nil && !f.py && paints(a) {
			x.seen[f], x.fields[f] = true, fieldsOf(a.Text)
		}
	}
	names := sorted(x.p.files)
	for _, n := range names {
		if f := x.p.files[n]; x.seen[f] {
			x.gifts(f)
		}
	}
	all, taken := map[*source][]Asked{}, map[*source]map[int]bool{}
	for _, n := range names {
		f := x.p.files[n]
		if !x.seen[f] {
			continue
		}
		own := x.follow(f, span{0, len(f.ts)})
		all[f] = append(all[f], own.asks...)
		for _, g := range x.given[f] {
			if !slices.Contains(own.open, g.name) && !(handles.MatchString(g.name) && len(x.fields[f]) > 0) {
				continue
			}
			for _, a := range x.gift(g) {
				if taken[g.from] == nil {
					taken[g.from] = map[int]bool{}
				}
				taken[g.from][a.Route] = true
				all[f] = append(all[f], a)
			}
		}
	}
	for _, n := range names {
		f := x.p.files[n]
		part := Part{File: n, Fields: x.fields[f]}
		for _, a := range all[f] {
			if !taken[f][a.Route] && !slices.ContainsFunc(part.Asks, func(b Asked) bool { return b.Route == a.Route }) {
				part.Asks = append(part.Asks, a)
			}
		}
		if part.Asks != nil {
			r = append(r, part)
		}
	}
	return r
}

func paints(a File) bool {
	e := path.Ext(a.Path)
	return e == ".vue" || e == ".svelte" || e != ".ts" && markup.MatchString(a.Text)
}

func (x *front) gift(g gift) []Asked {
	k := "gift " + g.from.path + itoa(g.value.a)
	if x.doing[k] {
		return nil
	}
	x.doing[k] = true
	defer delete(x.doing, k)
	in := x.follow(g.from, g.value)
	asks := slices.Clone(in.asks)
	for _, up := range x.given[g.from] {
		if slices.Contains(in.open, up.name) {
			asks = append(asks, x.gift(up)...)
		}
	}
	return asks
}

func (x *front) gifts(f *source) {
	for i := range f.ts {
		if !f.is(i, "<") || f.k(i+1) != 'i' || f.ts[i+1].t[0] < 'A' || f.ts[i+1].t[0] > 'Z' {
			continue
		}
		to := x.fileOf(x.p.lookup(f, f.ts[i+1].t, deep))
		if to == nil || to == f || !x.seen[to] {
			continue
		}
		for j := i + 2; j < len(f.ts) && !f.is(j, ">"); j++ {
			if f.k(j) == 'i' && f.is(j+1, "=") && f.is(j+2, "{") {
				x.given[to] = append(x.given[to], gift{f.ts[j].t, f, span{j + 3, f.par[j+2]}})
				j = f.par[j+2]
			} else if f.is(j, "{") {
				j = f.par[j]
			}
		}
	}
}

func (x *front) fileOf(t target) *source {
	switch {
	case t.fn != nil:
		return t.fn.f
	case t.cls != nil:
		return t.cls.f
	case t.file != nil:
		return t.file
	}
	return t.f
}

func (x *front) follow(f *source, s span) (r reach) {
	k := f.path + " " + itoa(s.a) + "-" + itoa(s.b)
	if done, is := x.reached[k]; is || x.doing[k] {
		return done
	}
	x.doing[k] = true
	defer delete(x.doing, k)
	add := func(in reach, site string, open bool) {
		for _, a := range in.asks {
			if a.Site = site; !slices.ContainsFunc(r.asks, func(b Asked) bool { return b.Route == a.Route }) {
				r.asks = append(r.asks, a)
			}
		}
		if open {
			r.open = append(r.open, in.open...)
		}
	}
	for i := s.a; i < s.b; i++ {
		if f.k(i) == 's' {
			if n, at := x.request(f, i, s); n >= 0 {
				add(reach{asks: []Asked{{Route: n, Sends: x.sends(f, at, s)}}}, f.site(i), false)
			}
			continue
		}
		alone := s.b == s.a+1 || f.is(i-1, "{") && f.is(i-2, "=") && f.is(i+1, "}") || f.is(i-1, ":") && !f.is(i+1, ".")
		if f.k(i) != 'i' || notNames.MatchString(f.ts[i].t) || !f.is(f.generic(i)+1, "(") && !alone && !x.last(f, i, s) {
			continue
		}
		to := x.named(f, i)
		switch {
		case to.fn != nil && to.fn.f == f && i >= to.fn.body.a && i < to.fn.body.b:
		case to.fn != nil && to.fn.f != f && x.seen[to.fn.f] && f.ts[i].t[0] >= 'A' && f.ts[i].t[0] <= 'Z':
		case to.fn != nil:
			in := x.follow(to.fn.f, to.fn.body)
			if isHook.MatchString(to.fn.name) {
				in.asks = x.usedOf(in.asks, to.fn, f)
			}
			add(in, f.site(i), to.fn.f == f)
		case to.none():
			if in, is := x.inside(f, f.ts[i].t); is && (i < in.a || i >= in.b) {
				add(x.follow(f, in), f.site(i), true)
			} else if !is {
				r.open = append(r.open, f.ts[i].t)
			}
		}
	}
	slices.Sort(r.open)
	r.open = slices.Compact(r.open)
	x.reached[k] = r
	return r
}

func (x *front) last(f *source, i int, s span) bool {
	return f.is(i-1, ".") && (i+1 == s.b || f.is(i+1, "}") && f.up[i] >= 0 && f.is(f.up[i]-1, "="))
}

func (x *front) named(f *source, i int) target {
	n := f.ts[i].t
	if !f.is(i-1, ".") {
		if _, is := f.vars[n]; is && f.funcs[n] == nil {
			return target{}
		}
		return x.p.lookup(f, n, deep)
	}
	if on := f.textAt(i - 2); on == "this" || on == "props" {
		if t := f.imports[n]; on == "props" && t.name != "" {
			return x.p.lookup(f, n, deep)
		}
		return target{}
	}
	if f.k(i-2) == 'i' && !f.is(i-3, ".") {
		if t := x.p.lookup(f, f.ts[i-2].t, deep); !t.none() {
			return x.p.member(t, n)
		}
	}
	return target{file: f}
}

func (x *front) usedOf(asks []Asked, hook *function, by *source) (r []Asked) {
	names := map[string]bool{}
	for i := range by.ts {
		if by.k(i) == 'i' {
			names[by.ts[i].t] = true
		}
	}
	for _, a := range asks {
		named, used := false, false
		if x.routes[a.Route].Method != "GET" {
			for n := range x.declared(hook.f) {
				s, _ := x.inside(hook.f, n)
				if s.a > hook.body.a && s.b <= hook.body.b && slices.ContainsFunc(x.follow(hook.f, s).asks, func(b Asked) bool { return b.Route == a.Route }) {
					named, used = true, used || names[n]
				}
			}
			if used = used || !named && (names["mutate"] || names["mutateAsync"]); !used {
				continue
			}
		}
		r = append(r, a)
	}
	return r
}

func (x *front) inside(f *source, n string) (span, bool) {
	s, is := x.declared(f)[n]
	return s, is
}

func (x *front) declared(f *source) map[string]span {
	if x.within[f] != nil {
		return x.within[f]
	}
	r := map[string]span{}
	x.within[f] = r
	for i := range f.ts {
		if f.k(i) != 'i' || f.is(i-1, ".") || r[f.ts[i].t].b > 0 {
			continue
		}
		if f.is(i+1, "=") && !f.is(i+2, "{") {
			if s := (span{i + 2, f.ends(i + 2)}); f.has(s, "=>") || f.has(s, "function") || f.has(s, "useMutation") {
				r[f.ts[i].t] = s
			}
		} else if f.is(i+1, "(") {
			if e := f.par[i+1] + 1; f.is(e, "{") && (f.is(i-1, "function") || f.is(i-1, "async") || f.ts[i].first) {
				r[f.ts[i].t] = span{e, f.par[e]}
			}
		}
	}
	return r
}

func (x *front) request(f *source, i int, s span) (int, int) {
	text := f.ts[i].t
	if f.is(i+1, "(") && strings.Contains(text, "{}") {
		for _, p := range f.parts(i + 1) {
			v, known := x.p.constant(f, p, deep)
			if !known {
				v = "*"
			}
			text = strings.Replace(text, "{}", v, 1)
		}
	}
	at := i
	if f.is(i-1, "=") && f.k(i-2) == 'i' {
		for j := i + 1; j < s.b; j++ {
			if f.k(j) == 'i' && f.ts[j].t == f.ts[i-2].t && f.up[j] >= 0 && f.is(f.up[j], "(") {
				at = j
				break
			}
		}
	}
	method, called := x.method(f, at)
	if _, after, has := strings.Cut(text, "://"); has {
		_, text, _ = strings.Cut(after, "/")
		text = "/" + text
	}
	text, _, _ = strings.Cut(text, "?")
	text = strings.TrimPrefix(text, "*")
	if !strings.HasPrefix(text, "/") {
		if !called || text == "" || strings.ContainsAny(text, " :") {
			return -1, 0
		}
		text = "/" + text
	}
	if len(text) < 2 {
		return -1, 0
	}
	k := address(text)
	for _, one := range []string{k, "/api" + k} {
		for _, n := range x.byPath[one] {
			if m := x.routes[n].Method; m == "ANY" || slices.Contains(strings.Split(m, "|"), method) {
				return n, at
			}
		}
	}
	return -1, 0
}

func (x *front) method(f *source, i int) (string, bool) {
	if up := f.up[i]; up > 0 && f.is(up, "(") {
		j := f.callee(up)
		if to := x.p.lookup(f, f.textAt(j), deep); to.fn != nil && isHook.MatchString(to.fn.name) {
			for k := to.fn.body.a; k < to.fn.body.b; k++ {
				if v := to.fn.f.ts[k].t; to.fn.f.k(k) == 'i' && to.fn.f.is(k+1, "(") && sendsBy.MatchString(v) {
					return verbOf(v), true
				}
			}
		}
		if v := strings.ToLower(f.textAt(j)); f.is(j-1, ".") && sendsBy.MatchString(v) {
			return verbOf(v), true
		}
	}
	return f.sentWith(i), false
}

func verbOf(name string) string {
	if name == "del" {
		return "DELETE"
	}
	return strings.ToUpper(name)
}

func (x *front) sends(f *source, i int, s span) (r []string) {
	keys := func(open int) {
		for _, p := range f.parts(open) {
			if k := f.k(p.a); (k == 'i' || k == 's') && !f.is(p.a, ".") && !slices.Contains(r, f.ts[p.a].t) {
				r = append(r, f.ts[p.a].t)
			}
		}
	}
	if m, called := x.method(f, i); m == "GET" {
		return nil
	} else if called {
		if f.is(i+1, "(") {
			i = f.par[i+1]
		}
		if f.is(i+1, ",") && f.is(i+2, "{") {
			keys(i + 2)
			return r
		}
	}
	for j := i; j < s.b && r == nil; j++ {
		if f.is(j, "{") && (f.is(j-1, "(") && f.k(j-2) == 'i' && carries.MatchString(f.ts[j-2].t) || f.is(j-1, ":") && (f.is(j-2, "data") || f.is(j-2, "body") || f.is(j-2, "requestBody"))) {
			keys(j)
		}
	}
	return r
}

func fieldsOf(text string) (r []string) {
	for _, m := range control.FindAllStringSubmatch(text, -1) {
		if unseen.MatchString(m[2]) {
			continue
		}
		for _, by := range called {
			if n := by.FindStringSubmatch(m[2]); n != nil {
				if name := n[1][strings.LastIndex(n[1], ".")+1:]; !slices.Contains(r, name) && name != "value" {
					r = append(r, name)
				}
				break
			}
		}
	}
	return r
}
