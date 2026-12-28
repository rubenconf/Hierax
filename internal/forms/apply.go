package forms

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

type Route struct {
	Method, Path, Site string
	First, Last        int
	Access             []Check
	Names              []string

	Handler, HandlerSite string
}

type Check struct{ Text, Site string }

type Found struct {
	Routes  []Route
	Unclear []string
}

type cover struct {
	from, to int
	prefix   string
	line     int
	shared   bool
}

var (
	names  = regexp.MustCompile(`[A-Za-z_]\w{2,}`)
	unseen = regexp.MustCompile(`\{\w*\}`)
)

func Apply(files []File, forms []Form) (r Found) {
	forms = expand(files, forms)
	for _, f := range files {
		if s := newSheet(f); s.concerns(forms) {
			var here Found
			s.read(forms, &here)
			r.Routes = append(r.Routes, s.withoutBlocks(forms, here.Routes)...)
			r.Unclear = append(r.Unclear, here.Unclear...)
		}
	}
	handled(files, r.Routes)
	return r
}

func (s *sheet) concerns(forms []Form) bool {
	if slices.ContainsFunc(forms, func(f Form) bool { return f.Kind == Leave && within(s.Path, f.Covers) }) {
		return false
	}
	return slices.ContainsFunc(forms, func(f Form) bool {
		if f.Kind != Request || f.Ext != path.Ext(s.Path) {
			return false
		}
		return hasParts(s.Text, f.Word)
	})
}

func (s *sheet) read(forms []Form, r *Found) {
	covers := s.covers(forms)
	for n := 1; n <= len(s.starts); n++ {
		for _, c := range s.callsIn(n) {
			for _, f := range forms {
				if f.Kind == Request && f.Ext == path.Ext(s.Path) {
					s.declared(forms, f, c, n, covers, r)
				}
			}
		}
	}
}

func (s *sheet) withoutBlocks(forms []Form, routes []Route) []Route {
	covers := s.covers(forms)
	return slices.DeleteFunc(slices.Clone(routes), func(r Route) bool {
		return slices.ContainsFunc(covers, func(c cover) bool {
			return c.line == r.First && c.shared && slices.ContainsFunc(routes, func(o Route) bool { return o.First >= c.from && o.First <= c.to })
		})
	})
}

func (s *sheet) declared(forms []Form, f Form, c called, n int, covers []cover, r *Found) {
	verb, is := verbIn(c.word(), f.Word)
	if !is || len(c.args) <= f.Arg && !(c.mark != "" && len(c.args) == 0) {
		return
	}
	found := literalsAs(c, f)
	if len(c.args) == 0 {
		found = []literal{{"", f.As}}
	}
	if len(found) == 0 {
		if !c.bare {
			r.Unclear = append(r.Unclear, s.site(n))
		}
		return
	}
	last := s.lineAt(c.end)
	checks := s.checks(forms, c, n, last, covers)
	values := s.values(forms, n)
	above := s.over(forms, covers, n, f.Word)
	if root, is := s.insteadIn(forms, c); is {
		above = s.withoutFolder(above) + root
	}
	for _, l := range found {
		for _, g := range s.given(f, c) {
			address := joined(above, g.Before+strings.TrimPrefix(clean(values.in(l.text)), "/")+g.After)
			for _, m := range s.methods(f, g, c, n, verb) {
				r.Routes = append(r.Routes, Route{Method: m, Path: address, Site: s.site(n), First: n, Last: last, Access: checks, Names: s.namesAfter(c, f)})
			}
		}
	}
}

var leavesOut = regexp.MustCompile(`(?i)\b(except|exclude|excluding|without)\b.*`)

func (s *sheet) given(f Form, c called) (r []Given) {
	text := s.Text[c.from:min(c.end, len(s.Text))]
	out := leavesOut.FindString(text)
	in := strings.TrimSuffix(text, out)
	chooses := slices.ContainsFunc(f.Gives, func(g Given) bool { return g.If != "" && hasWord(in, g.If) })
	for _, g := range f.Gives {
		if g.If == "" || !hasWord(out, g.If) && (!chooses || hasWord(in, g.If)) {
			r = append(r, g)
		}
	}
	return r
}

func literalsAs(c called, f Form) (r []literal) {
	for i := c.at(f.Arg, f.Key); i >= 0 && i < len(c.args); i++ {
		for _, l := range literals(c.args[i].text, c.bare) {
			if l.as == f.As {
				r = append(r, l)
			}
		}
		if f.As != "symbol" {
			break
		}
	}
	return r
}

func (s *sheet) methods(f Form, g Given, c called, n int, verb string) []string {
	switch f.Method.From {
	case "word":
		return []string{verb}
	case "argument":
		if i := c.at(f.Method.Arg, f.Method.Key); i >= 0 && i < len(c.args) {
			return orAny(verbsIn(c.args[i].text))
		}
		return []string{"ANY"}
	case "call":
		for _, o := range s.near(n) {
			if o.word() == f.Method.Word && len(o.args) > 0 {
				return orAny(verbsIn(o.args[0].text))
			}
		}
		return []string{"ANY"}
	}
	return []string{g.Method}
}

func orAny(verbs []string) []string {
	if len(verbs) == 0 {
		return []string{"ANY"}
	}
	return verbs
}

const nearby = 12

func (s *sheet) near(n int) []called {
	first, last := n, n
	ends := func(l string) bool {
		l = strings.TrimSpace(l)
		return l == "" || strings.ContainsAny(l[len(l)-1:], ";{}")
	}
	for first > 1 && n-first < nearby && !ends(s.line(first-1)) {
		first--
	}
	for last < len(s.starts) && last-n < nearby && !ends(s.line(last)) {
		last++
	}
	return s.calls(s.starts[first-1], s.starts[last-1]+len(s.line(last)))
}

func (s *sheet) namesAfter(c called, f Form) (r []string) {
	for i, a := range c.args {
		if i != f.Arg {
			r = append(r, names.FindAllString(a.text, -1)...)
		}
	}
	slices.Reverse(r)
	return r
}

func (s *sheet) covers(forms []Form) (r []cover) {
	r = s.blockCovers(forms)
	for n := 1; n <= len(s.starts); n++ {
		for _, c := range s.callsIn(n) {
			for _, f := range forms {
				if f.Kind != Group || f.As == "block" || f.Ext != path.Ext(s.Path) || len(c.args) <= f.Arg {
					continue
				}
				if _, is := verbIn(c.word(), f.Word); !is {
					continue
				}
				for _, l := range literalsAs(c, f)[:min(1, len(literalsAs(c, f)))] {
					from, to := s.block(n)
					r = append(r, cover{from, to, f.Gives[0].Before + strings.Trim(clean(l.text), "/") + f.Gives[0].After, n, isRequest(forms, f)})
				}
			}
		}
	}
	return r
}

func isRequest(forms []Form, group Form) bool {
	return slices.ContainsFunc(forms, func(f Form) bool {
		return f.Kind == Request && f.Word == group.Word && f.Ext == group.Ext && f.Arg == group.Arg && len(f.Gives) == 1
	})
}

func (s *sheet) block(n int) (from, to int) {
	for isNote.MatchString(s.line(n)) && n < len(s.starts) {
		n++
	}
	depth := indent(s.line(n))
	for to = n; to < len(s.starts); to++ {
		if next := s.line(to + 1); strings.TrimSpace(next) != "" && indent(next) <= depth {
			break
		}
	}
	return n + 1, to
}

func indent(line string) (n int) {
	for _, c := range line {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func (s *sheet) prefix(forms []Form, n int) string { return s.over(forms, s.covers(forms), n, "") }

func (s *sheet) over(forms []Form, covers []cover, n int, word string) (above string) {
	var under []Form
	for _, f := range forms {
		if f.Kind == Under && (f.Word == "" || f.Word == word) && within(s.Path, f.Covers) {
			under = append(under, f)
		}
	}
	slices.SortStableFunc(under, func(a, b Form) int { return len(a.Covers) - len(b.Covers) })
	for _, f := range under {
		f.Prefix = s.inFolder(f)
		if _, already := without(f.Prefix, above); already {
			above = ""
		}
		above = joined(above, f.Prefix)
	}
	for _, c := range covers {
		if n >= c.from && n <= c.to {
			above = joined(above, c.prefix)
		}
	}
	return above
}

func (s *sheet) checks(forms []Form, c called, first, last int, covers []cover) (r []Check) {
	for first > 1 && isNote.MatchString(s.line(first-1)) {
		first--
	}
	for _, f := range forms {
		if f.Kind != Access || f.Ext != path.Ext(s.Path) {
			continue
		}
		if f.Covers != "" && within(s.Path, f.Covers) {
			r = append(r, Check{f.Word, f.Example})
			continue
		}
		if at := s.written(f.Word, first, last, covers); at > 0 && f.Covers == "" {
			r = append(r, Check{f.Word, s.site(at)})
		}
	}
	return r
}

func (s *sheet) written(word string, first, last int, covers []cover) int {
	for n := first; n <= last; n++ {
		if hasWord(s.line(n), word) {
			return n
		}
	}
	for _, c := range covers {
		if first >= c.from && first <= c.to && hasWord(s.line(c.line), word) {
			return c.line
		}
	}
	return 0
}

func within(file, place string) bool { return file == place || strings.HasPrefix(file, place+"/") }

func joined(a, b string) string {
	b = strings.Trim(b, "/")
	if b == "" {
		if a == "" {
			return "/"
		}
		return a
	}
	return strings.TrimSuffix(a, "/") + "/" + b
}

func without(address, prefix string) (left string, ok bool) {
	a, b := strings.Split(strings.Trim(address, "/"), "/"), strings.Split(strings.Trim(prefix, "/"), "/")
	if strings.Trim(prefix, "/") == "" {
		return strings.TrimSuffix(address, "/"), true
	}
	if len(a) < len(b) {
		return "", false
	}
	for i := range b {
		if unseen.ReplaceAllString(a[i], "{}") != unseen.ReplaceAllString(b[i], "{}") {
			return "", false
		}
	}
	if len(a) == len(b) {
		return "", true
	}
	return "/" + strings.Join(a[len(b):], "/"), true
}
