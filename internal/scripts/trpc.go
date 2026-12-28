package scripts

import (
	"regexp"
	"slices"
	"strings"
)

var (
	aProcedure  = regexp.MustCompile(`(?i)procedure$`)
	makesRouter = regexp.MustCompile(`(?i)^(router|createTRPCRouter|create\w*Router|mergeRouters)$`)
	trpcAddress = regexp.MustCompile(`^(.*/)\{\w*trpc\w*\}$`)
)

type procedure struct {
	f          *source
	key, start int
	in         int
}

func (w *web) trpc() {
	var all []procedure
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		for i := 1; !f.py && i+2 < len(f.ts); i++ {
			if f.k(i) == 'i' && f.is(i+1, ":") && f.up[i] >= 0 && f.is(f.up[i], "{") && f.k(i+2) == 'i' && aProcedure.MatchString(f.ts[f.lastOf(i+2)].t) {
				all = append(all, procedure{f, i, i + 2, f.up[i]})
			}
		}
	}
	if len(all) == 0 {
		return
	}
	base := "/trpc/"
	w.routes = slices.DeleteFunc(w.routes, func(r Route) bool {
		m := trpcAddress.FindStringSubmatch(r.Path)
		if m != nil {
			base = m[1]
		}
		return m != nil
	})
	hung := w.routersInside()
	for _, x := range all {
		w.procedure(x, base+w.pathOf(x.f, x.in, hung, deep)+x.f.ts[x.key].t)
	}
}

func (f *source) lastOf(i int) int {
	for f.is(i+1, ".") && f.k(i+2) == 'i' && !f.is(i+3, "(") {
		i += 2
	}
	return i
}

func (w *web) procedure(x procedure, address string) {
	f := x.f
	from := span{x.start, f.lastOf(x.start) + 1}
	d := declared{site: f.site(x.key), notes: f.namesOf(from)}
	if why := w.asksIn(f, from, 4); why != "" {
		d.checked = append(d.checked, Note{f.ts[from.b-1].t, f.site(x.key), false})
	}
	for i := from.b; f.is(i, ".") && f.k(i+1) == 'i' && f.is(i+2, "("); i = f.par[i+2] + 1 {
		args := f.parts(i + 2)
		if len(args) == 0 {
			continue
		}
		switch f.ts[i+1].t {
		case "use":
			if w.asksIn(f, args[0], 4) != "" {
				d.checked = append(d.checked, Note{"use() in the procedure", f.site(i), false})
			}
		case "query", "subscription":
			d.method, d.h = "GET", w.handler(f, args[0])
		case "mutation":
			d.method, d.h = "POST", w.handler(f, args[0])
		}
	}
	if d.method != "" {
		w.answers(d, address, d.notes)
	}
}

func (w *web) asksIn(f *source, s span, left int) string {
	if left == 0 {
		return ""
	}
	for i := s.a; i < s.b; i++ {
		if f.saysNo(i) {
			return f.ts[i].t
		}
		if f.k(i) != 'i' || f.is(i-1, ".") {
			continue
		}
		switch t := w.p.lookup(f, f.ts[i].t, deep); {
		case t.fn != nil && t.fn.body != s && w.refuses(t.fn, 3):
			return t.fn.name
		case t.f != nil && t.cls == nil && (t.f != f || t.value.a > i || t.value.b <= i):
			if why := w.asksIn(t.f, t.value, left-1); why != "" {
				return why
			}
		}
	}
	return ""
}

func (w *web) routersInside() map[string]procedure {
	r := map[string]procedure{}
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		for i := 1; !f.py && i < len(f.ts); i++ {
			if !f.is(i, "(") || !makesRouter.MatchString(f.textAt(i-1)) {
				continue
			}
			for _, a := range f.parts(i) {
				if !f.is(a.a, "{") {
					continue
				}
				for _, e := range f.parts(a.a) {
					value := e.a
					if f.is(e.a+1, ":") {
						value = e.a + 2
					}
					if t := w.p.lookup(f, f.textAt(value), deep); value+1 == e.b && t.f != nil {
						r[t.f.path+"#"+t.name] = procedure{f, e.a, value, a.a}
					}
				}
			}
		}
	}
	return r
}

func (w *web) pathOf(f *source, in int, hung map[string]procedure, left int) string {
	if left == 0 {
		return ""
	}
	for up := f.up[in]; up >= 0; up = f.up[up] {
		if f.is(up, "{") {
			for _, e := range f.parts(up) {
				if e.a < in && in < e.b && f.is(e.a+1, ":") {
					return w.pathOf(f, up, hung, left-1) + f.ts[e.a].t + "."
				}
			}
		}
	}
	for _, n := range sorted(f.vars) {
		if v := f.vars[n]; v.a <= in && in < v.b {
			if x, is := hung[f.path+"#"+n]; is {
				return w.pathOf(x.f, x.in, hung, left-1) + x.f.ts[x.key].t + "."
			}
			if name := strings.TrimSuffix(n, "Router"); name != n && name != "app" && name != "root" {
				return name + "."
			}
		}
	}
	return ""
}
