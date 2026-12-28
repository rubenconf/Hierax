package scripts

import (
	"regexp"
	"strings"
)

var (
	nextApp   = regexp.MustCompile(`(?:^|/)app/((?:.*/)?)route\.(?:ts|js|tsx|jsx)$`)
	nextPage  = regexp.MustCompile(`(?:^|/)app/((?:.*/)?)page\.(?:ts|js|tsx|jsx)$`)
	nextPages = regexp.MustCompile(`(?:^|/)pages/(api/.*)\.(?:ts|js|tsx|jsx)$`)
	inFolder  = regexp.MustCompile(`\[+(?:\.\.\.)?([^\]]+)\]+`)
	aGroup    = regexp.MustCompile(`(^|/)(\([^)]*\)|@\w+)(/|$)`)
)

var webMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

func (w *web) next(f *source) {
	r := func() *router { return w.router(f.path + "#next") }
	if m := nextApp.FindStringSubmatch(f.path); m != nil {
		for _, v := range webMethods {
			t := w.wrapped(w.p.from(f, v, deep))
			if t.fn != nil {
				r().own = append(r().own, declared{method: v, path: byFolder(m[1]), site: t.fn.f.path + ":" + itoa(t.fn.l), h: handler{fn: t.fn, f: f}})
			}
		}
	} else if m := nextPage.FindStringSubmatch(f.path); m != nil {
		if t := w.p.from(f, "default", deep); t.fn != nil {
			r().own = append(r().own, declared{method: "GET", path: byFolder(m[1]), site: f.path + ":" + itoa(t.fn.l), h: handler{fn: t.fn, f: f}, page: true})
		}
	} else if m := nextPages.FindStringSubmatch(f.path); m != nil {
		if t := w.wrapped(w.p.from(f, "default", deep)); t.fn != nil {
			each := t.fn.byMethod()
			if len(each) == 0 {
				each["ANY"] = t.fn
			}
			for _, v := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "ANY"} {
				if each[v] != nil {
					r().own = append(r().own, declared{method: v, path: byFolder(m[1]), site: f.path + ":" + itoa(t.fn.l), h: handler{fn: each[v], f: f}})
				}
			}
		}
	}
}

func (w *web) wrapped(t target) target {
	open := t.value.a + 1
	if t.fn != nil || t.f == nil || !t.f.is(open, "(") || t.f.par[open]+1 != t.value.b {
		return t
	}
	for _, x := range t.f.parts(open) {
		if x.b != x.a+1 || t.f.k(x.a) != 'i' {
			continue
		}
		if in := w.p.lookup(t.f, t.f.ts[x.a].t, deep); in.fn != nil {
			return in
		}
	}
	return t
}

func byFolder(s string) string {
	for aGroup.MatchString(s) {
		s = aGroup.ReplaceAllString(s, "$1")
	}
	return "/" + strings.Trim(strings.TrimSuffix("/"+strings.Trim(inFolder.ReplaceAllString(s, "{$1}"), "/"), "/index"), "/")
}
