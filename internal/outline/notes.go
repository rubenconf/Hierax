package outline

import (
	"regexp"
	"slices"
	"strings"
)

type Note struct {
	Text, Site string
	Inferred   bool
}

type note struct {
	name string
	at   int
	args span
}

var (
	aNote     = regexp.MustCompile(`@(?:\w+\.)*(\w+)|\[\s*(?:\w+\s*:\s*)?([A-Z]\w*)|,\s*([A-Z]\w*)\s*[(\]]|#\[\s*(?:\w+::)*(\w+)`)
	itsKey    = regexp.MustCompile(`(\w+)\s*[=:]\s*(?:arrayOf\s*\(|[\[{(])?\s*(?:"[^"]*"\s*,\s*)*"$`)
	isCheck   = regexp.MustCompile(`(?i)auth|guard|protect|login|logged|session|permission|role|admin|jwt|token|verif|acl|allowed|current_?user|signed|staff|superuser|owner|api_?key|secured|claims|sign_?in|access|perm|writer|reader`)
	noCheck   = regexp.MustCompile(`(?i)^opt|^(\w+\.)?bind\b|\ballow[^e]|size|rate_?limit|throttl|captcha|optional|maybe|guest|anonymous|public|permitall|refresh|csrf|exempt|principal|authorship|author\b|authors\b|\(false\)|enabled$|stopping anyone$|under a condition$|only for some$`)
	enforces  = regexp.MustCompile(`^(PreAuthorize|PostAuthorize|Secured|RolesAllowed|DenyAll|Authorize|Authenticated|RequiresRoles|RequiresPermissions|RequiresAuthentication|RequiresUser|SaCheckLogin|SaCheckRole|SaCheckPermission)$`)
	lets      = regexp.MustCompile(`^(PermitAll|AllowAnonymous)$`)
	aRule     = regexp.MustCompile(`\b(antMatchers|requestMatchers|mvcMatchers|pathMatchers|regexMatchers|anyRequest|anyExchange)\s*\(`)
	hisRule   = regexp.MustCompile(`^\s*\.\s*(permitAll|authenticated|denyAll|fullyAuthenticated|anonymous|access|has\w+)\s*\(`)
	itsMethod = regexp.MustCompile(`HttpMethod\s*\.\s*(\w+)`)
	refuses   = regexp.MustCompile(`^(can|check|ensure|require|authorize|verify|assert|has|is)_?[A-Z_a-z]*(Access|Permission|Role|Admin|Owner|Allowed|Authori[sz]\w*|Write|Edit|Delete|Read|Manage)\w*$|^(can|check|ensure|require|authorize|verify|assert|has|is)_(\w+_)?(access|permissions?|role|admin|owner|allowed|authori[sz]\w*|mod|moderator)(_\w+)?$`)
)

func (s *source) notes(x span) (r []note) {
	for _, m := range aNote.FindAllStringSubmatchIndex(s.cut(x.a, x.b), -1) {
		for g := 2; g < len(m); g += 2 {
			if m[g] < 0 {
				continue
			}
			n := note{name: s.cut(x.a+m[g], x.a+m[g+1]), at: x.a + m[g]}
			if o := x.a + m[g+1]; s.at(o, "(") {
				n.args = span{o + 1, s.closes(o)}
			}
			r = append(r, n)
		}
	}
	return r
}

func (n note) texts(s *source, keys ...string) (r []string) {
	for _, t := range s.textsIn(n.args) {
		key := ""
		if m := itsKey.FindStringSubmatch(s.raw(n.args.a, t.a)); m != nil {
			key = m[1]
		}
		if slices.Contains(keys, key) {
			r = append(r, s.str(t))
		}
	}
	return r
}

func (n note) String(s *source) string {
	if n.args.b > n.args.a {
		return n.name + "(" + strings.Join(strings.Fields(s.raw(n.args.a, n.args.b)), " ") + ")"
	}
	return n.name
}

type rule struct {
	method, says, site, written string
	path                        *regexp.Regexp
	controllers                 bool
}

func (p *project) rules() (r []rule) {
	for _, s := range p.files {
		if s.ext == ".cs" {
			r = append(r, s.forAll()...)
		}
		if !strings.Contains(s.bare, "Matchers") && !strings.Contains(s.bare, "anyRequest") && !strings.Contains(s.bare, "anyExchange") {
			continue
		}
		for _, m := range aRule.FindAllStringIndex(s.bare, -1) {
			end := s.closes(m[1] - 1)
			h := hisRule.FindStringSubmatchIndex(s.cut(min(end+1, len(s.bare)), len(s.bare)))
			if h == nil {
				continue
			}
			open := end + h[1]
			says := s.cut(end+1+h[2], end+1+h[3]) + "(" + s.raw(open+1, s.closes(open)) + ")"
			method := ""
			if x := itsMethod.FindStringSubmatch(s.cut(m[1], end)); x != nil {
				method = x[1]
			}
			r = append(r, rule{site: s.site(end + h[2] + 1), method: "-"})
			texts := s.textsIn(span{m[1], end})
			if len(texts) == 0 {
				r = append(r, rule{method: method, says: says, site: s.site(m[0])})
			}
			for _, t := range texts {
				r = append(r, rule{method: method, says: says, site: s.site(t.a), written: s.str(t), path: pattern(s.str(t))})
			}
		}
	}
	return r
}

var piece = regexp.MustCompile(`/\*\*|\*\*|\*|\{[^}]*\}|/|[^*{/]+`)

func pattern(s string) *regexp.Regexp {
	x := piece.ReplaceAllStringFunc(s, func(t string) string {
		switch {
		case t == "/**":
			return "(/.*)?"
		case t == "**":
			return ".*"
		case t == "*" || t[0] == '{':
			return "[^/]*"
		}
		return regexp.QuoteMeta(t)
	})
	return regexp.MustCompile("^" + x + "/?$")
}

func checked(notes []Note) (access, others []Note) {
	for _, n := range notes {
		if isCheck.MatchString(n.Text) && !noCheck.MatchString(n.Text) || strings.HasPrefix(n.Text, "deny") || strings.HasPrefix(n.Text, "has") {
			access = append(access, n)
		} else {
			others = append(others, n)
		}
	}
	return access, others
}
