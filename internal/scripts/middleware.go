package scripts

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	toEnter = regexp.MustCompile(`(?i)^/[\w/-]*(log-?in|sign-?in|auth)`)
	inBegin = "startsWith"

	ofPublic  = regexp.MustCompile(`(?i)public|open|guest|unprotected|allow|ignore|auth_?(routes|pages|paths)`)
	ofPrivate = regexp.MustCompile(`(?i)protect|private|secure|guard|require|member|admin|dashboard`)
	aPattern  = regexp.MustCompile(`(\(\.\*\)|/?:\w+\*?|\*)+$`)
)

func (f *source) nextMiddleware() []rule {
	g, at := f.stops()
	if g == nil {
		return nil
	}
	var only []string
	for i := range f.ts {
		if f.is(i, "matcher") && f.is(i+1, ":") {
			for j := i + 2; j < f.ends(i+2); j++ {
				if f.k(j) == 's' {
					only = append(only, f.ts[j].t)
				}
			}
		}
	}
	folder := strings.TrimSuffix(path.Dir(f.path), "server/middleware")
	if folder = strings.TrimSuffix(strings.TrimSuffix(folder, "src"), "/"); folder == "." {
		folder = ""
	}
	in, out := g.begins()
	if noExt(path.Base(f.path)) != "middleware" && noExt(path.Base(f.path)) != "proxy" && len(in)+len(out) == 0 {
		return nil
	}
	under := func(at string) func(string) bool {
		return func(p string) bool { return at == p || strings.HasPrefix(at, strings.TrimSuffix(p, "/")+"/") }
	}
	named := func(at string) func(string) bool {
		return func(p string) bool { return at == p || p != "/" && under(at)(p) }
	}
	return []rule{{Note{path.Base(f.path) + " (" + g.ts[at].t + ")", g.site(at), true}, folder, func(_, at, _ string) bool {
		if len(in) > 0 && !slices.ContainsFunc(in, named(at)) || slices.ContainsFunc(out, named(at)) {
			return false
		}
		return len(only) == 0 || slices.ContainsFunc(only, func(m string) bool {
			if no := lookahead.FindStringSubmatch(m); no != nil {
				return !slices.ContainsFunc(strings.Split(no[1], "|"), func(s string) bool {
					return s != "" && strings.HasPrefix(strings.TrimPrefix(at, "/"), strings.TrimSuffix(s, "/"))
				})
			}
			return under(at)(strings.Split(strings.Split(m, ":")[0], "(")[0])
		})
	}}}
}

func (f *source) stops() (*source, int) {
	own := []*source{f}
	for i, t := range f.ts {
		from, brought := f.imports[t.t]
		if t.k != 'i' || !brought {
			continue
		}
		if x := f.p.file(f, from.from); x != nil {
			if !slices.Contains(own, x) {
				own = append(own, x)
			}
		} else if isCheck.MatchString(t.t) && !noCheck.MatchString(t.t) {
			return f, i
		}
	}
	for i, t := range f.ts {
		if _, brought := f.imports[t.t]; t.k == 'i' && !brought && strings.HasPrefix(t.t, "with") && isCheck.MatchString(t.t) {
			return f, i
		}
	}
	for _, g := range own {
		sends := slices.ContainsFunc(g.ts, func(t token) bool { return t.k == 'i' && t.t == "redirect" })
		for i, t := range g.ts {
			if g.saysNo(i) || g.is(i, "protect") && g.is(i-1, ".") || sends && t.k == 's' && toEnter.MatchString(t.t) && !g.is(i-2, inBegin) {
				if at := slices.IndexFunc(g.ts, func(t token) bool { return t.k == 'i' && (namesCheck(t.t) || readsUser.MatchString(t.t)) }); at >= 0 {
					return g, at
				}
			}
		}
	}
	return nil, 0
}

func (f *source) begins() (in, out []string) {
	for i := range f.ts {
		if !f.is(i, inBegin) || !f.is(i+1, "(") || f.k(i+2) != 's' || !strings.HasPrefix(f.ts[i+2].t, "/") {
			continue
		}
		first := i
		for f.is(first-1, ".") {
			first -= 2
		}
		if f.is(first-1, "!") {
			out = append(out, f.ts[i+2].t)
		} else if !toEnter.MatchString(f.ts[i+2].t) {
			in = append(in, f.ts[i+2].t)
		}
	}
	for _, values := range []map[string]span{f.vars, f.inner} {
		for _, n := range sorted(values) {
			list := f.addresses(values[n])
			if len(list) == 0 || !f.uses(n) {
				continue
			}
			open := ofPublic.MatchString(n) || !ofPrivate.MatchString(n) && f.denied(n)
			for _, a := range list {
				if open || toEnter.MatchString(a) {
					out = append(out, a)
				} else {
					in = append(in, a)
				}
			}
		}
	}
	return in, out
}

func (f *source) addresses(s span) (r []string) {
	if f.is(s.a, "createRouteMatcher") && f.is(s.a+1, "(") {
		s.a += 2
	}
	parts := []span{s}
	if f.is(s.a, "[") {
		parts = f.parts(s.a)
	}
	for _, p := range parts {
		text, ok := f.text(p)
		if !ok && f.is(s.a, "[") && f.k(p.a) == 's' {
			text, ok = f.ts[p.a].t, true
		}
		if !ok || !strings.HasPrefix(text, "/") {
			return nil
		}
		r = append(r, cmp.Or(aPattern.ReplaceAllString(text, ""), "/"))
	}
	return r
}

func (f *source) uses(n string) bool {
	times := 0
	for i := range f.ts {
		if f.is(i, n) && !f.is(i-1, ".") {
			times++
		}
	}
	return times > 1
}

func (f *source) denied(n string) bool {
	for i := range f.ts {
		if f.is(i, n) && f.is(i-1, "!") {
			return true
		}
	}
	return false
}
