package scripts

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const useServer = "use server"

var onServer = regexp.MustCompile(`(?:^|/)(page|layout|route|template)\.(?:ts|js|tsx|jsx)$`)

func (w *web) actions(f *source) {
	if f.py || len(f.ts) == 0 {
		return
	}
	if f.k(0) == 's' && f.ts[0].t == useServer {
		for _, n := range f.given() {
			if unicode.IsUpper(rune(n[0])) && strings.HasSuffix(f.path, "x") {
				continue
			}
			if t := w.p.from(f, n, deep); t.fn != nil && !w.onlyInside(t.fn, n) {
				w.action(f, n, t)
			}
		}
		return
	}
	for i := 2; i < len(f.ts); i++ {
		if f.k(i) == 's' && f.ts[i].t == useServer && f.is(i-1, "{") {
			if m := f.around(i - 1); m != nil {
				w.action(f, m.name, target{fn: m})
			}
		}
	}
}

func (f *source) given() []string {
	names := map[string]bool{}
	for n := range f.exports {
		names[n] = true
	}
	for i := range f.ts {
		if !f.is(i, "export") || f.up[i] >= 0 {
			continue
		}
		for i++; f.is(i, "async") || f.is(i, "function") || f.is(i, "const") || f.is(i, "default"); i++ {
		}
		if f.k(i) == 'i' {
			names[f.ts[i].t] = true
		}
	}
	return sorted(names)
}

func (f *source) around(i int) *function {
	end := i - 1
	if f.is(end, "=>") {
		end--
	}
	if !f.is(end, ")") {
		return nil
	}
	open := f.par[end]
	name := open - 1
	if f.is(i-1, "=>") {
		if f.is(name, "async") {
			name--
		}
		name--
	}
	if f.k(name) != 'i' || f.is(name, "function") {
		return nil
	}
	return &function{f: f, name: f.ts[name].t, params: span{open + 1, end}, body: span{i + 1, f.par[i]}, l: int(f.ts[name].l)}
}

func (w *web) action(f *source, name string, t target) {
	if t.fn == nil {
		return
	}
	d := declared{method: "ACTION", h: handler{fn: t.fn, f: t.fn.f}, site: t.fn.f.path + ":" + itoa(t.fn.l)}
	if slices.ContainsFunc(w.routes, func(r Route) bool { return r.Method == d.method && r.Path == name }) {
		name = noExt(f.path) + "." + name
	}
	w.answers(d, name, nil)
}

func (w *web) onlyInside(fn *function, name string) bool {
	used := false
	for _, g := range w.p.files {
		for local, from := range g.imports {
			if from.name != name || g == fn.f || w.p.lookup(g, local, deep).fn != fn {
				continue
			}
			inside := onServer.MatchString(g.path) && !(g.k(0) == 's' && g.ts[0].t == "use client") || g.k(0) == 's' && g.ts[0].t == useServer
			for i := range g.ts {
				if !g.is(i, local) || g.is(i-1, "import") || g.up[i] > 0 && g.is(g.up[i]-1, "import") {
					continue
				}
				if used = true; !inside || !g.is(i+1, "(") {
					return false
				}
			}
		}
	}
	return used
}
