package scripts

import (
	"path"
	"regexp"
	"strings"
)

var (
	remixFile  = regexp.MustCompile(`^((?:.*/)?app/)routes/(.+)\.(?:tsx|ts|jsx|js)$`)
	remixApart = regexp.MustCompile(`(?:^|/)[+.]|(?:^|/)__|(?:^|/)_layout$|\.(?:server|client|test|spec)$`)
	remixFrom  = regexp.MustCompile(`^(@remix-run/|react-router$|@react-router/)`)
)

func (w *web) remix() {
	is := false
	for _, f := range w.p.files {
		for _, from := range f.imports {
			is = is || remixFrom.MatchString(from.from)
		}
	}
	if !is {
		return
	}
	at := w.remixRoutes()
	for _, n := range sorted(at) {
		f, address := w.p.files[n], at[n]
		_, page := w.exported(f, "default")
		if d, is := w.exported(f, "loader"); is {
			d.method, d.page = "GET", page
			w.answers(d, w.free("GET", address), nil)
		}
		if d, is := w.exported(f, "action"); is && d.h.fn != nil {
			w.eachMethod(d, w.free("POST", address), "POST")
		}
	}
	for _, n := range sorted(at) {
		if d, is := w.exported(w.p.files[n], "default"); is && d.h.fn != nil {
			d.method, d.page = "GET", true
			w.answers(d, at[n], nil)
		}
	}
}

func (w *web) free(method, address string) string {
	for _, r := range w.routes {
		if r.Method == method && r.Path == address {
			return address + "?index"
		}
	}
	return address
}

func (w *web) remixRoutes() map[string]string {
	at := map[string]string{}
	for _, n := range sorted(w.p.files) {
		if m := remixFile.FindStringSubmatch(n); m != nil && !remixApart.MatchString(m[2]) && !nextPage.MatchString(n) && !nextApp.MatchString(n) {
			at[n] = remixAddress(m[2])
		}
	}
	for _, n := range sorted(w.p.files) {
		if f := w.p.files[n]; path.Base(path.Dir(n)) == "app" && noExt(path.Base(n)) == "routes" {
			f.remixList(span{0, len(f.ts)}, "", at)
		}
	}
	return at
}

func (f *source) remixList(s span, under string, at map[string]string) {
	for i := s.a; i < s.b; i++ {
		if f.k(i) != 'i' || !f.is(i+1, "(") {
			continue
		}
		args := f.parts(i + 1)
		var said []string
		for _, a := range args {
			if f.k(a.a) == 's' {
				said = append(said, f.ts[a.a].t)
			}
		}
		here, file := under, ""
		switch name := f.ts[i].t; {
		case name == "route" && len(said) > 1:
			here, file = under+"/"+strings.Trim(said[0], "/"), said[1]
		case name == "prefix" && len(said) > 0:
			here = under + "/" + strings.Trim(said[0], "/")
		case name == "index" && len(said) > 0:
			file = said[0]
		case name != "layout":
			continue
		}
		if x := path.Join(path.Dir(f.path), file); file != "" && f.p.files[x] != nil {
			at[x] = colons(here)
		}
		f.remixList(span{i + 2, f.par[i+1]}, here, at)
		i = f.par[i+1]
	}
}

func colons(s string) string {
	parts := strings.Split(strings.Trim(s, "/"), "/")
	for i, p := range parts {
		if n, is := strings.CutPrefix(p, ":"); is {
			parts[i] = "{" + strings.TrimSuffix(n, "?") + "}"
		} else if p == "*" {
			parts[i] = "{path}"
		}
	}
	return "/" + strings.Join(parts, "/")
}

func remixAddress(name string) string {
	const dot = "\x00"
	name = strings.NewReplacer("[.]", dot, "[", "", "]", "").Replace(name)
	var parts []string
	for _, p := range strings.FieldsFunc(name, func(c rune) bool { return c == '/' || c == '.' }) {
		switch p = strings.TrimSuffix(p, "_"); {
		case p == "$":
			parts = append(parts, "{path}")
		case strings.HasPrefix(p, "$"):
			parts = append(parts, "{"+p[1:]+"}")
		case p != "" && p[0] != '_':
			parts = append(parts, strings.Trim(p, "()"))
		}
	}
	if n := len(parts); n > 0 && (parts[n-1] == "index" || parts[n-1] == "route") {
		parts = parts[:n-1]
	}
	return "/" + strings.ReplaceAll(strings.Join(parts, "/"), dot, ".")
}
