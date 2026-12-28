package webserver

import (
	"encoding/xml"
	"io"
	"strings"
)

func (c *Config) iis(text string) {
	d := xml.NewDecoder(strings.NewReader(text))
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	where, hidden, url, conditions := "", false, "", false
	for {
		t, err := d.Token()
		if err != nil {
			return
		}
		line, _ := d.InputPos()
		if e, ends := t.(xml.EndElement); ends {
			switch strings.ToLower(e.Name.Local) {
			case "location":
				where = ""
			case "hiddensegments":
				hidden = false
			case "rule":
				url, conditions = "", false
			}
			continue
		}
		e, starts := t.(xml.StartElement)
		if !starts {
			continue
		}
		put := func(does, at, what string, covers func(string) bool) {
			c.add(place{covers: covers, rank: rankPrefix + len(at), rules: []Rule{{does, at, what, c.site(line), conditions}}})
		}
		switch strings.ToLower(e.Name.Local) {
		case "location":
			where = "/" + strings.Trim(value(e, "path"), "/")
		case "hiddensegments":
			hidden = true
		case "add":
			if s := value(e, "segment"); hidden && s != "" {
				put(Closes, "/"+s, "to everyone", func(x string) bool { return strings.Contains(x+"/", "/"+s+"/") })
			}
		case "match":
			url = value(e, "url")
		case "conditions":
			conditions = true
		case "action":
			kind, code := value(e, "type"), value(e, "statusCode")
			fits := matches(url, true)
			if kind == "AbortRequest" || kind == "CustomResponse" && refusals.MatchString(code) {
				put(Closes, url, "to everyone", func(x string) bool { return fits(strings.TrimPrefix(x, "/")) })
			}
		case "deny":
			covers, at := anywhere, "everything"
			if where != "" {
				covers, at = within(where), where
			}
			switch value(e, "users") {
			case "?":
				put(Asks, at, "an account", covers)
			case "*":
				put(Closes, at, "to everyone", covers)
			}
		}
	}
}

func value(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}
