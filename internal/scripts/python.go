package scripts

import (
	"regexp"
	"strings"
)

func (w *web) python(f *source) {
	for _, n := range append(sorted(f.vars), sorted(f.inner)...) {
		s, is := f.vars[n]
		if !is {
			s = f.inner[n]
		}
		if !f.isRouterAt(s.a) {
			continue
		}
		open := s.a
		for !f.is(open, "(") {
			open++
		}
		r := w.router(f.path + "#" + n)
		r.prefix, r.notes = w.options(f, open)
		if c := f.ownRouter(open - 1); c != nil {
			r.notes = append(r.notes, w.ofRouter(c)...)
		}
	}
	for i := range f.ts {
		if f.k(i) != 'i' || f.is(i-1, ".") || f.is(i-1, "@") || !f.ts[i].first && f.up[i] < 0 {
			continue
		}
		if !f.is(i+1, ".") || !f.is(i+3, "(") {
			continue
		}
		switch n := f.ts[i+2].t; n {
		case "add_middleware", "before_request":
			if k, a := w.routerAt(f, i), f.parts(i+3); k != "" && len(a) > 0 {
				w.router(k).notes = append(w.router(k).notes, f.namesOf(a[0])...)
			}
		case "include_router", "register_blueprint", "mount":
			from, a := w.routerAt(f, i), f.parts(i+3)
			if from == "" || len(a) == 0 {
				continue
			}
			u := used{at: i}
			u.prefix, u.notes = w.options(f, i+3)
			if s, ok := w.p.constant(f, a[0], deep); ok && n == "mount" && len(a) > 1 {
				u.prefix, a = s, a[1:]
			}
			if u.to = w.routerAt(f, a[0].a); u.to != "" && u.to != from {
				w.router(u.to).hung = true
				w.router(from).uses = append(w.router(from).uses, u)
			}
		case "add_url_rule":
			from, a := w.routerAt(f, i), f.parts(i+3)
			if from == "" || len(a) == 0 {
				continue
			}
			d := declared{method: "GET", site: f.site(i), at: i, h: handler{f: f}}
			d.path, _ = w.p.constant(f, a[0], deep)
			for _, x := range a {
				if f.is(x.a, "view_func") {
					d.h = w.handler(f, span{x.a + 2, x.b})
				}
			}
			d.method = f.methods(i+3, d.method)
			w.router(from).own = append(w.router(from).own, d)
		}
	}
	for _, n := range sorted(f.funcs) {
		w.decorated(f, f.funcs[n], nil)
	}
	for _, n := range sorted(f.classes) {
		for _, m := range sorted(f.classes[n].methods) {
			w.decorated(f, f.classes[n].methods[m], f.classes[n])
		}
	}
}

func (w *web) ofRouter(c *class) (notes []Note) {
	for i := c.body.a; i < c.body.b; i++ {
		if c.f.is(i, "__init__") && c.f.is(i-1, ".") && c.f.is(i+1, "(") {
			_, n := w.options(c.f, i+1)
			notes = append(notes, n...)
		}
	}
	return notes
}

func (w *web) options(f *source, open int) (prefix string, notes []Note) {
	for _, a := range f.parts(open) {
		if !f.is(a.a+1, "=") {
			continue
		}
		switch v := (span{a.a + 2, a.b}); f.ts[a.a].t {
		case "prefix", "url_prefix":
			prefix, _ = w.p.constant(f, v, deep)
		case "dependencies":
			for _, d := range w.p.depends(f, v, deep) {
				notes = append(notes, w.asked(d))
			}
		}
	}
	return prefix, notes
}

func (f *source) methods(open int, or string) string {
	for _, a := range f.parts(open) {
		if f.is(a.a, "methods") {
			var r []string
			for i := a.a; i < a.b; i++ {
				if f.k(i) == 's' {
					r = append(r, strings.ToUpper(f.ts[i].t))
				}
			}
			return strings.Join(r, "|")
		}
	}
	return or
}

func (w *web) decorated(f *source, m *function, c *class) {
	var notes []Note
	var found []declared
	var in []string
	for _, d := range m.decos {
		if f.is(d+2, "before_request") {
			if k := w.routerAt(f, d); k != "" {
				w.router(k).notes = append(w.router(k).notes, Note{m.name, f.site(d), false})
			}
			continue
		}
		if !f.is(d+1, ".") || f.k(d+2) != 'i' {
			notes = append(notes, f.namesOf(span{d, m.params.a})...)
			continue
		}
		last := d + 2
		for f.is(last+1, ".") && f.k(last+2) == 'i' {
			last += 2
		}
		k, verb := w.routerAt(f, d), f.ts[last].t
		if !f.is(last+1, "(") || !inOrder.MatchString(verb) && verb != "route" && verb != "api_route" && verb != "websocket" || k == "" {
			notes = append(notes, f.namesOf(span{d, m.params.a})...)
			continue
		}
		a := f.parts(last + 1)
		if len(a) == 0 {
			continue
		}
		if f.is(a[0].a, "path") || f.is(a[0].a, "rule") {
			a[0].a += 2
		}
		r := declared{method: strings.ToUpper(verb), site: f.site(d), at: d, h: handler{fn: m, k: c, f: f}}
		if verb == "route" || verb == "api_route" {
			r.method = f.methods(last+1, "GET")
		} else if verb == "websocket" {
			r.method = "WS"
		}
		r.path, _ = w.p.constant(f, a[0], deep)
		r.slash = strings.HasSuffix(r.path, "/")
		_, r.notes = w.options(f, last+1)
		found, in = append(found, r), append(in, k)
	}
	for i, r := range found {
		r.notes = append(r.notes, notes...)
		w.router(in[i]).own = append(w.router(in[i]).own, r)
	}
}

var (
	inDjango = regexp.MustCompile(`<(?:\w+:)?(\w+)>`)
	inRegexp = regexp.MustCompile(`\(\?P<(\w+)>[^)]*\)`)
	restful  = map[string][][3]string{
		"list": {{"list", "GET", ""}}, "create": {{"create", "POST", ""}}, "retrieve": {{"retrieve", "GET", "{pk}/"}},
		"update": {{"update", "PUT", "{pk}/"}, {"partial_update", "PATCH", "{pk}/"}}, "destroy": {{"destroy", "DELETE", "{pk}/"}},
	}
	generics = map[string]string{
		"ListAPIView": "list", "CreateAPIView": "create", "RetrieveAPIView": "retrieve", "UpdateAPIView": "update", "DestroyAPIView": "destroy",
		"ListCreateAPIView": "list create", "RetrieveUpdateAPIView": "retrieve update", "RetrieveDestroyAPIView": "retrieve destroy",
		"RetrieveUpdateDestroyAPIView": "retrieve update destroy",
	}
	readOnly = regexp.MustCompile(`^(ListView|DetailView|TemplateView|RedirectView|ArchiveIndexView)$`)
	byParent = map[string]string{
		"ModelViewSet": "list create retrieve update destroy", "ReadOnlyModelViewSet": "list retrieve",
		"ListModelMixin": "list", "CreateModelMixin": "create", "RetrieveModelMixin": "retrieve", "UpdateModelMixin": "update", "DestroyModelMixin": "destroy",
	}
)

func (w *web) django(f *source) {
	if s, is := f.vars["urlpatterns"]; is {
		w.patterns(f, f.path+"#urlpatterns", s)
	}
	for _, n := range sorted(f.vars) {
		s := f.vars[n]
		if k := f.textAt(s.a); !strings.HasSuffix(k, "Router") || isRouter.MatchString(k) || !f.is(s.a+1, "(") {
			continue
		}
		r := w.router(f.path + "#" + n)
		r.hung = true
		for i := range f.ts {
			if !f.is(i, n) || !f.is(i+2, "register") || !f.is(i+3, "(") {
				continue
			}
			if a := f.parts(i + 3); len(a) > 1 {
				base, _ := w.p.constant(f, a[0], deep)
				if t := w.seen(f, a[1].a); t.cls != nil {
					w.viewSet(r, f.site(i), strings.Trim(base, "^$/")+"/", t.cls)
				}
			}
		}
	}
}

func (w *web) seen(f *source, i int) target {
	t := w.p.lookup(f, f.ts[i].t, deep)
	for f.is(i+1, ".") && f.k(i+2) == 'i' && !f.is(i+2, "as_view") {
		i += 2
		t = w.p.member(t, f.ts[i].t)
	}
	return t
}

func (w *web) patterns(f *source, k string, s span) {
	r := w.router(k)
	for i := s.a; i < s.b; i++ {
		if !f.is(i, "path") && !f.is(i, "re_path") && !f.is(i, "url") || !f.is(i+1, "(") || f.is(i-1, ".") {
			continue
		}
		a := f.parts(i + 1)
		if len(a) < 2 {
			continue
		}
		address, _ := w.p.constant(f, a[0], deep)
		if f.is(i, "path") {
			address = inDjango.ReplaceAllString(address, "{$1}")
		} else {
			address = strings.TrimSuffix(strings.Trim(inRegexp.ReplaceAllString(address, "{$1}"), "^$"), "?")
		}
		v := a[1].a
		var notes []Note
		for f.is(v+1, "(") && !f.is(v, "include") {
			notes = append(notes, Note{f.ts[v].t, f.site(v), false})
			v += 2
		}
		if f.is(v, "include") && f.is(v+1, "(") {
			to := ""
			if inside, ok := f.text(append(f.parts(v+1), span{})[0]); ok {
				if x := w.p.file(f, inside); x != nil {
					to = x.path + "#urlpatterns"
				}
			} else if t := w.p.lookup(f, f.ts[v+2].t, deep); t.f != nil {
				to = t.f.path + "#" + t.name
			}
			if to != "" && to != k {
				w.router(to).hung = true
				r.uses = append(r.uses, used{prefix: address, to: to, at: i})
			}
			i = f.par[i+1]
			continue
		}
		t := w.seen(f, v)
		switch {
		case t.fn != nil:
			r.own = append(r.own, declared{method: t.fn.answersTo(), path: "/" + address, site: f.site(i), at: i, h: handler{fn: t.fn, f: f}, notes: append(notes, t.fn.allNotes()...)})
		case t.cls != nil:
			w.classView(r, f.site(i), "/"+address, t.cls, notes)
		}
		i = f.par[i+1]
	}
}

func (m *function) answersTo() string {
	for _, d := range m.decos {
		switch n := m.f.ts[d].t; {
		case n == "api_view" || n == "require_http_methods":
			var r []string
			for i := d; i < m.f.par[d+1]; i++ {
				if m.f.k(i) == 's' {
					r = append(r, m.f.ts[i].t)
				}
			}
			return strings.Join(r, "|")
		case n == "require_POST" || n == "require_GET":
			return n[8:]
		}
	}
	return "ANY"
}

func (m *function) allNotes() (r []Note) {
	for _, d := range m.decos {
		if m.f.is(d, "permission_classes") && m.f.is(d+1, "(") {
			r = append(r, m.f.namesOf(span{d + 2, m.f.par[d+1]})...)
		} else if !m.f.is(d, "api_view") {
			r = append(r, m.f.namesOf(span{d, m.params.a})...)
		}
	}
	return r
}

func (w *web) allowed(c *class) (r []Note) {
	for _, x := range w.p.lineage(c) {
		for _, s := range x.parents {
			if n := x.f.ts[s.b-1]; strings.HasSuffix(n.t, "RequiredMixin") || n.t == "UserPassesTestMixin" {
				r = append(r, Note{n.t, x.f.path + ":" + itoa(int(n.l)), false})
			}
		}
		if s, is := x.attrs["permission_classes"]; is {
			return append(r, x.f.namesOf(s)...)
		}
	}
	if len(r) > 0 || !w.p.parentNamed(c, func(s string) bool { return strings.HasSuffix(s, "APIView") || strings.HasSuffix(s, "ViewSet") }) {
		return r
	}
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		for i := range f.ts {
			if f.py && f.k(i) == 's' && f.ts[i].t == "DEFAULT_PERMISSION_CLASSES" && f.is(i+1, ":") {
				for j := i + 3; j < f.par[i+2]; j++ {
					if f.k(j) == 's' {
						r = append(r, Note{f.ts[j].t[strings.LastIndex(f.ts[j].t, ".")+1:], f.site(j), false})
					}
				}
			}
		}
	}
	return r
}

func (w *web) classView(r *router, site, address string, c *class, notes []Note) {
	notes = append(notes, w.allowed(c)...)
	any := false
	for _, v := range []string{"get", "post", "put", "patch", "delete"} {
		if m := w.p.method(c, v); m != nil {
			any = true
			r.own = append(r.own, declared{method: strings.ToUpper(v), path: address, site: site, h: handler{fn: m, k: c, f: m.f}, notes: notes})
		}
	}
	for n, s := range generics {
		if any || !w.p.parentNamed(c, func(p string) bool { return p == n }) {
			continue
		}
		any = true
		for _, one := range strings.Fields(s) {
			for _, a := range restful[one] {
				r.own = append(r.own, w.generic(declared{method: a[1], path: address, site: site, notes: notes}, c, a[0]))
			}
		}
	}
	if !any && w.p.parentNamed(c, readOnly.MatchString) {
		any = true
		r.own = append(r.own, w.generic(declared{method: "GET", path: address, site: site, notes: notes}, c, "get"))
	}
	if !any {
		r.own = append(r.own, declared{method: "ANY", path: address, site: site, h: handler{f: c.f, code: c.body}, notes: notes})
	}
}

func (w *web) generic(d declared, c *class, name string) declared {
	d.h = handler{fn: w.p.method(c, name), k: c, f: c.f}
	if s, is := c.attrs["queryset"]; d.h.fn == nil && is {
		d.h.code = s
		if t := w.p.worth(c.f, s.a, nil, deep); t.cls != nil && w.p.is[t.cls] != "" {
			d.does, d.on = map[string]string{"create": "create", "update": "update", "partial_update": "update", "destroy": "delete"}[name], t.cls
		}
	} else if d.h.fn == nil {
		if s, is := c.attrs["model"]; is {
			if t := w.p.lookup(c.f, c.f.textAt(s.a), deep); t.cls != nil && w.p.is[t.cls] != "" {
				d.does, d.on = "all", t.cls
			}
		}
	}
	return d
}

func (w *web) viewSet(r *router, site, base string, c *class) {
	notes, does := w.allowed(c), ""
	for n, s := range byParent {
		if w.p.parentNamed(c, func(p string) bool { return p == n }) {
			does += " " + s
		}
	}
	for _, n := range []string{"list", "create", "retrieve", "update", "destroy"} {
		for _, a := range restful[n] {
			if w.p.method(c, a[0]) != nil || strings.Contains(does, n) {
				r.own = append(r.own, w.generic(declared{method: a[1], path: "/" + base + a[2], site: site, notes: notes}, c, a[0]))
			}
		}
	}
	for _, n := range sorted(c.methods) {
		m := c.methods[n]
		for _, i := range m.decos {
			if !c.f.is(i, "action") || !c.f.is(i+1, "(") {
				continue
			}
			address := base
			for _, a := range c.f.parts(i + 1) {
				if c.f.is(a.a, "detail") && c.f.is(a.a+2, "True") {
					address += "{pk}/"
				}
			}
			r.own = append(r.own, declared{method: c.f.methods(i+1, "GET"), path: "/" + address + n + "/", site: c.f.site(i), h: handler{fn: m, k: c, f: c.f}, notes: notes})
		}
	}
}
