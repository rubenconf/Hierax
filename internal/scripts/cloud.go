package scripts

import (
	"path"
	"regexp"
	"strings"
)

var (
	convexFile = regexp.MustCompile(`(?:^|/)convex/[^_].*\.(?:ts|js)$`)
	convexKind = map[string]string{"query": "QUERY", "mutation": "MUTATION", "action": "ACTION"}
)

func (w *web) cloud(f *source) {
	if convexFile.MatchString(f.path) {
		for _, n := range sorted(f.vars) {
			v := f.vars[n]
			if method := convexKind[f.ts[v.a].t]; method != "" && f.is(v.a+1, "(") {
				w.answers(declared{method: method, site: f.site(v.a), h: w.handler(f, f.handlerIn(v.a+1))}, noExt(path.Base(f.path))+"."+n, nil)
			}
		}
		return
	}
	if !w.p.brings(f, "firebase-functions") {
		return
	}
	for i := range f.ts {
		if !f.is(i, "onCall") && !f.is(i, "onRequest") || !f.is(i+1, "(") {
			continue
		}
		args, name := f.parts(i+1), f.givenTo(i)
		if len(args) == 0 || name == "" {
			continue
		}
		d := declared{method: "ACTION", site: f.site(i), h: w.handler(f, args[len(args)-1])}
		if f.is(i, "onRequest") {
			d.method, name = "ANY", "/"+name
		}
		w.answers(d, name, nil)
	}
}

func (p *project) brings(f *source, library string) bool {
	for _, x := range f.imports {
		if x.from == library || strings.HasPrefix(x.from, library+"/") {
			return true
		}
	}
	return false
}

func (f *source) handlerIn(i int) span {
	whole := span{i + 1, f.par[i]}
	if !f.is(i+1, "{") {
		return whole
	}
	for _, p := range f.parts(i + 1) {
		if f.is(p.a, "handler") || f.is(p.a+1, "handler") {
			if f.is(p.a+1, ":") {
				return span{p.a + 2, p.b}
			}
			return p
		}
	}
	return whole
}

func (f *source) givenTo(i int) string {
	for j := i - 1; j > 0 && !f.is(j, ";") && !f.is(j, "}"); j-- {
		if f.is(j, "=") && f.k(j-1) == 'i' {
			return f.ts[j-1].t
		}
		if f.is(j, ")") {
			j = f.par[j]
		}
	}
	return ""
}
