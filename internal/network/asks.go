package network

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

var (
	isBase  = regexp.MustCompile(`(?i)\bbase_?ur[il]\b`)
	itsVerb = regexp.MustCompile(`(?i)(?:\.|->|::)(get|post|put|patch|delete|head)\w*\(\s*(?:\w+,\s*)?["'\x60]?https?:`)
)

func verbIn(line string) string {
	if m := itsVerb.FindStringSubmatch(line); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

func pathOf(address string) string {
	_, rest, _ := strings.Cut(address, "://")
	_, rest, _ = strings.Cut(rest, "/")
	rest, _, _ = strings.Cut(rest, "?")
	return "/" + rest
}

func HostOfLibrary(name string) string {
	scope, _, _ := strings.Cut(name, "/")
	root, _, _ := strings.Cut(name, ".")
	return cmp.Or(libraries[name], libraries[scope], libraries[root])
}

func (r *Reach) Asked(host, variable, library string, a Ask) {
	if host = cmp.Or(host, HostOfLibrary(library)); notInUse.MatchString(a.Site) || host == "" && variable == "" || notAPlace.MatchString(host) && !strings.HasSuffix(host, ".example") {
		return
	}
	i := slices.IndexFunc(r.Exits, func(e Exit) bool {
		return e.How != "database" && e.How != "mail" && (host != "" && e.Host == host || host == "" && e.Host == "" && e.Variable == variable)
	})
	if i < 0 {
		e := Exit{Host: host, Variable: variable, Zone: zoneOf(host), How: "request", URLs: []Target{}, Sites: []string{a.Site}}
		e.Name = e.called()
		r.Exits, i = append(r.Exits, e), len(r.Exits)
	}
	e := &r.Exits[i]
	if !slices.Contains(e.Sites, a.Site) {
		e.Sites = append(e.Sites, a.Site)
	}
	if same := slices.IndexFunc(e.Asks, func(o Ask) bool { return o.Site == a.Site }); same >= 0 && e.Asks[same].Method == "" {
		e.Asks[same] = a
	} else if !slices.Contains(e.Asks, a) {
		e.Asks = append(e.Asks, a)
	}
}
