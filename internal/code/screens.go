package code

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

type View struct {
	File   string   `json:"file"`
	Using  []string `json:"using"`
	Fields []string `json:"fields"`
}

type Piece struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Site string `json:"site"`
}

var (
	including = regexp.MustCompile(`@(?:include|includeIf|includeWhen|component|each)\([^'"\n]*['"]([\w.\-/]+)['"]`)
	composed  = regexp.MustCompile(`<x-([a-z][\w.\-]*)`)
	livewire  = regexp.MustCompile(`(?:<livewire:|@livewire\(\s*['"])([\w.\-]+)`)
	inVite    = regexp.MustCompile(`['"](resources/js/[\w.\-/]+)['"]`)
	field     = regexp.MustCompile(`<(?:input|textarea|select)\b[^>]*?\bname\s*=\s*["']([A-Za-z_][\w\-]*)`)
	noField   = map[string]bool{"_token": true, "_method": true}
	hostPart  = regexp.MustCompile(`https?://([a-z0-9.\-]+\.[a-z]{2,})(?:[/:'"]|$)`)
)

func (p *project) viewOf(n string) string {
	n = strings.ReplaceAll(n, ".", "/")
	for _, x := range []string{"resources/views/" + n + ".blade.php", "resources/views/" + n + "/index.blade.php", "resources/js/Pages/" + n + ".vue", "resources/js/pages/" + n + ".vue", "resources/js/Pages/" + n + ".tsx", "resources/js/pages/" + n + ".tsx", "resources/js/Pages/" + n + ".jsx"} {
		if p.views[p.home+x] {
			return p.home + x
		}
	}
	return ""
}

func (p *project) screens(fs []frontFile) {
	for _, f := range fs {
		if strings.Contains(f.route, "/vendor/") {
			continue
		}
		v := View{File: f.route}
		put := func(s string) {
			if s != "" && s != f.route && !slices.Contains(v.Using, s) {
				v.Using = append(v.Using, s)
			}
		}
		for _, m := range allIn(including, f.text, "@include", "@component", "@each") {
			put(p.viewOf(m[1]))
		}
		for _, m := range allIn(composed, f.text, "<x-") {
			put(p.viewOf("components." + m[1]))
		}
		for _, m := range allIn(livewire, f.text, "<livewire:", "@livewire(") {
			put(p.viewOf("livewire." + m[1]))
		}
		for _, m := range allIn(inVite, f.text, "resources/js/") {
			if p.views[p.home+m[1]] {
				put(p.home + m[1])
			}
		}
		for _, m := range allIn(field, f.text, "<input", "<textarea", "<select") {
			if !noField[m[1]] && !slices.Contains(v.Fields, m[1]) {
				v.Fields = append(v.Fields, m[1])
			}
		}
		if len(v.Using)+len(v.Fields) > 0 {
			p.r.Views = append(p.r.Views, v)
		}
	}
}

func (p *project) pieces() {
	seen := map[string]bool{}
	put := func(t, n, s string) {
		if n != "" && !seen[t+n] {
			seen[t+n] = true
			p.r.Pieces = append(p.r.Pieces, Piece{t, n, s})
		}
	}
	if f := p.sources[p.home+"config/services.php"]; f != nil {
		for i := range f.ts {
			if f.is(i, "return") && f.is(i+1, "[") {
				for _, x := range f.list(stretch{"", i + 1, f.par[i+1] + 1}) {
					put("service", x.key, f.site(x.v.a))
				}
			}
		}
	}
	for _, r := range sorted(p.sources) {
		if own, ok := p.inLaravel(r); ok && !strings.HasPrefix(own, "app/") {
			continue
		}
		f := p.sources[r]
		for i, t := range f.ts {
			if t.k == 's' {
				for _, m := range hostPart.FindAllStringSubmatch(t.t, -1) {
					if !strings.HasPrefix(m[1], "www.w3.org") && !strings.Contains(m[1], "example.") && !strings.HasSuffix(m[1], "schema.org") {
						put("service", m[1], f.site(i))
					}
				}
			}
		}
	}
	var cs []*cls
	for _, c := range p.classes {
		cs = append(cs, c)
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].name < cs[j].name })
	for _, c := range cs {
		for d, t := range map[string]string{"/Jobs/": "job", "/Notifications/": "notice", "/Mail/": "mail", "/Livewire/": "livewire", "/Commands/": "command"} {
			if strings.Contains(c.f.route, d) && !c.isAbstract && !c.iface {
				put(t, short(c.name), c.f.route+":1")
			}
		}
	}
}
