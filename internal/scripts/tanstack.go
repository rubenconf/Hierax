package scripts

import (
	"slices"
	"strings"
)

func (w *web) tanstack(f *source) {
	for _, n := range sorted(f.vars) {
		if v := f.vars[n]; f.is(v.a, "createServerFn") {
			w.serverFn(f, n, v)
		}
	}
	for i := range f.ts {
		if !f.is(i, "createFileRoute") && !f.is(i, "createServerFileRoute") || !f.is(i+1, "(") || f.k(i+2) != 's' {
			continue
		}
		address := remixAddress(strings.ReplaceAll(f.ts[i+2].t, ".", "[.]"))
		for j := i + 3; j < f.ends(i); j++ {
			if !f.is(j, "{") || !f.is(j-2, "handlers") && !f.is(j-2, "methods") {
				continue
			}
			for _, p := range f.parts(j) {
				if v := f.ts[p.a].t; slices.Contains(webMethods, v) && f.is(p.a+1, ":") {
					w.answers(declared{method: v, site: f.site(p.a), h: w.handler(f, span{p.a + 2, p.b})}, address, nil)
				}
			}
		}
	}
}

func (w *web) serverFn(f *source, name string, v span) {
	d := declared{method: "ACTION", site: f.site(v.a)}
	for i := v.a; i+1 < v.b; i++ {
		if !f.is(i+1, "(") {
			continue
		}
		args := f.parts(i + 1)
		if len(args) > 0 && f.is(i, "middleware") {
			d.notes = append(d.notes, f.namesOf(args[0])...)
			if w.asksIn(f, args[0], 4) != "" {
				d.checked = append(d.checked, Note{"middleware() of the function", f.site(i), false})
			}
		} else if len(args) > 0 && f.is(i, "handler") {
			d.h = w.handler(f, args[0])
		}
		i = f.par[i+1]
	}
	if d.h.f != nil {
		w.answers(d, name, d.notes)
	}
}
