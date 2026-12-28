package scripts

import (
	"regexp"
	"strings"
)

var (
	nuxtFile     = regexp.MustCompile(`(?:^|/)server/(api/|routes/)(.*?)(?:\.(get|post|put|patch|delete|head|options))?\.(?:ts|js|mjs)$`)
	nuxtHandler  = regexp.MustCompile(`^(define\w*Handler|eventHandler)$`)
	nuxtFunction = regexp.MustCompile(`(?:^|/)server/functions/.*\.(?:ts|js)$`)
	nuxtDefine   = regexp.MustCompile(`^define(Query|Form|Action|Command)$`)
)

func (w *web) nuxt(f *source) {
	if nuxtFunction.MatchString(f.path) {
		for _, n := range f.given() {
			if v, is := f.vars[n]; is && nuxtDefine.MatchString(f.ts[v.a].t) {
				w.action(f, n, w.p.from(f, n, deep))
			}
		}
		return
	}
	m := nuxtFile.FindStringSubmatch(f.path)
	v, is := f.vars["default"]
	if m == nil || !is || !nuxtHandler.MatchString(f.ts[v.a].t) {
		return
	}
	d, is := w.exported(f, "default")
	if !is {
		return
	}
	address := byFolder(strings.TrimPrefix(m[1], "routes/") + m[2])
	if d.method = strings.ToUpper(m[3]); d.method != "" || d.h.fn == nil {
		if d.method == "" {
			d.method = "ANY"
		}
		w.answers(d, address, nil)
		return
	}
	w.eachMethod(d, address, "ANY")
}

func (w *web) eachMethod(d declared, address, whole string) {
	each := d.h.fn.byMethod()
	if len(each) == 0 {
		each[whole] = d.h.fn
	}
	for _, v := range sorted(each) {
		d.method, d.h.fn = v, each[v]
		w.answers(d, address, nil)
	}
}
