package code

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

var (
	asksPath  = regexp.MustCompile(`^(REQUEST_URI|PATH_INFO|REDIRECT_URL)$`)
	signsIn   = regexp.MustCompile(`(?i)(^|/)(log-?in|sign-?in|log-?out|sign-?out|register|sign-?up|callback)(/|$)`)
	turnsAway = regexp.MustCompile(`(?i)^(exit|die|header|throw|abort|redirect|http_response_code)$`)
)

type ownRouter struct {
	*project
	f      *source
	path   map[string]bool
	method map[string]bool
	within []methodRange
	groups []methodRange
	byHand bool
	bodies []stretch
	guard  *Quote
}

type methodRange struct {
	stretch
	method string
}

func (p *project) ownRoutes() (routers []*source) {
	for _, r := range sorted(p.sources) {
		if p.ofLaravel(r) {
			continue
		}
		x := &ownRouter{project: p, f: p.sources[r], path: map[string]bool{}, method: map[string]bool{}}
		x.variables()
		before := len(p.r.Routes)
		x.guard = x.fromWhoIncludes()
		x.read()
		if len(p.r.Routes) > before {
			routers = append(routers, x.f)
			if !x.byHand {
				continue
			}
			p.notice("The routes of " + r + " are compared by hand: one that is compared in another way may be missing.")
		}
	}
	return routers
}

func (x *ownRouter) variables() {
	f := x.f
	for i := range f.ts {
		if f.k(i) != 'v' || !f.is(i+1, "=") || f.is(i+2, "=") {
			continue
		}
		for j := i + 2; j < len(f.ts) && !f.is(j, ";"); j++ {
			x.path[f.ts[i].t] = x.path[f.ts[i].t] || f.k(j) == 's' && asksPath.MatchString(f.ts[j].t)
			x.method[f.ts[i].t] = x.method[f.ts[i].t] || f.k(j) == 's' && f.ts[j].t == "REQUEST_METHOD"
		}
	}
}

func (x *ownRouter) read() {
	f := x.f
	for i := range f.ts {
		if f.k(i) == 'v' {
			x.declared(i)
			continue
		}
		if f.k(i) != 'i' {
			continue
		}
		switch strings.ToLower(f.ts[i].t) {
		case "if", "elseif":
			if f.is(i+1, "(") {
				x.compared(i)
			}
		case "switch":
			if f.is(i+1, "(") {
				x.cases(i)
			}
		case "array_key_exists":
			if ar := f.parts(i + 1); len(ar) == 2 && x.isPath(ar[0].a) {
				x.table(f.ts[ar[1].a].t)
			}
		case "isset":
			if f.k(i+2) == 'v' && f.is(i+3, "[") && x.isPath(i+4) {
				x.table(f.ts[i+2].t)
			}
		}
	}
}

func (x *ownRouter) isPath(i int) bool {
	return x.f.k(i) == 'v' && x.path[x.f.ts[i].t] || x.f.k(i) == 's' && asksPath.MatchString(x.f.ts[i].t)
}

func (x *ownRouter) isMethod(i int) bool {
	return x.f.k(i) == 'v' && x.method[x.f.ts[i].t] || x.f.k(i) == 's' && x.f.ts[i].t == "REQUEST_METHOD"
}

func (x *ownRouter) against(i int) int {
	f, before, after := x.f, i-1, i+1
	for f.is(before, "=") {
		before--
	}
	for f.is(after, "=") {
		after++
	}
	switch {
	case i-1-before >= 2 && !f.is(before, "!"):
		if f.is(before, "]") {
			before--
		}
		return before
	case after-i-1 >= 2:
		if f.is(after, "$_SERVER") {
			after += 2
		}
		return after
	}
	return -1
}

func (x *ownRouter) compared(i int) {
	f, end := x.f, x.f.par[i+1]
	var paths, methods []string
	for j := i + 2; j < end; j++ {
		if f.k(j) != 's' || f.ts[j].interpolated {
			continue
		}
		if with := x.against(j); x.isPath(with) {
			paths = append(paths, f.ts[j].t)
		} else if x.isMethod(with) {
			methods = append(methods, strings.ToUpper(f.ts[j].t))
		}
	}
	body := f.block(end + 1)
	if len(paths) == 0 && len(methods) == 1 {
		x.within = append(x.within, methodRange{body, methods[0]})
	}
	for _, at := range paths {
		if len(methods) == 0 {
			x.add(x.methodAt(i), at, i, body)
		}
		for _, m := range methods {
			x.add(m, at, i, body)
		}
	}
}

func (f *source) block(i int) stretch {
	if f.is(i, "{") {
		return stretch{"", i + 1, f.par[i]}
	}
	end := i
	for end < len(f.ts) && !f.is(end, ";") {
		end = max(end, f.par[end]) + 1
	}
	return stretch{"", i, min(end, len(f.ts))}
}

func (x *ownRouter) cases(i int) {
	f := x.f
	open := f.par[i+1] + 1
	if !f.is(open, "{") || !slices.ContainsFunc(f.span(i+2, open-1), x.isPath) {
		return
	}
	for j := open + 1; j < f.par[open]; j = max(j, f.par[j]) + 1 {
		if !f.is(j, "case") || f.k(j+1) != 's' {
			continue
		}
		end := j + 2
		for end < f.par[open] && !f.is(end, "break") {
			end = max(end, f.par[end]) + 1
		}
		x.add(x.methodAt(j), f.ts[j+1].t, j, stretch{"", j + 2, end})
	}
}

func (f *source) span(a, b int) (r []int) {
	for i := a; i < b; i++ {
		r = append(r, i)
	}
	return r
}

func (x *ownRouter) table(name string) {
	f := x.f
	for i := range f.ts {
		if f.k(i) != 'v' || f.ts[i].t != name || !f.is(i+1, "=") || !f.is(i+2, "[") {
			continue
		}
		for _, y := range f.list(stretch{"", i + 2, f.par[i+2] + 1}) {
			file, isText := f.text(y.v)
			if !isText || !strings.HasSuffix(file, ".php") {
				continue
			}
			if r := x.add("GET", y.key, y.v.a, stretch{}); r != nil {
				x.gives(r, file)
			}
		}
	}
}

func (x *ownRouter) gives(r *Route, file string) {
	for _, name := range sorted(x.sources) {
		if strings.HasSuffix("/"+name, "/"+strings.TrimPrefix(file, "/")) {
			r.Action, r.ActionSite, r.Page = name, name+":1", true
			r.fn.CallsTo = append(r.fn.CallsTo, calls.Call{To: x.trace.file(x.sources[name]), Site: r.Site})
			r.Tables, _ = reached(r.fn)
			return
		}
	}
}

func (x *ownRouter) methodAt(i int) string {
	for _, r := range slices.Backward(x.within) {
		if i >= r.a && i < r.b {
			return r.method
		}
	}
	return "ANY"
}

func (x *ownRouter) add(method, at string, i int, body stretch, handler ...*calls.Function) *Route {
	r := Route{Method: method, Path: joinPath("", at), Site: x.f.site(i)}
	if slices.ContainsFunc(x.r.Routes, func(o Route) bool { return o.Path == r.Path && (o.Method == method || o.Method == "ANY") }) {
		return nil
	}
	r.fn = x.trace.entry(x.f, method+" "+r.Path, r.Site)
	x.byHand = x.byHand || handler == nil && !x.f.is(i+1, "->")
	x.trace.trace(r.fn, x.f, body.a, body.b, nil, nil, nil)
	for _, h := range handler {
		r.fn.CallsTo = append(r.fn.CallsTo, calls.Call{To: h, Site: r.Site})
	}
	r.Action, r.ActionSite = "function", r.Site
	for _, c := range r.fn.CallsTo {
		if c.To.Name != "__construct" {
			r.Action, r.ActionSite = c.To.Owner+"@"+c.To.Name, c.To.Site
			break
		}
	}
	r.Tables, _ = reached(r.fn)
	if g := x.asks(r.Path, r.fn, i, body); g != nil {
		r.Access = []Quote{*g}
	}
	x.bodies = append(x.bodies, body)
	x.r.Routes = append(x.r.Routes, r)
	return &x.r.Routes[len(x.r.Routes)-1]
}

func (x *ownRouter) asks(at string, fn *calls.Function, i int, body stretch) *Quote {
	if x.guard != nil {
		return x.guard
	}
	if g := x.f.guard(0, i, x.bodies); g != nil {
		return g
	}
	if g := x.f.guard(body.a, body.b, nil); g != nil {
		return g
	}
	reaches := map[*calls.Function]bool{}
	var follow func(*calls.Function)
	follow = func(fn *calls.Function) {
		if reaches[fn] {
			return
		}
		reaches[fn] = true
		for _, c := range fn.CallsTo {
			follow(c.To)
		}
	}
	if signsIn.MatchString(at) {
		return nil
	}
	follow(fn)
	var found *Quote
	for v, fn := range x.trace.done {
		if reaches[fn] {
			if g := v.m.f.guard(v.m.a, v.m.b, nil); g != nil && (found == nil || g.Site < found.Site) {
				found = g
			}
		}
	}
	return found
}

func (x *ownRouter) fromWhoIncludes() *Quote {
	for _, name := range sorted(x.sources) {
		if f := x.sources[name]; f != x.f && slices.Contains(x.includedOnes(f, nil), x.f) {
			if g := f.guard(0, len(f.ts), nil); g != nil {
				return g
			}
		}
	}
	return nil
}

func (f *source) guard(a, b int, except []stretch) *Quote {
	for i := a; i < b; i++ {
		if n := slices.IndexFunc(except, func(s stretch) bool { return i >= s.a && i < s.b }); n >= 0 {
			i = except[n].b
			continue
		}
		if f.k(i) == 'i' && f.is(i+1, "(") && !f.is(i-1, "function") && inMethod.MatchString(f.ts[i].t) {
			return &Quote{f.ts[i].t + "() in the code", f.site(i), true}
		}
		if (f.is(i, "if") || f.is(i, "elseif")) && f.is(i+1, "(") && f.rejects(i+1) {
			return &Quote{"checks the session", f.site(i), true}
		}
	}
	return nil
}

func (f *source) rejects(open int) bool {
	if !slices.ContainsFunc(f.span(open, f.par[open]), func(i int) bool { return f.is(i, "$_SESSION") }) {
		return false
	}
	body := f.block(f.par[open] + 1)
	end := body.b
	if f.is(end+1, "else") {
		end = f.block(end + 2).b
	}
	return slices.ContainsFunc(f.span(body.a, end), func(i int) bool { return f.k(i) == 'i' && turnsAway.MatchString(f.ts[i].t) })
}
