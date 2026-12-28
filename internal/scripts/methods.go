package scripts

import "slices"

type branch struct {
	verbs []string
	code  span
}

func (m *function) byMethod() map[string]*function {
	f, found, only := m.f, []branch{}, []string{}
	for i := m.body.a; i < m.body.b; i++ {
		if !f.is(i, "method") {
			continue
		}
		open := f.up[i]
		switch {
		case open < 0:
		case f.is(open-1, "switch"):
			found = append(found, f.cases(f.par[open]+1)...)
		case f.k(i+2) == 's' && slices.Contains(webMethods, f.ts[i+2].t) && f.is(open-1, "if"):
			verb := f.ts[i+2].t
			if f.is(i+1, "!==") || f.is(i+1, "!=") {
				only = append(only, verb)
				continue
			}
			code := f.after(open)
			if n := len(found); n > 0 && found[n-1].code == code {
				found[n-1].verbs = append(found[n-1].verbs, verb)
			} else {
				found = append(found, branch{[]string{verb}, code})
			}
		}
	}
	for _, b := range found {
		only = append(only, b.verbs...)
	}
	r := map[string]*function{}
	for _, v := range only {
		one := *m
		for _, b := range found {
			if !slices.Contains(b.verbs, v) {
				one.others = append(one.others, b.code)
			}
		}
		r[v] = &one
	}
	return r
}

func (f *source) after(open int) span {
	i := f.par[open] + 1
	if f.is(i, "{") {
		return span{i, f.par[i]}
	}
	return span{i, f.ends(i)}
}

func (f *source) cases(open int) (r []branch) {
	if !f.is(open, "{") {
		return nil
	}
	var verbs []string
	start := 0
	for i := open + 1; i <= f.par[open]; i++ {
		ends := i == f.par[open] || f.up[i] == open && (f.is(i, "case") || f.is(i, "default"))
		if !ends {
			continue
		}
		if start > 0 && i > start {
			r = append(r, branch{verbs, span{start, i}})
			verbs, start = nil, 0
		}
		if f.is(i, "case") && f.k(i+1) == 's' && slices.Contains(webMethods, f.ts[i+1].t) {
			verbs, start = append(verbs, f.ts[i+1].t), i+3
		}
	}
	return r
}

func (m *function) skips(i int) int {
	for _, s := range m.others {
		if i == s.a {
			return s.b
		}
	}
	return i
}
