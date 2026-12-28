package scripts

import (
	"path"
	"regexp"
	"strings"
)

var (
	vercelFile   = regexp.MustCompile(`^api/((?:[^_./][^/]*/)*[^_./][^/]*)\.(?:js|mjs|ts)$`)
	supabaseFile = regexp.MustCompile(`(?:^|/)supabase/functions/([^_/][^/]*)/index\.(?:ts|js)$`)
	isRequest    = regexp.MustCompile(`^_?(req|request)$`)
)

func (w *web) serverless(f *source) {
	if m := vercelFile.FindStringSubmatch(f.path); m != nil {
		address := "/api/" + strings.TrimSuffix(strings.TrimSuffix(inFolder.ReplaceAllString(m[1], "{$1}"), "index"), "/")
		for _, method := range append([]string{"default"}, webMethods...) {
			fn := w.p.from(f, method, deep).fn
			if fn == nil || method == "default" && !isRequest.MatchString(fn.f.textAt(fn.params.a)) {
				continue
			}
			if method == "default" {
				method = "ANY"
			}
			w.publish(f, declared{method: method, path: strings.TrimSuffix(address, "/"), site: fn.f.path + ":" + itoa(fn.l), h: handler{fn: fn, f: f}})
		}
	} else if m := supabaseFile.FindStringSubmatch(f.path); m != nil {
		for i := range f.ts {
			if f.is(i, "serve") && f.is(i+1, "(") && (!f.is(i-1, ".") || f.is(i-2, "Deno")) && len(f.parts(i+1)) > 0 {
				w.publish(f, declared{method: "ANY", path: path.Join("/functions/v1", m[1]), site: f.site(i), h: w.handler(f, f.parts(i + 1)[0])})
				return
			}
		}
	}
}

func (w *web) publish(f *source, d declared) {
	r := w.router(f.path + "#function")
	r.own = append(r.own, d)
}
