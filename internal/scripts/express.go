package scripts

import (
	"regexp"
	"slices"
	"strings"
)

func (w *web) routerAt(f *source, i int) string {
	n := f.ts[i].t
	if f.k(i) != 'i' {
		return ""
	}
	if f.makesRouter(i) && f.is(f.generic(i)+1, "(") || f.is(i+1, ".") && isRouter.MatchString(f.textAt(i+2)) && f.is(i+3, "(") {
		return w.assignedTo(f, i)
	}
	for m := f.up[i]; m >= 0; m = f.up[m] {
		if f.is(m, "{") {
			if k := f.paramOf(m, n); k != "" {
				return k
			}
		}
	}
	if s, is := f.inner[n]; is && f.isRouterAt(s.a) {
		return f.path + "#" + n
	}
	t := w.p.lookup(f, n, deep)
	for f.is(i+1, ".") && t.file != nil && f.k(i+2) == 'i' {
		i += 2
		t = w.p.member(t, f.ts[i].t)
	}
	return t.router()
}

func (t target) router() string {
	if t.f != nil && t.f.isRouterAt(t.value.a) {
		return t.f.path + "#" + t.name
	}
	return ""
}

func (f *source) textAt(i int) string {
	if f.k(i) != 'i' {
		return ""
	}
	return f.ts[i].t
}

func (f *source) isRouterAt(i int) bool {
	for f.is(i, "new") || f.is(i, "await") {
		i++
	}
	if f.is(i+1, ".") {
		i += 2
	}
	return f.makesRouter(i) && f.is(f.generic(i)+1, "(")
}

func (f *source) makesRouter(i int) bool {
	return isRouter.MatchString(f.textAt(i)) || f.py && f.ownRouter(i) != nil
}

func (f *source) ownRouter(i int) *class {
	c := f.p.lookup(f, f.textAt(i), deep).cls
	if c == nil || !f.p.parentNamed(c, isRouter.MatchString) {
		return nil
	}
	return c
}

func (f *source) paramOf(body int, n string) string {
	if !likeOne.MatchString(n) {
		return ""
	}
	i := body - 1
	if f.is(i, "=>") {
		i--
	}
	for ; i > 0 && body-i < 40 && !f.is(i, ")"); i-- {
		if f.is(i, ";") || f.is(i, "}") {
			return ""
		}
	}
	if open := f.par[max(i, 0)]; f.is(open, "(") && f.is(open+1, n) && !f.is(open-1, "if") {
		return f.path + "@" + itoa(body)
	}
	return ""
}

func (w *web) assignedTo(f *source, i int) string {
	for f.is(i-1, "new") || f.is(i-1, "await") {
		i--
	}
	if f.is(i-1, "=") && f.k(i-2) == 'i' {
		if f.is(i-2, "exports") {
			return f.path + "#default"
		}
		return f.path + "#" + f.ts[i-2].t
	}
	if f.is(i-1, "=") {
		for j := i - 2; j > 0 && j > i-12; j-- {
			if f.is(j, ":") && f.k(j-1) == 'i' {
				return f.path + "#" + f.ts[j-1].t
			}
		}
	}
	if f.is(i-1, "default") {
		return f.path + "#default"
	}
	return f.path + "#:" + itoa(i)
}

func (w *web) express(f *source) {
	for i := 0; i < len(f.ts); i++ {
		if f.k(i) != 'i' || f.is(i-1, ".") || f.is(i-1, "function") {
			continue
		}
		if f.is(i+1, "(") && !isRouter.MatchString(f.ts[i].t) {
			if t := w.p.lookup(f, f.ts[i].t, deep); t.fn != nil {
				if a := f.parts(i + 1); len(a) > 0 && a[0].b == a[0].a+1 {
					if from := w.routerAt(f, a[0].a); from != "" {
						if to := w.entry(t.fn); to != "" && to != from {
							w.router(to).hung = true
							w.router(from).uses = append(w.router(from).uses, used{to: to, at: i})
						}
					}
				}
			}
			continue
		}
		k := w.routerAt(f, i)
		if k == "" || !f.is(i+1, ".") && !f.is(f.generic(i)+1, "(") {
			continue
		}
		w.links(f, i, k)
	}
}

func (w *web) routerIn(t target) string {
	k := t.router()
	if k == "" && t.fn != nil {
		k = w.entry(t.fn)
	}
	if k == "" && t.fn != nil {
		k = w.returned(t.fn)
	}
	return k
}

func (w *web) returned(m *function) string {
	for i := m.body.a + 1; i < m.body.b; i++ {
		if m.f.is(i, "return") && m.f.up[i] == m.body.a && m.f.k(i+1) == 'i' && (m.f.is(i+2, ";") || m.f.is(i+2, "}") || i+2 < len(m.f.ts) && m.f.ts[i+2].first) {
			return w.routerAt(m.f, i+1)
		}
	}
	return ""
}

func (w *web) hangs(f *source, args []span) bool {
	a := args[1]
	if from, ok := f.required(a.a); ok {
		x := w.p.file(f, from)
		return x != nil && w.routerIn(w.p.from(x, "default", deep)) != ""
	}
	return f.k(a.a) == 'i' && a.b == a.a+1 && w.routerIn(w.p.lookup(f, f.ts[a.a].t, deep)) != ""
}

func (w *web) entry(m *function) string {
	if m.params.a >= m.params.b || !m.f.is(m.body.a, "{") {
		return ""
	}
	return m.f.paramOf(m.body.a, m.f.ts[m.params.a].t)
}

func (w *web) links(f *source, i int, k string) {
	r := w.router(k)
	base := ""
	for i = f.generic(i); ; {
		if f.is(i+1, "(") {
			i = f.par[i+1]
		}
		if !f.is(i+1, ".") || f.k(i+2) != 'i' {
			return
		}
		at := i + 2
		n := f.ts[at].t
		i = f.generic(at)
		if !f.is(i+1, "(") {
			continue
		}
		args := f.parts(i + 1)
		if len(args) == 0 {
			continue
		}
		first, isText := w.p.constant(f, args[0], deep)
		switch {
		case n == "route" && len(args) == 1 && isText:
			base = first
		case n == "route" && len(args) == 1 && f.is(args[0].a, "{"):
			w.whole(f, r, args[0].a, at)
		case n == "basePath" && isText:
			r.prefix = joined(r.prefix, first)
		case n == "use" || n == "register" || n == "route" || n == "all" && len(args) > 1 && first == "*":
			w.uses(f, r, k, at, first, isText, args)
		case isText && strings.HasPrefix(first, "/") && len(args) == 2 && !inOrder.MatchString(n) && w.hangs(f, args):
			w.uses(f, r, k, at, first, true, args)
		case inOrder.MatchString(n) && (base != "" || isText && len(args) > 1) && !f.onlyAsks(at, i+1, args):
			d := declared{method: strings.ToUpper(n), path: first, site: f.site(at), at: at}
			if as := map[string]string{"all": "ANY", "del": "DELETE"}[n]; as != "" {
				d.method = as
			}
			if base != "" && !isText {
				d.path = base
			} else {
				args = args[1:]
			}
			d.h = w.handler(f, args[len(args)-1])
			for _, a := range args[:len(args)-1] {
				d.notes = append(d.notes, f.namesOf(a)...)
			}
			r.own = append(r.own, d)
		}
	}
}

var givenBack = regexp.MustCompile(`(?i)^(err|error|data|response|result|results|payload)$`)

func (f *source) onlyAsks(at, open int, args []span) bool {
	from, end, last := at, f.par[open], args[len(args)-1]
	for from > 1 && f.is(from-1, ".") {
		from -= 2
	}
	if f.is(from-1, "await") || f.is(end+1, ".") && (f.is(end+2, "then") || f.is(end+2, "catch") || f.is(end+2, "finally")) {
		return true
	}
	if f.is(last.a, "async") {
		last.a++
	}
	if f.is(last.a, "function") {
		last.a++
	}
	if f.k(last.a) == 'i' && f.is(last.a+1, "=>") {
		return givenBack.MatchString(f.ts[last.a].t)
	}
	return f.is(last.a, "(") && f.k(last.a+1) == 'i' && givenBack.MatchString(f.ts[last.a+1].t) && !f.is(last.a+2, ",")
}

func (w *web) uses(f *source, r *router, k string, at int, first string, isText bool, args []span) {
	u := used{prefix: first, at: at}
	if isText {
		args = args[1:]
	} else if several := f.texts(args[0]); len(several) > 0 && len(args) > 1 {
		for _, one := range several {
			w.uses(f, r, k, at, one, true, args)
		}
		return
	}
	for _, a := range args {
		if f.is(a.a, "{") {
			for i := a.a; i < a.b; i++ {
				if f.is(i, "prefix") && f.is(i+1, ":") {
					u.prefix, _ = w.p.constant(f, span{i + 2, f.ends(i + 2)}, deep)
				}
			}
			continue
		}
		to := ""
		if from, ok := f.required(a.a); ok {
			if x := w.p.file(f, from); x != nil {
				t := w.p.from(x, "default", deep)
				to = w.routerIn(t)
			}
		} else if f.k(a.a) == 'i' {
			if to = w.routerAt(f, a.a); to == "" || to == k {
				to = ""
				t := w.p.lookup(f, f.ts[a.a].t, deep)
				for i := a.a + 1; i+1 < a.b && f.is(i, "."); i += 2 {
					t = w.p.member(t, f.ts[i+1].t)
				}
				if a.b == a.a+1 {
					to = w.routerIn(t)
				} else if to = t.router(); to == "" && t.fn != nil {
					to = w.returned(t.fn)
				}
			}
		}
		if to == "" {
			u.notes = append(u.notes, f.namesOf(a)...)
			if f.has(a, "=>") && !f.has(a, "method") {
				if n, is := w.inside(handler{f: f, code: a}, ""); is {
					u.checked = append(u.checked, n)
				}
			}
			continue
		}
		u.to = to
		w.router(to).hung = true
	}
	r.uses = append(r.uses, u)
}

func (w *web) whole(f *source, r *router, open, at int) {
	d := declared{method: "ANY", site: f.site(at), at: at, h: handler{f: f}}
	for _, p := range f.parts(open) {
		v := span{p.a + 2, p.b}
		switch f.ts[p.a].t {
		case "method":
			if s, ok := f.text(v); ok {
				d.method = strings.ToUpper(s)
			}
		case "url", "path":
			d.path, _ = w.p.constant(f, v, deep)
		case "handler":
			if v.a >= v.b {
				v = p
			}
			d.h = w.handler(f, v)
		case "preHandler", "onRequest", "preValidation", "beforeHandler":
			d.notes = append(d.notes, f.namesOf(v)...)
		}
	}
	r.own = append(r.own, d)
}

func (f *source) namesOf(s span) (r []Note) {
	if f.has(s, "=>") || f.is(s.a, "function") || f.is(s.a, "async") {
		return nil
	}
	if f.is(s.a, "[") || f.is(s.a, "(") && f.py {
		for _, p := range f.parts(s.a) {
			r = append(r, f.namesOf(p)...)
		}
		return r
	}
	if f.is(s.a, "{") {
		for _, p := range f.parts(s.a) {
			if n := f.ts[p.a].t; strings.HasPrefix(n, "pre") || n == "onRequest" {
				r = append(r, f.namesOf(span{p.a + 2, p.b})...)
			}
		}
		return r
	}
	if f.k(s.a) != 'i' {
		return nil
	}
	if a, b, is := f.either(s); is {
		x, y := f.namesOf(a), f.namesOf(b)
		if len(x) == 1 && len(y) == 1 {
			x[0].Text += " or " + y[0].Text
		}
		return x
	}
	n, i := f.ts[s.a].t, s.a
	t := f.p.lookup(f, n, deep)
	for f.is(i+1, ".") && f.k(i+2) == 'i' && i+2 < s.b {
		i += 2
		n += "." + f.ts[i].t
		t = f.p.member(t, f.ts[i].t)
	}
	if t.f != nil && t.f.is(t.value.a+1, "(") && slices.ContainsFunc(t.f.parts(t.value.a+1), func(x span) bool { return t.f.is(x.a, "false") }) {
		n += " (optional)"
	}
	if f.is(i+1, "(") {
		if a := f.parts(i + 1); len(a) > 0 {
			if f.k(a[0].a) == 'i' && !isCheck.MatchString(n) {
				if inside := f.namesOf(a[0]); len(inside) > 0 {
					return inside
				}
			}
			if t, ok := f.text(a[0]); ok && len(t) < 40 {
				n += "(" + t + ")"
			}
		}
	}
	return []Note{{n, f.site(s.a), false}}
}

func (f *source) either(s span) (a, b span, is bool) {
	yes := 0
	for i := s.a; i < s.b; i++ {
		switch {
		case f.is(i, "(") || f.is(i, "[") || f.is(i, "{"):
			i = f.par[i]
		case f.is(i, "?") && yes == 0:
			yes = i + 1
		case f.is(i, ":") && yes > 0:
			return span{yes, i}, span{i + 1, s.b}, true
		}
	}
	return a, b, false
}

func (w *web) handler(f *source, s span) handler {
	if f.is(s.a, "[") {
		if p := f.parts(s.a); len(p) > 0 {
			return w.handler(f, p[len(p)-1])
		}
	}
	if f.k(s.a) == 'i' && !f.has(s, "=>") {
		t, i := w.p.lookup(f, f.ts[s.a].t, deep), s.a
		for f.is(i+1, ".") && f.k(i+2) == 'i' && i+2 < s.b && !f.is(i+2, "bind") {
			i += 2
			t = w.p.member(t, f.ts[i].t)
		}
		if t.fn != nil && (i+1 >= s.b || f.is(i+1, ".")) {
			return handler{fn: t.fn, k: t.fn.cls, f: f}
		}
	}
	return handler{f: f, code: s}
}

func (f *source) texts(s span) (r []string) {
	if !f.is(s.a, "[") {
		return nil
	}
	for _, p := range f.parts(s.a) {
		t, ok := f.text(p)
		if !ok {
			return nil
		}
		r = append(r, t)
	}
	return r
}
