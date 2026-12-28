package scripts

var verbs = map[string]string{"Get": "GET", "Post": "POST", "Put": "PUT", "Patch": "PATCH", "Delete": "DELETE", "All": "ANY", "Head": "HEAD", "Options": "OPTIONS"}

func (w *web) nest(f *source) {
	for _, n := range sorted(f.classes) {
		c := f.classes[n]
		base, is := "", false
		for _, d := range c.decos {
			if f.is(d, "Resolver") {
				w.resolver(f, c)
			}
			if f.is(d, "Controller") {
				is = true
				base = w.address(f, d)
			}
		}
		if !is {
			continue
		}
		r := w.router(f.path + "#" + n)
		r.prefix, r.notes = joined(w.global(), base), f.guards(c.decos)
		for _, m := range sorted(c.methods) {
			g := c.methods[m]
			for _, d := range g.decos {
				if v := verbs[f.ts[d].t]; v != "" {
					r.own = append(r.own, declared{method: v, path: w.address(f, d), site: f.site(d), h: handler{fn: g, k: c, f: f}, notes: f.guards(g.decos)})
				}
			}
		}
	}
}

func (w *web) resolver(f *source, c *class) {
	for _, m := range sorted(c.methods) {
		g := c.methods[m]
		for _, d := range g.decos {
			if method := graphKind[f.ts[d].t]; method != "" {
				w.answers(declared{method: method, site: f.site(d), h: handler{fn: g, k: c, f: f}}, m, append(f.guards(c.decos), f.guards(g.decos)...))
			}
		}
	}
}

func (w *web) address(f *source, d int) string {
	if !f.is(d+1, "(") {
		return ""
	}
	for _, a := range f.parts(d + 1) {
		if s, ok := w.p.constant(f, a, deep); ok {
			return s
		}
		for i := a.a; i < a.b; i++ {
			if f.is(i, "path") && f.k(i+2) == 's' {
				return f.ts[i+2].t
			}
		}
		if f.k(a.a) == 'i' {
			return "{" + f.ts[a.b-1].t + "}"
		}
	}
	return ""
}

func (f *source) guards(decos []int) (r []Note) {
	for _, d := range decos {
		n := f.ts[d].t
		if n == "UseGuards" && f.is(d+1, "(") {
			for _, a := range f.parts(d + 1) {
				r = append(r, f.namesOf(a)...)
			}
		} else if verbs[n] == "" && (n == "Public" || n == "Auth" || n == "Authorized" || n == "Roles") {
			r = append(r, f.namesOf(span{d, len(f.ts)})...)
		}
	}
	return r
}

func (w *web) global() string {
	if k := w.routers["#prefix"]; k != nil {
		return k.prefix
	}
	w.routers["#prefix"] = &router{}
	for _, r := range sorted(w.p.files) {
		f := w.p.files[r]
		for i := range f.ts {
			if f.is(i, "setGlobalPrefix") && f.is(i+1, "(") {
				if a := f.parts(i + 1); len(a) > 0 {
					w.routers["#prefix"].prefix, _ = w.p.constant(f, a[0], deep)
				}
			}
		}
	}
	return w.routers["#prefix"].prefix
}
