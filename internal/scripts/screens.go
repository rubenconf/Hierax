package scripts

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"hierax/internal/calls"
)

var (
	hole   = regexp.MustCompile(`\{[^}]*\}|:\w+|<[^>]*>`)
	isHook = regexp.MustCompile(`^use[A-Z]`)
	quote  = regexp.MustCompile("[\"'`](/[^\"'`\\s<>]*)[\"'`]")
	sends  = regexp.MustCompile(`(?i)method\s*[=:]\s*["'](post|put|patch|delete)`)
)

func (w *web) screens() {
	byPath := map[string][]*calls.Function{}
	for _, r := range w.routes {
		k := address(r.Path)
		byPath[k] = append(byPath[k], r.Fn)
	}
	find := func(text, method string) *calls.Function {
		if _, after, has := strings.Cut(text, "://"); has {
			_, after, _ = strings.Cut(after, "/")
			text = "/" + after
		}
		if !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "{}/") || len(text) < 2 {
			return nil
		}
		text, _, _ = strings.Cut(strings.TrimPrefix(text, "{}"), "?")
		k := address(text)
		for _, one := range []string{k, "/api" + k} {
			for _, f := range byPath[one] {
				if m, _, _ := strings.Cut(f.Name, " "); m == "ANY" || slices.Contains(strings.Split(m, "|"), method) {
					return f
				}
			}
		}
		return nil
	}
	front := w.p.tracer()
	asks := map[*calls.Function][]calls.Call{}
	front.asked = func(x *body, i int) {
		if to := find(x.f.ts[i].t, x.f.sentWith(i)); to != nil {
			asks[x.fn] = append(asks[x.fn], calls.Call{To: to, Site: x.f.site(i), Asks: true})
		}
	}
	for _, r := range sorted(w.p.files) {
		f := w.p.files[r]
		if !f.isScreen {
			continue
		}
		if e := path.Ext(r); e == ".vue" || e == ".svelte" {
			w.screen(front, asks, f, &function{f: f, name: "show", l: 1, body: span{0, len(f.ts)}}, w.p.short(f))
			continue
		}
		for _, n := range sorted(f.funcs) {
			if m := f.funcs[n]; unicode.IsUpper(rune(n[0])) {
				w.screen(front, asks, f, m, n)
			} else if n == "default" {
				w.screen(front, asks, f, m, w.p.short(f))
			}
		}
	}
	for _, h := range w.p.html {
		for _, m := range quote.FindAllStringSubmatchIndex(h.Text, -1) {
			around, method := h.Text[max(0, m[0]-60):min(len(h.Text), m[1]+90)], "GET"
			if s := sends.FindStringSubmatch(around); s != nil {
				method = strings.ToUpper(s[1])
			}
			if to := find(h.Text[m[2]:m[3]], method); to != nil {
				s := w.t.put("screen", path.Base(noExt(h.Path)), "show", h.Path+":1")
				site := h.Path + ":" + itoa(1+strings.Count(h.Text[:m[0]], "\n"))
				if !slices.ContainsFunc(s.CallsTo, func(c calls.Call) bool { return c.To == to }) {
					s.CallsTo = append(s.CallsTo, calls.Call{To: to, Site: site, Asks: true})
				}
			}
		}
	}
}

func (w *web) screen(front *tracer, asks map[*calls.Function][]calls.Call, f *source, m *function, name string) {
	top, m0 := front.function(m, nil), m
	var found []calls.Call
	seen := map[*calls.Function]bool{}
	var enter func(fn *calls.Function, site string)
	hook := false
	enter = func(fn *calls.Function, site string) {
		if seen[fn] {
			return
		}
		seen[fn] = true
		for _, c := range asks[fn] {
			if m, _, _ := strings.Cut(c.To.Name, " "); hook && m != "GET" {
				if f.has(m0.body, "useMutation") || !f.has(m0.body, "mutate") && !f.has(m0.body, "mutateAsync") {
					continue
				}
				c.Unsure = true
			}
			if site != "" {
				c.Site = site
			}
			if !slices.ContainsFunc(found, func(b calls.Call) bool { return b.To == c.To }) {
				found = append(found, c)
			}
		}
		for _, c := range fn.CallsTo {
			s := site
			if s == "" {
				s = c.Site
			}
			was := hook
			hook = hook || isHook.MatchString(c.To.Name)
			enter(c.To, s)
			hook = was
		}
	}
	enter(top, "")
	if len(found) > 0 {
		s := w.t.done[visit{m, nil}]
		if s == nil {
			s = w.t.put("screen", name, "show", f.path+":"+itoa(m.l))
		}
		s.CallsTo, s.Print = append(s.CallsTo, found...), top.Print
	}
}

func address(s string) string {
	return "/" + strings.Trim(hole.ReplaceAllString(s, "*"), "/")
}

func (f *source) sentWith(i int) string {
	for n, up := 0, f.up[i]; n < 2 && up >= 0; n, up = n+1, f.up[up] {
		for _, p := range f.parts(up) {
			for j := p.a; j < p.b; j++ {
				if f.is(j, "method") && f.is(j+1, ":") && f.k(j+2) == 's' {
					return strings.ToUpper(f.ts[j+2].t)
				}
			}
		}
		if f.is(up, "(") {
			j := f.callee(up)
			if v := strings.ToLower(f.textAt(j)); f.is(j-1, ".") && inOrder.MatchString(v) {
				return strings.ToUpper(v)
			}
		}
	}
	return "GET"
}

func (f *source) callee(open int) int {
	j := open - 1
	if f.is(j, ">") {
		for ; j > 0 && !f.is(j, "<"); j-- {
		}
		j--
	}
	return j
}
