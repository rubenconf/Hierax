package scripts

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

type rule struct {
	note    Note
	folder  string
	reaches func(method, address, controller string) bool
}

var (
	lookahead = regexp.MustCompile(`\(\?!([^)]*)\)`)
	aMethod   = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)$`)
)

func everything(_, _, _ string) bool { return true }

func (w *web) rules() []rule {
	var r []rule
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		if b := noExt(path.Base(n)); !f.py && (b == "middleware" || b == "proxy") && (path.Dir(n) == "." || path.Base(path.Dir(n)) == "src" || w.p.files[path.Dir(n)+"/next.config.js"] != nil) {
			r = append(r, f.nextMiddleware()...)
		} else if !f.py && (path.Base(b) == "hooks.server" && strings.HasSuffix(path.Dir(n), "src") || strings.HasSuffix(path.Dir(n), "server/middleware")) {
			r = append(r, f.nextMiddleware()...)
		}
		for i := range f.ts {
			switch {
			case f.py && f.k(i) == 's' && strings.HasSuffix(f.ts[i].t, "LoginRequiredMiddleware") && f.up[i] >= 0:
				r = append(r, rule{Note{"LoginRequiredMiddleware", f.site(i), false}, "", everything})
			case f.is(i, "APP_GUARD") && f.is(i-1, ":"):
				for j := i; j < f.par[max(0, f.up[i])]; j++ {
					if (f.is(j, "useClass") || f.is(j, "useExisting")) && f.is(j+1, ":") {
						r = append(r, rule{Note{f.textAt(j + 2), f.site(j), false}, "", everything})
					}
				}
			case f.is(i, "useGlobalGuards") && f.is(i+1, "("):
				for _, a := range f.parts(i + 1) {
					if f.is(a.a, "new") {
						a.a++
					}
					for _, m := range f.namesOf(a) {
						r = append(r, rule{m, "", everything})
					}
				}
			case f.is(i, "forRoutes") && f.is(i-1, ".") && f.is(i+1, "("):
				r = append(r, f.forRoutes(i, w.global())...)
			}
		}
	}
	return r
}

func (f *source) forRoutes(i int, global string) (r []rule) {
	var names []Note
	var out []string
	for j := i - 2; j > 0; j -= 2 {
		if f.is(j, ")") {
			j = f.par[j] - 1
		}
		if f.is(j, "apply") {
			for _, a := range f.parts(j + 1) {
				names = append(names, f.namesOf(a)...)
			}
			break
		}
		if f.is(j, "exclude") {
			for k := j; k < f.par[j+1]; k++ {
				if f.k(k) == 's' {
					out = append(out, address(joined(global, f.ts[k].t)))
				}
			}
		}
		if !f.is(j-1, ".") {
			break
		}
	}
	var asks []func(method, path, controller string) bool
	for _, a := range f.parts(i + 1) {
		p, method, class := "", "", ""
		if s, ok := f.text(a); ok {
			p = s
		} else if f.k(a.a) == 'i' {
			class = f.ts[a.a].t
		}
		for k := a.a; k < a.b; k++ {
			if f.is(k, "path") && f.k(k+2) == 's' {
				p = f.ts[k+2].t
			}
			if aMethod.MatchString(f.textAt(k)) {
				method = f.ts[k].t
			}
		}
		asks = append(asks, func(m, at, controller string) bool {
			if class != "" {
				return class == controller
			}
			all := strings.Contains(p, "*") || strings.Contains(p, "(")
			base, _, _ := strings.Cut(strings.Split(p, "*")[0], "(")
			whole := address(joined(global, base))
			return (method == "" || m == method) && (address(at) == whole || all && strings.HasPrefix(address(at), strings.TrimSuffix(whole, "/")))
		})
	}
	for _, n := range names {
		r = append(r, rule{n, "", func(m, at, controller string) bool {
			return !slices.Contains(out, address(at)) && slices.ContainsFunc(asks, func(f func(a, b, c string) bool) bool { return f(m, at, controller) })
		}})
	}
	return r
}
