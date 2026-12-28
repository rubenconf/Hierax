package scripts

import "strings"

func (w *web) bun(f *source) {
	for i := range f.ts {
		if !f.is(i, "serve") || !f.is(i-2, "Bun") || !f.is(i+1, "(") || !f.is(i+2, "{") {
			continue
		}
		for _, option := range f.parts(i + 2) {
			if !f.is(option.a, "routes") {
				continue
			}
			value := span{option.a + 2, option.b}
			if option.b == option.a+1 {
				value = option
			}
			if g, open := w.object(f, value); g != nil {
				w.bunRoutes(g, open, w.router(f.path+"#bun"))
			}
		}
	}
}

func (w *web) bunRoutes(f *source, open int, r *router) {
	for _, p := range f.parts(open) {
		if f.k(p.a) != 's' || !f.is(p.a+1, ":") {
			continue
		}
		answer := span{p.a + 2, p.b}
		add := func(method string, h handler) {
			r.own = append(r.own, declared{method: method, path: f.ts[p.a].t, site: f.site(p.a), h: h, at: p.a})
		}
		if !f.is(answer.a, "{") {
			add("ANY", w.handler(f, answer))
			continue
		}
		for _, m := range f.parts(answer.a) {
			if method := strings.ToUpper(f.textAt(m.a)); aMethod.MatchString(method) {
				if f.is(m.a+1, ":") {
					m.a += 2
				}
				add(method, w.handler(f, m))
			}
		}
	}
}

func (w *web) object(f *source, s span) (*source, int) {
	if f.is(s.a, "{") {
		return f, s.a
	}
	if f.k(s.a) != 'i' {
		return nil, 0
	}
	switch t := w.p.lookup(f, f.ts[s.a].t, deep); {
	case t.cls != nil && t.cls.object:
		return t.cls.f, t.cls.body.a
	case t.f != nil && t.f.is(t.value.a, "{"):
		return t.f, t.value.a
	}
	return nil, 0
}
