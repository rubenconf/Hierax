package code

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var securityFiles = []string{"config/packages/security.yaml", "config/packages/security.yml", "app/config/security.yml"}

var (
	aControl  = regexp.MustCompile(`^\s*-\s*\{\s*path:\s*['"]?([^,'"}]+)['"]?\s*,(.*)\}`)
	itsRoles  = regexp.MustCompile(`\broles?:\s*(\[[^\]]*\]|['"]?[\w]+['"]?)`)
	itsMethod = regexp.MustCompile(`\bmethods:\s*\[([^\]]*)\]`)
	openRole  = regexp.MustCompile(`PUBLIC_ACCESS|IS_AUTHENTICATED_ANONYMOUSLY`)
)

type control struct {
	path    *regexp.Regexp
	methods string
	role    Quote
}

func (p *project) symfony(security map[string]string) bool {
	var rules []control
	for _, name := range securityFiles {
		rules = append(rules, controls(name, security[name])...)
	}
	before := len(p.r.Routes)
	for _, n := range sorted(p.classes) {
		k := p.classes[n]
		base := ""
		for _, a := range k.notes {
			if short(a.n) == "Route" {
				base, _ = k.f.itsPath(a)
			}
		}
		for _, name := range sorted(k.methods) {
			m := k.methods[name]
			for _, a := range m.notes {
				if short(a.n) != "Route" {
					continue
				}
				address, methods := k.f.itsPath(a)
				r := Route{Method: methods, Path: joinPath(base, address), Site: k.f.site(a.i), Access: append(k.f.granted(k.notes), k.f.granted(m.notes)...)}
				for _, x := range rules {
					if x.path.MatchString(r.Path) && (x.methods == "" || strings.Contains(x.methods, r.Method)) {
						r.Access = append(r.Access, x.role)
						break
					}
				}
				isOpen := func(q Quote) bool { return openRole.MatchString(q.Text) }
				if i := slices.IndexFunc(r.Access, isOpen); i >= 0 {
					r.Others = append(r.Others, Quote{Text: "PUBLIC_ACCESS", Site: r.Access[i].Site})
					r.Access = slices.DeleteFunc(r.Access, isOpen)
				}
				r.fn = p.trace.entry(k.f, r.Method+" "+r.Path, r.Site)
				c := routeContext{}
				p.action(&r, &c, k.name+"@"+m.n)
				p.seal(r, c)
			}
		}
	}
	return len(p.r.Routes) > before
}

func (f *source) itsPath(a call) (address, methods string) {
	methods = "ANY"
	for i, x := range a.args {
		if s, ok := f.text(x); ok && (x.n == "path" || x.n == "" && i == 0) {
			address = s
		} else if x.n == "methods" {
			if m := f.texts(x); len(m) > 0 {
				methods = strings.ToUpper(strings.Join(m, "|"))
			}
		}
	}
	return address, methods
}

func (f *source) granted(notes []call) (r []Quote) {
	for _, a := range notes {
		if n := short(a.n); (n == "IsGranted" || n == "Security") && len(a.args) > 0 {
			who, _ := f.text(a.args[0])
			r = append(r, Quote{Text: n + "(" + who + ")", Site: f.site(a.i)})
		}
	}
	return r
}

func controls(file, security string) (r []control) {
	inside := false
	for i, l := range strings.Split(security, "\n") {
		text := strings.TrimSpace(l)
		if strings.HasPrefix(text, "access_control:") {
			inside = true
			continue
		}
		if !inside || text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		m := aControl.FindStringSubmatch(l)
		if m == nil {
			if !strings.HasPrefix(text, "-") {
				inside = false
			}
			continue
		}
		address, err := regexp.Compile(strings.TrimSpace(m[1]))
		role := itsRoles.FindStringSubmatch(m[2])
		if err != nil || role == nil {
			continue
		}
		c := control{path: address, role: Quote{Text: strings.Join(strings.FieldsFunc(role[1], func(c rune) bool { return strings.ContainsRune(`[]'", `, c) }), ", "), Site: file + ":" + strconv.Itoa(i+1)}}
		if x := itsMethod.FindStringSubmatch(m[2]); x != nil {
			c.methods = strings.ToUpper(x[1])
		}
		r = append(r, c)
	}
	return slices.Clip(r)
}
