package webserver

import (
	"regexp"
	"strings"
)

type directive struct {
	name   string
	args   []string
	line   int
	inside []directive
}

var refusals = regexp.MustCompile(`^(401|403|404|410|444)$`)

const (
	rankServer = iota
	rankPrefix = 1000
	rankRegexp = 100000
	rankFirm   = 200000
	rankExact  = 300000
)

func (c *Config) nginx(text string) {
	list, _ := directives(words(text), 0)
	var servers func([]directive)
	servers = func(list []directive) {
		found := false
		for _, d := range list {
			switch d.name {
			case "http", "stream":
				servers(d.inside)
				found = true
			case "server":
				c.server(d.inside)
				found = true
			}
		}
		if !found {
			c.server(list)
		}
	}
	servers(list)
}

func (c *Config) server(list []directive) {
	own := c.does(list, "everything", nil)
	c.add(place{covers: anywhere, rank: rankServer, rules: own})
	c.locations(list, own)
}

func (c *Config) locations(list []directive, above []Rule) {
	for i, d := range list {
		if d.name != "location" || len(d.args) == 0 {
			continue
		}
		where := d.args[len(d.args)-1]
		p := place{covers: startsWith(where), rank: rankPrefix + len(where)}
		if len(d.args) > 1 {
			switch d.args[0] {
			case "=":
				p.covers, p.rank = func(s string) bool { return s == where }, rankExact
			case "^~":
				p.rank = rankFirm + len(where)
			case "~", "~*":
				p.covers, p.rank = matches(where, d.args[0] == "~*"), rankRegexp-i
			}
		}
		own := c.does(d.inside, where, above)
		p.rules = own
		c.add(p)
		if len(own) == 0 && !turnsOff(d.inside) {
			own = asked(above)
			c.places[len(c.places)-1].rules = own
		}
		c.locations(d.inside, own)
	}
}

func asked(rules []Rule) (r []Rule) {
	for _, x := range rules {
		if x.Does == Asks || x.Does == Closes {
			r = append(r, x)
		}
	}
	return r
}

func turnsOff(list []directive) bool {
	for _, d := range list {
		if (d.name == "auth_basic" || d.name == "auth_request") && len(d.args) > 0 && d.args[0] == "off" {
			return true
		}
	}
	return false
}

func (c *Config) does(list []directive, where string, above []Rule) (r []Rule) {
	allows, denies, line := false, false, 0
	put := func(does, what string, line int) {
		r = append(r, Rule{Does: does, Where: where, What: what, Site: c.site(line)})
	}
	for _, d := range list {
		if len(d.args) == 0 && d.name != "internal" {
			continue
		}
		switch d.name {
		case "allow":
			allows = allows || d.args[0] != "all"
		case "deny":
			if d.args[0] == "all" {
				denies, line = true, d.line
			}
		case "internal":
			put(Closes, "only the server itself uses it", d.line)
		case "return":
			if refusals.MatchString(d.args[0]) {
				put(Closes, "answers "+d.args[0], d.line)
			}
		case "auth_basic":
			if d.args[0] != "off" {
				put(Asks, "a password", d.line)
			}
		case "auth_request":
			if d.args[0] != "off" {
				put(Asks, "permission to "+d.args[0], d.line)
			}
		case "proxy_pass", "fastcgi_pass", "uwsgi_pass", "scgi_pass", "grpc_pass":
			put(Sends, d.args[0], d.line)
		case "root", "alias":
			put(Serves, d.args[0], d.line)
		}
	}
	if denies && allows {
		put(Asks, "to come from some addresses", line)
	} else if denies {
		put(Closes, "to everyone", line)
	}
	if len(asked(r)) == 0 && len(r) > 0 && !turnsOff(list) {
		for _, x := range asked(above) {
			x.Where = where
			r = append(r, x)
		}
	}
	return r
}

type word struct {
	text   string
	line   int
	quoted bool
}

func words(text string) (r []word) {
	line, now, on := 1, strings.Builder{}, false
	end := func() {
		if on {
			r = append(r, word{now.String(), line, false})
		}
		now.Reset()
		on = false
	}
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\n':
			end()
			line++
		case c == ' ' || c == '\t':
			end()
		case c == '#' && !on:
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
		case (c == '"' || c == '\'') && !on:
			first, from := line, i+1
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				} else if text[i] == '\n' {
					line++
				}
			}
			r = append(r, word{text[from:min(i, len(text))], first, true})
		case c == '$' && i+1 < len(text) && text[i+1] == '{':
			close := strings.IndexByte(text[i:], '}')
			if close < 0 {
				close = 1
			}
			now.WriteString(text[i : i+close+1])
			i, on = i+close, true
		case c == ';' || c == '{' || c == '}':
			end()
			r = append(r, word{string(c), line, false})
		default:
			now.WriteByte(c)
			on = true
		}
	}
	end()
	return r
}

func directives(ws []word, i int) (list []directive, next int) {
	var d directive
	for ; i < len(ws); i++ {
		w := ws[i]
		sign := !w.quoted && len(w.text) == 1
		switch {
		case sign && w.text == "}":
			return list, i
		case sign && w.text == "{":
			d.inside, i = directives(ws, i+1)
			list, d = append(list, d), directive{}
		case sign && w.text == ";":
			if d.name != "" {
				list = append(list, d)
			}
			d = directive{}
		case d.name == "":
			d.name, d.line = w.text, w.line
		default:
			d.args = append(d.args, w.text)
		}
	}
	return list, i
}
