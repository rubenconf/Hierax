package code

import (
	"fmt"
	"path"
	"strings"
)

var notReportable = map[string]bool{"where": true, "domain": true, "scopeBindings": true}

type declaration struct {
	p            *project
	f            *source
	c            routeContext
	at           int
	inRoutes     bool
	verb         *call
	name         string
	only, except []string
}

func (p *project) declares(f *source, i int, cs []call, c routeContext, inRoutes bool) {
	d := &declaration{p: p, f: f, c: c, at: i, inRoutes: inRoutes}
	for n := range cs {
		if cs[n].n == "group" {
			d.group(cs[n].args)
			return
		}
		d.modify(&cs[n], n == 0)
	}
	if d.verb != nil {
		d.declare()
	}
}

func (d *declaration) texts(args []stretch) (r []string) {
	for _, x := range args {
		r = append(r, d.f.texts(x)...)
	}
	return r
}

func (d *declaration) modify(l *call, first bool) {
	value := ""
	if len(l.args) > 0 {
		value, _ = d.f.text(l.args[0])
	}
	c := &d.c
	switch l.n {
	case "prefix":
		if d.verb == nil {
			c.prefix = joinPath(c.prefix, value)
		} else {
			c.prefix = joinPath(value, c.prefix)
		}
	case "middleware":
		d.p.middleware(d.f, c, l.args)
	case "withoutMiddleware":
		c.without = append(c.without, d.texts(l.args)...)
	case "can":
		c.mw = append(c.mw, Quote{"can:" + strings.Join(d.texts(l.args), ","), d.f.site(l.i), false})
	case "name", "as":
		if d.verb == nil {
			c.name += value
		} else {
			d.name = value
		}
	case "controller":
		c.ctrl = value
	case "namespace":
		c.enter(value)
	case "only":
		d.only = append(d.only, d.texts(l.args)...)
	case "except":
		d.except = append(d.except, d.texts(l.args)...)
	case "resource", "apiResource", "singleton", "apiSingleton", "resources", "apiResources":
		d.verb = l
	default:
		_, isVerb := verbs[l.n]
		if isVerb && !l.prop && d.verb == nil {
			d.verb = l
		} else if first && d.inRoutes && !l.prop && !noRoute[l.n] && !notReportable[l.n] && d.f.k(d.at) == 'i' {
			d.p.notice(fmt.Sprintf("Route::%s() in %s adds routes that cannot be known by reading.", l.n, d.f.site(d.at)))
		}
	}
}

func (c *routeContext) enter(namespace string) { c.ns = strings.Trim(c.ns+`\`+namespace, `\`) }

func (d *declaration) group(args []stretch) {
	if len(args) == 0 {
		return
	}
	if len(args) > 1 {
		d.groupOptions(args[0])
	}
	body := args[len(args)-1]
	isFile := false
	for _, x := range append(d.f.list(body), par{v: body}) {
		if g := d.p.file(d.f, x.v); g != nil {
			d.p.reads(g, d.c.duplicate())
			isFile = true
		}
	}
	if !isFile {
		d.p.routes(d.f, body.a, body.b, d.c, true)
	}
}

func (d *declaration) groupOptions(options stretch) {
	c := &d.c
	for _, x := range d.f.list(options) {
		value, _ := d.f.text(x.v)
		switch x.key {
		case "prefix":
			c.prefix = joinPath(c.prefix, value)
		case "middleware":
			d.p.middleware(d.f, c, []stretch{x.v})
		case "as":
			c.name += value
		case "namespace":
			c.enter(value)
		case "controller":
			c.ctrl = value
		}
	}
}

func (d *declaration) declare() {
	l, args := d.verb, d.verb.args
	switch {
	case l.n == "fallback" && len(args) > 0:
		r := d.route("GET", "{anything else}")
		d.p.action(&r, &d.c, d.f.ref(d.c, args[0]))
		d.p.seal(r, d.c)
		return
	case !d.inRoutes && len(args) < 2 || len(args) == 0:
		return
	case l.n == "resources" || l.n == "apiResources":
		for _, x := range d.f.list(args[0]) {
			d.p.resource(d.f, x.v.a, strings.TrimSuffix(l.n, "s"), x.key, d.f.ref(d.c, x.v), d.c, d.only, d.except)
		}
		return
	}
	method := verbs[l.n]
	if l.n == "match" {
		method, args = strings.ToUpper(strings.Join(d.f.texts(args[0]), "|")), args[1:]
	}
	if len(args) == 0 {
		return
	}
	address, ok := d.f.text(args[0])
	if !ok {
		d.p.notice(fmt.Sprintf("The route at %s is built at run time: it cannot be known by reading.", d.f.site(args[0].a)))
		return
	}
	target := stretch{"", args[0].b, args[0].b}
	if len(args) > 1 {
		target = args[1]
	}
	if strings.HasSuffix(l.n, "esource") || strings.HasSuffix(l.n, "ingleton") {
		if len(args) > 2 {
			d.resourceOptions(args[2])
		}
		d.p.resource(d.f, l.i, l.n, address, d.f.ref(d.c, target), d.c, d.only, d.except)
		return
	}
	r := d.route(method, address)
	if d.name != "" {
		r.Name = d.c.name + d.name
	}
	d.lead(&r, target)
	d.p.seal(r, d.c)
}

func (d *declaration) route(method, address string) Route {
	r := Route{Method: method, Path: joinPath(d.c.prefix, address), Site: d.f.site(d.verb.i)}
	r.fn = d.p.trace.entry(d.f, method+" "+r.Path, r.Site)
	return r
}

func (d *declaration) resourceOptions(options stretch) {
	for _, x := range d.f.list(options) {
		switch x.key {
		case "only":
			d.only = d.f.texts(x.v)
		case "except":
			d.except = d.f.texts(x.v)
		}
	}
}

func (d *declaration) lead(r *Route, target stretch) {
	value, _ := d.f.text(target)
	switch d.verb.n {
	case "view", "inertia":
		r.Action, r.ActionSite, r.View = "view "+value, r.Site, d.p.viewOf(value)
		return
	case "redirect", "permanentRedirect":
		r.Action, r.ActionSite = "redirects to "+value, r.Site
		return
	}
	for _, x := range d.f.list(target) {
		switch x.key {
		case "uses":
			target = x.v
		case "as":
			name, _ := d.f.text(x.v)
			r.Name = d.c.name + name
		case "middleware":
			d.p.middleware(d.f, &d.c, []stretch{x.v})
		}
	}
	if d.f.is(target.a, "function") || d.f.is(target.a, "fn") || d.f.is(target.a, "static") {
		r.Action, r.ActionSite = "function in "+path.Base(r.Site), d.f.site(target.a)
		d.p.trace.trace(r.fn, d.f, target.a, target.b, nil, nil, nil)
		return
	}
	d.p.action(r, &d.c, d.f.ref(d.c, target))
}
