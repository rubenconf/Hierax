package code

import (
	"regexp"
	"strings"
)

var (
	routerName = regexp.MustCompile(`(?i)^\$(app|routers?|routes?|r|group|klein|api|slim)$`)
	byVerb     = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "any": true, "options": true}
	aMethod    = regexp.MustCompile(`^[\w\\]+(@|::?)\w+(/[$\d/]*)?$`)
)

func (x *ownRouter) declared(i int) {
	f := x.f
	if !routerName.MatchString(f.ts[i].t) || !f.is(i+1, "->") || f.k(i+2) != 'i' || !f.is(i+3, "(") {
		return
	}
	name, ar := strings.ToLower(f.ts[i+2].t), f.parts(i+3)
	if name == "group" && len(ar) > 1 {
		if prefix, ok := f.text(ar[0]); ok {
			x.groups = append(x.groups, methodRange{ar[len(ar)-1], prefix})
		}
		return
	}
	methods := []string{strings.ToUpper(name)}
	if name == "addroute" || name == "map" || name == "match" {
		if len(ar) < 3 {
			return
		}
		methods, ar = f.texts(ar[0]), ar[1:]
		if len(methods) == 1 {
			methods = strings.Split(methods[0], "|")
		}
	} else if !byVerb[name] {
		return
	}
	if len(ar) < 2 {
		return
	}
	at, ok := f.text(ar[0])
	if !ok || strings.Contains(at, " ") {
		return
	}
	for _, g := range x.groups {
		if i >= g.a && i < g.b {
			at = joinPath(g.method, at)
		}
	}
	for _, m := range methods {
		x.handled(strings.ToUpper(m), at, i, ar[len(ar)-1])
	}
}

func (x *ownRouter) handled(method, at string, i int, handler stretch) {
	f := x.f
	class, name := "", "__invoke"
	switch text, isText := f.text(handler); {
	case f.is(handler.a, "["):
		if both := f.texts(handler); len(both) == 2 {
			class, name = both[0], both[1]
		}
	case f.is(handler.a+1, "::") && f.is(handler.a+2, "class") && f.is(handler.a+3, "."):
		method, _ := f.text(stretch{"", handler.a + 4, handler.b})
		class, name = f.resolve(f.ts[handler.a].t), strings.Trim(method, ":@")
	case isText && aMethod.MatchString(text):
		cut := strings.IndexAny(text, "@:")
		class = text[:cut]
		name, _, _ = strings.Cut(strings.TrimLeft(text[cut:], "@:"), "/")
	case isText:
		class = text
	}
	m := x.project.method(x.named(class), name)
	if m == nil {
		x.add(method, at, i, handler)
		return
	}
	x.add(method, at, i, stretch{}, x.trace.method(m, m.c))
}

func (x *ownRouter) named(class string) *cls {
	if k := x.lookup(strings.TrimPrefix(class, `\`)); k != nil || class == "" {
		return k
	}
	var found *cls
	for _, k := range x.classes {
		if strings.EqualFold(short(k.name), short(class)) {
			if found != nil {
				return nil
			}
			found = k
		}
	}
	return found
}
