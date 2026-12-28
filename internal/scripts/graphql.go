package scripts

import (
	"regexp"
	"strings"
)

var (
	graphFrom = regexp.MustCompile(`(?i)graphql|apollo|mercurius`)
	graphKind = map[string]string{"Query": "QUERY", "Mutation": "MUTATION"}
)

func (w *web) graphql() {
	is := false
	for _, f := range w.p.files {
		for _, from := range f.imports {
			is = is || graphFrom.MatchString(from.from)
		}
	}
	if !is {
		return
	}
	allowed := w.shields()
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		for i := 0; !f.py && i+2 < len(f.ts); i++ {
			method := graphKind[f.ts[i].t]
			if f.is(i, "shield") && f.is(i+1, "(") {
				i = f.par[i+1]
			} else if method != "" && f.is(i+2, "{") && (f.is(i+1, ":") || f.is(i+1, "=")) && !f.inType(i) {
				w.resolvers(f, method, i+2, allowed)
			}
		}
	}
}

func (w *web) resolvers(f *source, method string, open int, allowed map[string]Note) {
	for _, p := range f.parts(open) {
		if f.is(p.a, "async") {
			p.a++
		}
		if f.k(p.a) != 'i' {
			continue
		}
		name := f.ts[p.a].t
		d := declared{method: method, site: f.site(p.a)}
		switch v := (span{p.a + 2, p.b}); {
		case f.is(p.a+1, "("):
			d.h = handler{fn: f.functionAt(p.a, name, nil), f: f}
		case !f.is(p.a+1, ":"):
			d.h = w.handler(f, p)
		case f.k(v.a) == 'i' && f.is(v.a+1, "(") && f.par[v.a+1]+1 == v.b && !f.is(v.a, "async"):
			args := f.parts(v.a + 1)
			if len(args) == 0 {
				continue
			}
			d.notes = f.namesOf(span{v.a, v.a + 1})
			d.h = w.handler(f, args[len(args)-1])
		default:
			d.h = w.handler(f, v)
		}
		for _, k := range []string{method + " " + name, method + " *"} {
			if n, is := allowed[k]; is {
				d.notes = append(d.notes, n)
				break
			}
		}
		w.answers(d, name, d.notes)
	}
}

func (w *web) shields() map[string]Note {
	r := map[string]Note{}
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		for i := range f.ts {
			if !f.is(i, "shield") || !f.is(i+1, "(") {
				continue
			}
			for j := i + 2; j < f.par[i+1]; j++ {
				if method := graphKind[f.ts[j].t]; method != "" && f.is(j+1, ":") && f.is(j+2, "{") {
					for _, p := range f.parts(j + 2) {
						if f.is(p.a+1, ":") && !f.is(p.a+2, "allow") {
							r[method+" "+f.ts[p.a].t] = Note{strings.TrimSpace(f.said(span{p.a + 2, p.b})), f.site(p.a), false}
						}
					}
				}
			}
		}
	}
	return r
}

func (f *source) inType(i int) bool {
	for f.up[i] >= 0 {
		i = f.up[i]
	}
	for ; i >= 0; i-- {
		if f.is(i, "type") || f.is(i, "interface") {
			return true
		}
		if f.ts[i].first {
			break
		}
	}
	return false
}
