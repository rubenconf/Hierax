package web

import (
	"path"
	"slices"
	"strings"
)

var alwaysEncrypted = []string{".dev", ".app", ".page", ".new", ".zip"}

func lacks(r *response, host string) (names []string) {
	policy := strings.ToLower(r.headers.Get("Content-Security-Policy"))
	inPage := strings.Contains(strings.ToLower(string(r.payload)), `http-equiv="content-security-policy"`)
	has := func(name string) bool { return r.headers.Get(name) != "" }
	if !has("Strict-Transport-Security") && !slices.Contains(alwaysEncrypted, path.Ext(host)) {
		names = append(names, "Strict-Transport-Security")
	}
	if policy == "" && !inPage {
		names = append(names, "Content-Security-Policy")
	}
	if !has("X-Frame-Options") && !strings.Contains(policy, "frame-ancestors") {
		names = append(names, "X-Frame-Options")
	}
	if !has("X-Content-Type-Options") {
		names = append(names, "X-Content-Type-Options")
	}
	return names
}

func foreign(x *Route, all map[string]*Route) bool {
	if x.Group != "untested" && x.Group != "no-signs" || len(x.Methods) > 0 || !slices.Equal(x.Origin, []string{"front"}) {
		return false
	}
	for up := path.Dir(x.Route); up != "/" && up != "."; up = path.Dir(up) {
		if y := all[up]; y != nil && y.State != 0 && y.Group != "no-signs" {
			return false
		}
	}
	return true
}
