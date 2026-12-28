package code

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/schema"
)

type Quote struct {
	Text     string `json:"text"`
	Site     string `json:"site"`
	Inferred bool   `json:"inferred"`
}

type Route struct {
	Method     string     `json:"method"`
	Path       string     `json:"path"`
	Name       string     `json:"name"`
	Site       string     `json:"site"`
	Access     []Quote    `json:"access"`
	Others     []Quote    `json:"others"`
	Action     string     `json:"action"`
	ActionSite string     `json:"actionSite"`
	View       string     `json:"view"`
	Tables     []TableUse `json:"tables"`
	UsedFrom   []Quote    `json:"usedFrom"`
	Sends      []string   `json:"sends"`
	Page       bool       `json:"page"`
	fn         *calls.Function

	schema.Exchange
}

var opens = regexp.MustCompile(`(?i)^(permitAll|AllowAnonymous|PUBLIC_ACCESS)\b`)

func (r Route) Opened() string {
	for _, q := range r.Others {
		if opens.MatchString(q.Text) {
			return q.Text
		}
	}
	return ""
}

type routeContext struct {
	prefix, name, ctrl, ns string
	mw                     []Quote
	without                []string
}

func (c routeContext) duplicate() routeContext {
	c.mw, c.without = slices.Clone(c.mw), slices.Clone(c.without)
	return c
}

func joinPath(a, b string) string {
	return "/" + strings.Trim(strings.Trim(a, "/")+"/"+strings.Trim(b, "/"), "/")
}

var (
	isAccess    = regexp.MustCompile(`(?i)^(auth|can|role|roles|permission|permissions|role_or_permission|ability|abilities|scope|scopes|client|admin|verified|signed|password\.confirm)([:.].*)?$`)
	accessClass = regexp.MustCompile(`(Authenticate|Autentic|Autoriz|Permiso|Authoriz|EnsureEmailIsVerified|ValidateSignature|RequirePassword|Admin|Permission|Role|Ability|Abilities|Scope)`)
	inMethod    = regexp.MustCompile(`(?i)^(authorize|authorizeForUser|authorizeResource|denyAccessUnlessGranted|(check|ensure|require)\w*(permission|access|role|admin|auth|login|owner)\w*|validate(auth|permission|access|role|owner)\w*|hash_equals|(verify|validate|check)\w*signature\w*)$`)
	verbs       = map[string]string{"get": "GET", "post": "POST", "put": "PUT", "patch": "PATCH", "delete": "DELETE", "options": "OPTIONS", "any": "ANY", "match": "", "view": "GET", "redirect": "ANY", "permanentRedirect": "ANY", "livewire": "GET", "inertia": "GET", "fallback": "GET"}
	noRoute     = map[string]bool{"bind": true, "model": true, "pattern": true, "patterns": true, "has": true, "is": true, "current": true, "currentRouteName": true, "currentRouteAction": true, "getRoutes": true, "input": true, "getCurrentRoute": true, "macro": true, "aliasMiddleware": true, "middlewareGroup": true, "pushMiddlewareToGroup": true, "prependMiddlewareToGroup": true, "resourceVerbs": true, "getCurrentRequest": true, "singularResourceParameters": true, "matched": true, "substituteBindings": true, "hasMacro": true, "uses": true, "bindings": true}
)

func (p *project) notice(s string) {
	if !slices.Contains(p.r.Notices, s) {
		p.r.Notices = append(p.r.Notices, s)
	}
}

func (p *project) inLaravel(file string) (string, bool) {
	own, ok := strings.CutPrefix(file, p.home)
	return own, ok && p.r.Laravel
}

func (p *project) ofLaravel(file string) bool {
	_, ok := p.inLaravel(file)
	return ok || slices.ContainsFunc(p.apart, func(home string) bool { return strings.HasPrefix(file, home) })
}

func (p *project) laravel() {
	for _, home := range p.apart {
		p.notice("There is another Laravel application in " + home + ": its routes are not read. Open that folder to see it.")
	}
	for _, c := range p.classes {
		if short(c.name) == "Kernel" {
			p.kernel(c.f)
		}
	}
	if f := p.sources[p.home+"bootstrap/app.php"]; f != nil {
		p.startup(f)
	}
	for _, r := range sorted(p.sources) {
		f := p.sources[r]
		own, ok := p.inLaravel(r)
		if ok && !strings.HasPrefix(own, "routes/") && own != "bootstrap/app.php" && !strings.HasPrefix(own, "tests/") && !strings.HasPrefix(own, "resources/") {
			p.routes(f, 0, len(f.ts), routeContext{}, false)
		}
	}
	for _, group := range []string{"web", "api"} {
		r := p.home + "routes/" + group + ".php"
		c := routeContext{mw: []Quote{{group, r + ":1", true}}}
		if group == "api" {
			c.prefix = "api"
		}
		if !p.loaded[r] {
			p.reads(p.sources[r], c)
		}
	}
	for _, r := range sorted(p.sources) {
		own, ok := p.inLaravel(r)
		if !ok || path.Dir(own) != "routes" || p.loaded[r] || own == "routes/console.php" || own == "routes/channels.php" {
			continue
		}
		before := len(p.r.Routes)
		p.reads(p.sources[r], routeContext{})
		if len(p.r.Routes) > before {
			p.notice("It was not seen who loads " + r + ": its prefix and access control may be different.")
		}
	}
}

func sorted[T any](m map[string]T) (r []string) {
	for k := range m {
		r = append(r, k)
	}
	slices.Sort(r)
	return r
}

func (p *project) reads(f *source, c routeContext) {
	if f == nil || p.loading[f.route] {
		return
	}
	p.loaded[f.route], p.loading[f.route] = true, true
	p.routes(f, 0, len(f.ts), c, true)
	delete(p.loading, f.route)
}

func (p *project) startup(f *source) {
	routes := -1
	for i := range f.ts {
		if f.k(i) != 'i' || !f.is(i-1, "->") || !f.is(i+1, "(") {
			continue
		}
		ar := f.parts(i + 1)
		switch f.ts[i].t {
		case "withRouting":
			routes = i
		case "web", "api":
			for _, x := range ar {
				if x.n != "remove" && x.n != "replace" {
					p.groups[f.ts[i].t] = append(p.groups[f.ts[i].t], f.texts(x)...)
				}
			}
		case "alias":
			if len(ar) > 0 {
				for _, x := range f.list(ar[0]) {
					p.alias[x.key], _ = f.text(x.v)
				}
			}
		case "group", "appendToGroup", "prependToGroup":
			if len(ar) > 1 {
				if s, ok := f.text(ar[0]); ok {
					p.groups[s] = append(p.groups[s], f.texts(ar[1])...)
				}
			}
		}
	}
	if routes >= 0 {
		p.withRoutes(f, routes)
	}
}

func (p *project) withRoutes(f *source, i int) {
	ar, api := f.parts(i+1), "api"
	for _, x := range ar {
		if s, ok := f.text(x); ok && x.n == "apiPrefix" {
			api = s
		}
	}
	for _, x := range ar {
		switch x.n {
		case "web", "api":
			c := routeContext{mw: []Quote{{x.n, f.site(x.a), false}}}
			if x.n == "api" {
				c.prefix = api
			}
			for _, y := range f.list(x) {
				p.reads(p.file(f, y.v), c)
			}
		case "health":
			if s, ok := f.text(x); ok {
				p.r.Routes = append(p.r.Routes, Route{Method: "GET", Path: joinPath("", s), Action: "Laravel status", Site: f.site(x.a), fn: p.trace.entry(f, "GET "+joinPath("", s), f.site(x.a))})
			}
		}
	}
	p.routes(f, i+2, f.par[i+1], routeContext{}, true)
}

func (p *project) kernel(f *source) {
	for i := range f.ts {
		if f.k(i) != 'v' || !f.is(i+1, "=") || !f.is(i+2, "[") {
			continue
		}
		for _, x := range f.list(stretch{"", i + 2, f.par[i+2] + 1}) {
			switch f.ts[i].t {
			case "$middlewareGroups":
				p.groups[x.key] = append(p.groups[x.key], f.texts(x.v)...)
			case "$middlewareAliases", "$routeMiddleware":
				p.alias[x.key], _ = f.text(x.v)
			}
		}
	}
}

func (p *project) routes(f *source, a, b int, ctx routeContext, inRoutes bool) {
	for i := a; i < b; i++ {
		if g := p.included(f, i); g != nil && (inRoutes || path.Dir(g.route) == p.home+"routes") {
			p.reads(g, ctx)
			continue
		}
		is := f.k(i) == 'i' && f.is(i+1, "::") && short(f.ts[i].t) == "Route" && strings.HasSuffix(f.resolve(f.ts[i].t), "Route") ||
			inRoutes && f.k(i) == 'v' && (f.ts[i].t == "$router" || f.ts[i].t == "$app") && f.is(i+1, "->")
		if !is {
			continue
		}
		cs, end := f.chain(i + 1)
		p.declares(f, i, cs, ctx.duplicate(), inRoutes)
		i = max(i, end-1)
	}
}

func (p *project) middleware(f *source, c *routeContext, ar []stretch) {
	for _, x := range ar {
		for _, y := range f.list(x) {
			if s, ok := f.text(y.v); ok {
				c.mw = append(c.mw, Quote{s, f.site(y.v.a), false})
			} else {
				c.mw = append(c.mw, Quote{"undetermined middleware", f.site(y.v.a), true})
			}
		}
	}
}

func (f *source) ref(c routeContext, x stretch) string {
	if f.is(x.a, "[") {
		t := f.parts(x.a)
		if len(t) == 0 {
			return ""
		}
		k, ok := f.text(t[0])
		if !ok {
			return ""
		}
		if len(t) > 1 {
			m, _ := f.text(t[1])
			return k + "@" + m
		}
		return k + "@__invoke"
	}
	s, ok := f.text(x)
	if !ok || s == "" {
		return ""
	}
	if f.k(x.a) == 'i' {
		return s + "@__invoke"
	}
	if !strings.Contains(s, "@") && c.ctrl != "" {
		return c.ctrl + "@" + s
	}
	if !strings.Contains(s, "@") && !strings.Contains(s, "Controller") {
		return ""
	}
	if !strings.Contains(s, "@") {
		s += "@__invoke"
	}
	if strings.HasPrefix(s, `App\`) || strings.HasPrefix(s, `\`) {
		return strings.TrimPrefix(s, `\`)
	}
	if c.ns != "" && strings.Contains(c.ns, `\`) {
		return c.ns + `\` + s
	}
	return strings.ReplaceAll(`App\Http\Controllers\`+c.ns+`\`+s, `\\`, `\`)
}

func (p *project) resource(f *source, i int, kind, name, ref string, c routeContext, only, except []string) {
	k, _, _ := strings.Cut(ref, "@")
	parts := strings.Split(strings.ReplaceAll(strings.Trim(name, "/"), "/", "/."), ".")
	base, lastOne := "", ""
	for n, x := range parts {
		slash := strings.HasSuffix(x, "/")
		x = strings.Trim(x, "/")
		base += "/" + x
		lastOne = strings.ReplaceAll(singular(x), "-", "_")
		if n < len(parts)-1 && !slash {
			base += "/{" + lastOne + "}"
		}
	}
	one := base + "/{" + lastOne + "}"
	allOf := [][3]string{{"index", "GET", base}, {"create", "GET", base + "/create"}, {"store", "POST", base}, {"show", "GET", one}, {"edit", "GET", one + "/edit"}, {"update", "PUT|PATCH", one}, {"destroy", "DELETE", one}}
	if strings.Contains(kind, "ingleton") {
		allOf = [][3]string{{"show", "GET", base}, {"edit", "GET", base + "/edit"}, {"update", "PUT|PATCH", base}}
	}
	for _, x := range allOf {
		if strings.HasPrefix(kind, "api") && (x[0] == "create" || x[0] == "edit") || only != nil && !slices.Contains(only, x[0]) || slices.Contains(except, x[0]) {
			continue
		}
		r := Route{Method: x[1], Path: joinPath(c.prefix, x[2]), Site: f.site(i), Name: c.name + strings.ReplaceAll(strings.Trim(name, "/"), "/", ".") + "." + x[0]}
		r.fn = p.trace.entry(f, x[1]+" "+r.Path, r.Site)
		d := c.duplicate()
		p.action(&r, &d, k+"@"+x[0])
		p.seal(r, d)
	}
}

func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies"):
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "sses"), strings.HasSuffix(s, "xes"), strings.HasSuffix(s, "ches"), strings.HasSuffix(s, "shes"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "ss"), strings.HasSuffix(s, "us"):
		return s
	}
	return strings.TrimSuffix(s, "s")
}

func (p *project) action(r *Route, c *routeContext, ref string) {
	k, m, _ := strings.Cut(ref, "@")
	if k == "" {
		r.Action = "undetermined"
		return
	}
	r.Action = short(k)
	if m != "__invoke" {
		r.Action += "@" + m
	}
	cl := p.lookup(k)
	me := p.method(cl, m)
	if cl == nil {
		return
	}
	for _, x := range p.lineage(cl) {
		p.inClass(c, x, m)
	}
	if me == nil {
		return
	}
	r.ActionSite = fmt.Sprintf("%s:%d", me.f.route, me.l)
	t := &body{tracer: p.trace, fn: r.fn, f: me.f}
	for _, v := range sorted(me.params) {
		x := p.lookup(me.params[v])
		if p.isModel(x) {
			t.record(x, "find", me.paramsEn[v])
			continue
		}
		for _, n := range []string{"authorize", "rules"} {
			if p.is(x, "FormRequest") {
				t.invoke(x, n, me.paramsEn[v])
			}
		}
		if a := p.method(x, "authorize"); a != nil && x.parent != "" && !(a.b-a.a == 3 && a.f.is(a.a+1, "true")) {
			r.Access = append(r.Access, Quote{"authorize from " + short(x.name), fmt.Sprintf("%s:%d", a.f.route, a.l), true})
		}
	}
	r.fn.CallsTo = append(r.fn.CallsTo, calls.Call{To: p.trace.method(me, cl), Site: r.Site})
	f := me.f
	for i := me.a; i < me.b; i++ {
		if f.k(i) == 'i' && f.is(i+1, "(") && (inMethod.MatchString(f.ts[i].t) || (f.is(i-1, "::") && short(f.ts[i-2].t) == "Gate" || f.is(i-1, "->")) && regexp.MustCompile(`^(can|cannot|cant|denies|allows)$`).MatchString(f.ts[i].t)) {
			c := Quote{f.ts[i].t + "() in the code", f.site(i), true}
			if !slices.ContainsFunc(r.Access, func(x Quote) bool { return x.Text == c.Text }) {
				r.Access = append(r.Access, c)
			}
		}
	}
}

func (p *project) inClass(c *routeContext, k *cls, m string) {
	f := k.f
	valid := func(only, except []string) bool {
		return (only == nil || slices.Contains(only, m)) && !slices.Contains(except, m)
	}
	if x := k.methods["__construct"]; x != nil {
		for i := x.a; i < x.b; i++ {
			if !f.is(i, "$this") && f.k(i) != 'v' || f.ts[i].t != "$this" {
				continue
			}
			cs, _ := f.chain(i + 1)
			if len(cs) == 0 || len(cs[0].args) == 0 || cs[0].n != "middleware" && cs[0].n != "authorizeResource" {
				continue
			}
			if cs[0].n == "authorizeResource" {
				c.mw = append(c.mw, Quote{"can: authorizeResource", f.site(i), false})
				continue
			}
			var only, except []string
			reads := func(n string, t stretch) {
				if n == "only" {
					only = append(only, f.texts(t)...)
				} else if n == "except" {
					except = append(except, f.texts(t)...)
				}
			}
			if len(cs[0].args) > 1 {
				for _, y := range f.list(cs[0].args[1]) {
					reads(y.key, y.v)
				}
			}
			for _, l := range cs[1:] {
				for _, y := range l.args {
					reads(l.n, y)
				}
			}
			if valid(only, except) {
				p.middleware(f, c, cs[0].args[:1])
			}
		}
	}
	x := k.methods["middleware"]
	if x == nil {
		return
	}
	for i := x.a; i < x.b; i++ {
		if f.is(i, "return") && f.is(i+1, "[") {
			for _, y := range f.parts(i + 1) {
				if f.is(y.a, "new") && f.is(y.a+2, "(") {
					var ar []stretch
					var only, except []string
					for _, z := range f.parts(y.a + 2) {
						switch z.n {
						case "only":
							only = f.texts(z)
						case "except":
							except = f.texts(z)
						case "", "middleware":
							ar = append(ar, z)
						}
					}
					if valid(only, except) && len(ar) > 0 {
						p.middleware(f, c, ar[:1])
					}
				} else {
					p.middleware(f, c, []stretch{y})
				}
			}
			return
		}
	}
}

func (p *project) seal(r Route, c routeContext) {
	if r.View != "" {
		r.fn.CallsTo = append(r.fn.CallsTo, calls.Call{To: p.trace.screen(r.View), Site: r.Site})
	}
	r.Tables, r.View = reached(r.fn)
	var access []Quote
	var before []calls.Call
	for _, m := range c.mw {
		if slices.Contains(c.without, m.Text) {
			continue
		}
		own, _, _ := strings.Cut(m.Text, ":")
		if k := p.lookup(cmp.Or(p.alias[own], own)); p.method(k, "handle") != nil {
			before = append(before, calls.Call{To: p.trace.method(p.method(k, "handle"), k), Site: m.Site})
		}
		is, ded := classify(m.Text)
		if n, _, _ := strings.Cut(m.Text, ":"); !is && p.alias[n] != "" {
			is, _ = classify(p.alias[n])
			ded = is
		}
		if !is {
			for _, d := range p.groups[m.Text] {
				if s, x := classify(d); s && !slices.Contains(c.without, d) {
					access = append(access, Quote{short(d) + " (group " + m.Text + ")", m.Site, x})
				}
			}
		}
		m.Text = short(m.Text)
		m.Inferred = m.Inferred || ded
		if is {
			access = append(access, m)
		} else {
			r.Others = append(r.Others, m)
		}
	}
	var u []Quote
	for _, x := range append(access, r.Access...) {
		if !slices.ContainsFunc(u, func(y Quote) bool { return y.Text == x.Text }) {
			u = append(u, x)
		}
	}
	r.Access = u
	r.fn.CallsTo = append(before, r.fn.CallsTo...)
	p.r.Routes = append(p.r.Routes, r)
}

func classify(m string) (access, inferred bool) {
	if !strings.Contains(m, `\`) {
		return isAccess.MatchString(m), false
	}
	n := short(m)
	n, _, _ = strings.Cut(n, ":")
	if strings.HasPrefix(n, "RedirectIfAuth") || n == "AuthenticateSession" {
		return false, false
	}
	return accessClass.MatchString(n), !strings.HasPrefix(m, `Illuminate\`)
}

var publicFolders = []string{"public", "public_html", "www", "htdocs", "web"}

func (p *project) published(app string) string {
	for _, d := range publicFolders {
		for r := range p.sources {
			if strings.HasPrefix(r, app+d+"/") {
				return app + d + "/"
			}
		}
	}
	return app
}

func (p *project) application(file string, isRoot func(string) bool) string {
	for d := path.Dir(file); d != "."; d = path.Dir(d) {
		if isRoot(d + "/composer.json") {
			return d + "/"
		}
	}
	return ""
}

func (p *project) vanilla(isFile func(string) bool) {
	roots, noPublic := map[string]string{}, false
	routers := p.ownRoutes()
	for _, r := range sorted(p.sources) {
		if p.ofLaravel(r) {
			continue
		}
		app := p.application(r, isFile)
		root, known := roots[app]
		if !known {
			root = p.published(app)
			roots[app] = root
		}
		if !strings.HasPrefix(r, root) {
			continue
		}
		if rule := p.r.Server.File(r); rule != nil {
			file, _, _ := strings.Cut(rule.Site, ":")
			p.notice(file + " closes some files, and they do not count as routes. Only Apache obeys it.")
			continue
		}
		f := p.sources[r]
		if slices.ContainsFunc(p.includedOnes(f, nil), func(g *source) bool { return slices.Contains(routers, g) }) {
			continue
		}
		noPublic = noPublic || root == ""
		x := Route{Method: "GET", Path: "/" + strings.TrimPrefix(r, root), Site: r + ":1", Action: r, ActionSite: r + ":1"}
		for _, g := range p.includedOnes(f, nil) {
			for i := range g.ts {
				if g.k(i) != 'v' {
					continue
				}
				if g == f && g.ts[i].t == "$_POST" {
					x.Method = "POST"
				}
				if g.ts[i].t == "$_SESSION" && x.Access == nil {
					x.Access = []Quote{{"checks the session", g.site(i), true}}
				}
			}
		}
		x.fn = p.trace.file(f)
		x.fn.Name = x.Method + " " + x.Path
		x.Tables, _ = reached(x.fn)
		p.r.Routes = append(p.r.Routes, x)
	}
	if noPublic {
		p.notice("There is no public folder: it is assumed that the server publishes the whole folder, so every .php counts as a route.")
	}
}
