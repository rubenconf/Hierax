package webserver

import (
	"path"
	"regexp"
	"strings"
)

type section struct {
	name   string
	where  string
	covers func(string) bool
	files  bool
	line   int

	closes, asks, some bool
	rules              []Rule
}

var (
	opensSection  = regexp.MustCompile(`^<(\w+)\s*([^>]*)>`)
	closesSection = regexp.MustCompile(`^</(\w+)`)
	refusalFlags  = regexp.MustCompile(`(?i)(^|[\[,])(F|G|R=40[34])([,\]]|$)`)
	noCase        = regexp.MustCompile(`(?i)[\[,]NC[,\]]`)
	proxied       = regexp.MustCompile(`(?i)[\[,]P[,\]]`)
)

func (c *Config) apache(text, folder string, inFolder bool) {
	if folder == "." {
		folder = ""
	}
	below := func(name string) (string, bool) {
		if folder == "" {
			return name, true
		}
		return strings.CutPrefix(name, folder+"/")
	}
	whole := section{where: "everything", covers: anywhere}
	if inFolder {
		whole = section{where: "/" + folder, covers: func(s string) bool { _, in := below(s); return in }, files: true}
	}
	pile, conditions := []section{whole}, false
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' {
			continue
		}
		top := &pile[len(pile)-1]
		if m := opensSection.FindStringSubmatch(l); m != nil {
			pile = append(pile, c.section(*top, strings.ToLower(m[1]), strings.Trim(m[2], `" `), inFolder, i+1, below))
			continue
		}
		if closesSection.MatchString(l) {
			if len(pile) > 1 {
				c.leave(pile[len(pile)-1], &pile[len(pile)-2])
				pile = pile[:len(pile)-1]
			}
			continue
		}
		f := fieldsOf(l)
		switch name := strings.ToLower(f[0]); {
		case name == "rewritecond":
			conditions = true
			continue
		case name == "rewriterule" && len(f) > 2:
			c.rewrites(f, *top, inFolder, conditions, i+1, below)
			conditions = false
		case name == "redirectmatch" && len(f) > 2 && refusals.MatchString(f[1]):
			c.add(place{covers: matches(f[2], false), rank: rankRegexp, rules: []Rule{{Closes, f[2], "answers " + f[1], c.site(i + 1), false}}})
		case name == "proxypass" && len(f) > 2 && f[2] != "!":
			c.add(place{covers: startsWith(f[1]), rank: rankPrefix, rules: []Rule{{Sends, f[1], f[2], c.site(i + 1), false}}})
		case name == "documentroot" && len(f) > 1:
			c.Rules = append(c.Rules, Rule{Serves, "everything", f[1], c.site(i + 1), false})
		default:
			top.obeys(strings.ToLower(strings.Join(f, " ")), i+1)
		}
	}
	for len(pile) > 1 {
		c.leave(pile[len(pile)-1], &pile[len(pile)-2])
		pile = pile[:len(pile)-1]
	}
	c.leave(pile[0], nil)
}

func (s *section) obeys(l string, line int) {
	switch {
	case l == "require all denied" || l == "deny from all":
		s.closes, s.line = true, line
	case strings.HasPrefix(l, "require valid-user") || strings.HasPrefix(l, "require user ") || strings.HasPrefix(l, "require group "):
		s.asks, s.line = true, line
	case strings.HasPrefix(l, "require ip ") || strings.HasPrefix(l, "require host ") || strings.HasPrefix(l, "require local") ||
		strings.HasPrefix(l, "allow from ") && l != "allow from all":
		s.some, s.line = true, line
	case l == "require all granted" || l == "allow from all":
		s.closes = false
	}
}

func (c *Config) section(above section, name, what string, inFolder bool, line int, below func(string) (string, bool)) section {
	s := section{name: name, where: what, covers: above.covers, files: above.files}
	pattern, isPattern := strings.CutPrefix(what, "~")
	pattern = strings.Trim(pattern, `" `)
	switch name {
	case "files", "filesmatch":
		fits := func(s string) bool { ok, _ := path.Match(what, s); return ok }
		if name == "filesmatch" || isPattern {
			fits = matches(pattern, false)
		}
		s.covers = func(x string) bool { return above.covers(x) && fits(path.Base(x)) }
	case "location":
		s.covers = within(what)
		if isPattern {
			s.covers = matches(pattern, false)
		}
	case "locationmatch":
		s.covers = matches(what, false)
	case "directory", "directorymatch":
		s.covers, s.files = func(string) bool { return false }, true
	case "limit", "limitexcept", "if":
		s.name = "maybe"
	default:
		s.name, s.where = "", above.where
	}
	return s
}

func (c *Config) leave(s section, above *section) {
	if s.name == "" && above != nil {
		if s.closes || s.asks || s.some {
			above.closes, above.asks, above.some, above.line = s.closes, s.asks, s.some, s.line
		}
		return
	}
	r := Rule{Where: s.where, Site: c.site(s.line), Maybe: s.name == "maybe"}
	switch {
	case s.some:
		r.Does, r.What = Asks, "to come from some addresses"
	case s.asks:
		r.Does, r.What = Asks, "a password"
	case s.closes:
		r.Does, r.What = Closes, "to everyone"
	default:
		return
	}
	c.add(place{covers: s.covers, files: s.files, rank: rankPrefix + len(s.where), rules: []Rule{r}})
}

func (c *Config) rewrites(f []string, in section, inFolder, conditions bool, line int, below func(string) (string, bool)) {
	flags := ""
	if len(f) > 3 {
		flags = f[3]
	}
	fits := matches(f[1], noCase.MatchString(flags))
	p := place{covers: fits, rank: rankRegexp - line}
	if inFolder {
		p.files, p.covers = true, func(s string) bool { rest, in := below(s); return in && fits(rest) }
	}
	switch {
	case f[2] == "-" && refusalFlags.MatchString(flags):
		p.rules = []Rule{{Closes, f[1], "to everyone", c.site(line), conditions}}
	case proxied.MatchString(flags):
		p.rules = []Rule{{Sends, f[1], f[2], c.site(line), conditions}}
	default:
		return
	}
	c.add(p)
}

func fieldsOf(l string) (r []string) {
	for _, w := range words(strings.NewReplacer("{", "\x01", "}", "\x02", ";", "\x03", "#", "\x04").Replace(l)) {
		r = append(r, strings.NewReplacer("\x01", "{", "\x02", "}", "\x03", ";", "\x04", "#").Replace(w.text))
	}
	return r
}
