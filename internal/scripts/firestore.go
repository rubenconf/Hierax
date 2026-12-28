package scripts

import (
	"regexp"
	"strings"
)

var (
	firestoreWrites = map[string]string{"addDoc": "add", "setDoc": "save", "updateDoc": "update", "deleteDoc": "delete"}
	collectionPath  = regexp.MustCompile(`^[\w-]+(/[^/]*)*$`)
)

func (x *body) collectionOf(names []string, args []span, i int) (name, verb string) {
	n := names[len(names)-1]
	if len(names) > 1 {
		if s, ok := x.f.text(args[0]); ok && n == "collection" && collectionPath.MatchString(s) {
			return onlyNames(strings.Split(s, "/")), x.verb(i, "select")
		}
		return "", ""
	}
	if n != "collection" && n != "doc" || len(args) < 2 {
		return "", ""
	}
	if s, ok := x.f.text(args[1]); !ok || !collectionPath.MatchString(s) {
		return "", ""
	}
	var path []string
	for _, a := range args[1:] {
		s, _ := x.f.text(a)
		path = append(path, strings.Split(s, "/")...)
	}
	return onlyNames(path), x.written(i)
}

func onlyNames(path []string) string {
	var r []string
	for i := 0; i < len(path); i += 2 {
		if path[i] != "" {
			r = append(r, path[i])
		}
	}
	return strings.Join(r, "/")
}

func (x *body) written(i int) string {
	f, kept := x.f, ""
	for j := i; j > x.span.a && !f.is(j, ";") && !f.is(j, "{") && !f.is(j, "}"); j-- {
		if f.is(j, "=") && f.k(j-1) == 'i' {
			kept = f.ts[j-1].t
			break
		}
	}
	for j := x.span.a; j < x.span.b; j++ {
		verb := firestoreWrites[f.ts[j].t]
		if verb == "" || !f.is(j+1, "(") {
			continue
		}
		args := f.parts(j + 1)
		if len(args) > 0 && (args[0].a <= i && i < args[0].b || args[0].b-args[0].a == 1 && kept != "" && f.is(args[0].a, kept)) {
			return verb
		}
	}
	return "select"
}
