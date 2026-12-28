package scripts

import (
	"regexp"
	"slices"
)

var credential = regexp.MustCompile(`(?i)^["'` + "`" + `]?(proxy-)?authorization["'` + "`" + `]?$`)

func (w *web) readsWho(m *function, left int) bool {
	for i := m.body.a; i < m.body.b && left > 0; i++ {
		if credential.MatchString(m.f.ts[i].t) && (m.f.is(i-1, ".") || m.f.is(i-1, "[") || m.f.is(i-1, "(")) {
			return true
		}
		if m.f.k(i) == 'i' && m.f.is(i+1, "(") {
			if fn, _ := w.callee(m.f, i); fn != nil && fn != m && w.readsWho(fn, left-1) {
				return true
			}
		}
	}
	return false
}

func (f *source) leavesWithout(i int, body span) bool {
	names := f.keptIn(i, body)
	for j := f.par[i+1] + 1; j < body.b; j++ {
		if f.is(j, "!") && f.k(j+1) == 'i' && slices.Contains(names, f.ts[j+1].t) && f.is(j-1, "(") && f.is(j-2, "if") {
			next := f.par[j-1] + 1
			if f.is(next, "{") {
				next++
			}
			return f.is(next, "return") || f.is(next, "throw")
		}
	}
	return false
}
