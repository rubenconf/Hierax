package webserver

import (
	"slices"
	"strings"
)

func (c *Config) caddy(text string) {
	named := map[string][]string{}
	type level struct {
		where []string
		asks  bool
	}
	pile := []level{{}}
	for i, l := range strings.Split(text, "\n") {
		l, _, _ = strings.Cut(l, " #")
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		opens := f[len(f)-1] == "{"
		if opens {
			f = f[:len(f)-1]
		}
		if len(f) > 0 && f[0] == "}" {
			if len(pile) > 1 {
				pile = pile[:len(pile)-1]
			}
			continue
		}
		where, args := pile[len(pile)-1].where, []string{}
		if len(f) > 0 {
			args = f[1:]
		}
		if len(args) > 0 {
			switch a := args[0]; {
			case strings.HasPrefix(a, "@"):
				where, args = named[a], args[1:]
				if where == nil {
					where = []string{a}
				}
			case strings.HasPrefix(a, "/") && f[0] != "root":
				where, args = []string{a}, args[1:]
			case a == "*":
				args = args[1:]
			}
		}
		if len(f) > 1 && strings.HasPrefix(f[0], "@") {
			if at := slices.Index(f, "path"); at > 0 {
				named[f[0]] = f[at+1:]
			}
		}
		if len(f) > 0 {
			c.caddyRule(f[0], where, args, i+1)
		}
		if opens {
			pile = append(pile, level{where: where})
		}
	}
}

func (c *Config) caddyRule(name string, where, args []string, line int) {
	r := Rule{Site: c.site(line)}
	switch name {
	case "reverse_proxy", "php_fastcgi":
		r.Does, r.What = Sends, strings.Join(args, " ")
	case "basicauth", "basic_auth":
		r.Does, r.What = Asks, "a password"
	case "forward_auth":
		r.Does, r.What = Asks, "permission to "+strings.Join(args, " ")
	case "respond", "error":
		i := slices.IndexFunc(args, refusals.MatchString)
		if i < 0 {
			return
		}
		r.Does, r.What = Closes, "answers "+args[i]
	case "abort":
		r.Does, r.What = Closes, "does not answer"
	case "root":
		r.Does, r.What = Serves, strings.Join(args, " ")
	default:
		return
	}
	if len(where) == 0 {
		where = []string{"everything"}
	}
	for _, w := range where {
		r.Where = w
		p := place{covers: startsWith(w), rank: rankPrefix + len(w), rules: []Rule{r}}
		switch {
		case w == "everything":
			p.covers, p.rank = anywhere, rankServer
		case strings.HasPrefix(w, "@"):
			p.covers, p.rules[0].Maybe = func(string) bool { return false }, true
		case !strings.HasSuffix(w, "*"):
			p.covers = func(s string) bool { return s == w }
		}
		c.add(p)
	}
}
