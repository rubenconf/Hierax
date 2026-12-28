package scripts

import (
	"regexp"
	"strings"
)

var (
	svelteFile   = regexp.MustCompile(`(?:^|/)src/routes/((?:.*/)?)\+(server|page\.server)\.(?:ts|js)$`)
	svelteParent = regexp.MustCompile(`=\w+\]`)
)

func (w *web) sveltekit(f *source) {
	m := svelteFile.FindStringSubmatch(f.path)
	if m == nil {
		return
	}
	address := byFolder(svelteParent.ReplaceAllString(m[1], "]"))
	if m[2] == "server" {
		for _, v := range append([]string{"fallback"}, webMethods...) {
			if d, is := w.exported(f, v); is {
				d.method = strings.Replace(v, "fallback", "ANY", 1)
				w.answers(d, address, nil)
			}
		}
		return
	}
	if d, is := w.exported(f, "load"); is {
		d.method, d.page = "GET", true
		w.answers(d, address, nil)
	}
	if t := w.p.from(f, "actions", deep); t.cls != nil {
		for _, n := range sorted(t.cls.methods) {
			fn, to := t.cls.methods[n], address
			if n != "default" {
				to += "?/" + n
			}
			w.answers(declared{method: "POST", site: fn.f.path + ":" + itoa(fn.l), h: handler{fn: fn, f: fn.f}}, to, nil)
		}
	}
}

func (w *web) exported(f *source, name string) (declared, bool) {
	switch t := w.p.from(f, name, deep); {
	case t.fn != nil:
		return declared{h: handler{fn: t.fn, f: t.fn.f}, site: t.fn.f.path + ":" + itoa(t.fn.l)}, true
	case t.f != nil && t.cls == nil:
		return declared{h: handler{f: t.f, code: t.value}, site: t.f.site(t.value.a)}, true
	}
	return declared{}, false
}
