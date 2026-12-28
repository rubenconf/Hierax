package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type project struct {
	tables map[string]*table
	unsure bool
}

type table struct {
	site     string
	secured  bool
	revoked  bool
	policies []policy
}

type policy struct {
	name, verb, site string
	roles            []string
	narrows          bool
	using, check     bool
}

const (
	word  = `(?:"[^"]+"|\w+)`
	named = `(` + word + `(?:\s*\.\s*` + word + `)?)`
)

var (
	creates   = regexp.MustCompile(`(?is)^\s*create\s+table\s+(?:if\s+not\s+exists\s+)?` + named)
	drops     = regexp.MustCompile(`(?is)^\s*drop\s+table\s+(?:if\s+exists\s+)?` + named)
	secures   = regexp.MustCompile(`(?is)^\s*alter\s+table\s+(?:if\s+exists\s+)?(?:only\s+)?` + named + `\s+(enable|disable|force)\s+row\s+level\s+security`)
	adds      = regexp.MustCompile(`(?is)^\s*create\s+policy\s+(` + word + `)\s+on\s+` + named + `(.*)$`)
	alters    = regexp.MustCompile(`(?is)^\s*alter\s+policy\b`)
	removes   = regexp.MustCompile(`(?is)^\s*drop\s+policy\s+(?:if\s+exists\s+)?(` + word + `)\s+on\s+` + named)
	revokes   = regexp.MustCompile(`(?is)^\s*revoke\s+all\b.*?\bon\s+(?:table\s+)?` + named + `\s+from\b.*\banon\b`)
	its       = regexp.MustCompile(`(?is)\bfor\s+(all|select|insert|update|delete)\b`)
	itsRoles  = regexp.MustCompile(`(?is)\bto\s+(` + word + `(?:\s*,\s*` + word + `)*)`)
	usesTrue  = regexp.MustCompile(`(?is)\busing\s*\(\s*\(?\s*true\s*\)?\s*\)`)
	checkTrue = regexp.MustCompile(`(?is)\bwith\s+check\s*\(\s*\(?\s*true\s*\)?\s*\)`)
	hasCheck  = regexp.MustCompile(`(?is)\bwith\s+check\b`)
	restricts = regexp.MustCompile(`(?is)\bas\s+restrictive\b`)
	anySecure = regexp.MustCompile(`(?i)enable\s+row\s+level\s+security`)
)

func (p *project) file(path, text string) {
	clean, line := blank(text, comment, literal), 1
	if len(anySecure.FindAllString(clean, -1)) < len(anySecure.FindAllString(blank(text, comment), -1)) {
		p.unsure = true
	}
	for _, s := range strings.SplitAfter(clean, ";") {
		start := len(s) - len(strings.TrimLeft(s, " \t\r\n"))
		p.statement(s, fmt.Sprintf("%s:%d", path, line+strings.Count(s[:start], "\n")))
		line += strings.Count(s, "\n")
	}
}

func (p *project) statement(s, site string) {
	if m := creates.FindStringSubmatch(s); m != nil {
		if t := reached(m[1]); t != "" && p.tables[t] == nil {
			p.tables[t] = &table{site: site}
		}
	} else if m := drops.FindStringSubmatch(s); m != nil {
		delete(p.tables, reached(m[1]))
	} else if m := revokes.FindStringSubmatch(s); m != nil && p.tables[reached(m[1])] != nil {
		p.tables[reached(m[1])].revoked = true
	} else if m := secures.FindStringSubmatch(s); m != nil && p.tables[reached(m[1])] != nil && !strings.EqualFold(m[2], "force") {
		p.tables[reached(m[1])].secured = strings.EqualFold(m[2], "enable")
	} else if m := adds.FindStringSubmatch(s); m != nil && p.tables[reached(m[2])] != nil {
		t := p.tables[reached(m[2])]
		t.policies = append(t.policies, newPolicy(m[1], m[3], site))
	} else if m := removes.FindStringSubmatch(s); m != nil && p.tables[reached(m[2])] != nil {
		t := p.tables[reached(m[2])]
		t.policies = slices.DeleteFunc(t.policies, func(x policy) bool { return x.name == plain(m[1]) })
	} else if alters.MatchString(s) {
		p.unsure = true
	}
}

func newPolicy(name, rest, site string) policy {
	r := policy{name: plain(name), verb: "all", site: site, narrows: restricts.MatchString(rest), using: usesTrue.MatchString(rest), check: checkTrue.MatchString(rest)}
	if !hasCheck.MatchString(rest) {
		r.check = r.using
	}
	if m := its.FindStringSubmatch(rest); m != nil {
		r.verb = strings.ToLower(m[1])
	}
	if m := itsRoles.FindStringSubmatch(rest); m != nil {
		for _, x := range strings.Split(m[1], ",") {
			r.roles = append(r.roles, plain(strings.TrimSpace(x)))
		}
	}
	return r
}

var verbs = []struct{ sql, says string }{{"select", "read"}, {"insert", "add"}, {"update", "change"}, {"delete", "delete"}}

func (p *project) result() (r []Table) {
	for name, t := range p.tables {
		x := Table{Name: name, Of: "Supabase", Rows: "rows", Site: t.site, Secured: t.secured, Anyone: []string{}, SignedIn: []string{}}
		if !t.secured && (p.unsure || t.revoked) {
			continue
		}
		for _, v := range verbs {
			anyone, site := t.lets(v.sql, "", "public", "anon")
			signedIn, other := t.lets(v.sql, "authenticated")
			if anyone && !t.revoked {
				x.Anyone = append(x.Anyone, v.says)
			} else if signedIn {
				x.SignedIn, site = append(x.SignedIn, v.says), other
			}
			if site != "" && x.Site == t.site {
				x.Site = site
			}
		}
		r = append(r, x)
	}
	return r
}

func (t *table) lets(verb string, roles ...string) (bool, string) {
	if !t.secured {
		return true, ""
	}
	open, site := false, ""
	for _, x := range t.policies {
		if x.verb != "all" && x.verb != verb {
			continue
		}
		if x.narrows {
			return false, ""
		}
		all := map[string]bool{"select": x.using, "delete": x.using, "insert": x.check, "update": x.using && x.check}[verb]
		mine := len(x.roles) == 0 && slices.Contains(roles, "") || slices.ContainsFunc(x.roles, func(o string) bool { return slices.Contains(roles, o) })
		if all && mine && !open {
			open, site = true, x.site
		}
	}
	return open, site
}

func reached(name string) string {
	schema, table, more := strings.Cut(name, ".")
	if !more {
		return plain(name)
	}
	if plain(strings.TrimSpace(schema)) != "public" {
		return ""
	}
	return plain(strings.TrimSpace(table))
}

func plain(s string) string {
	if strings.HasPrefix(s, `"`) {
		return strings.Trim(s, `"`)
	}
	return strings.ToLower(s)
}
