package drawing

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/docs"
	"hierax/internal/mcp"
	"hierax/internal/network"
	"hierax/internal/scripts"
	"hierax/internal/web"
)

type Connection struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Kind  string        `json:"kind"`
	Says  []string      `json:"says"`
	Asks  []network.Ask `json:"asks"`
	Sites []string      `json:"sites"`
	Near  []Near        `json:"near"`
	Host  string        `json:"host"`
	Runs  string        `json:"runs"`
	Docs  *docs.Use     `json:"docs"`
}

type Near struct {
	Request string   `json:"request"`
	Site    string   `json:"site"`
	Reads   []string `json:"reads"`
}

var (
	ownWords = regexp.MustCompile(`^(VITE|NEXT|PUBLIC|REACT|NUXT|EXPO|NG|APP|API|BASE|BACKEND|FRONTEND|SERVER|CLIENT|SITE|WEB|HOST|HOSTNAME|URL|URI|ORIGIN|ENDPOINT|PORT|INTERNAL|SERVICE|DOMAIN|ROOT|PATH|HTTP|HTTPS|WS|PREFIX|V\d)$`)
	aSetting = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)+$`)
	noPieces = regexp.MustCompile(`^(database|what the page loads|opens the browser)$`)
)

func isOwnSetting(variable string) bool {
	return !slices.ContainsFunc(strings.Split(variable, "_"), func(w string) bool { return !ownWords.MatchString(w) })
}

func isOutside(e network.Exit) bool {
	return len(e.Sites) > 0 && (e.Zone == "internet" || e.Zone == "unknown" && aSetting.MatchString(e.Variable) && !noPieces.MatchString(e.How) && !isOwnSetting(e.Variable))
}

func (h *Facts) Connections(reach *network.Reach, others []web.Other) []Connection {
	list := []Connection{}
	if reach != nil {
		for _, e := range reach.Exits {
			if e.Quiet() || e.Zone == "computer" || h.isMCP(e.Host) {
				continue
			}
			c := Connection{ID: "exit-" + e.Name, Name: e.Name, Kind: kindOfExit(e), Says: []string{e.How}, Asks: e.Asks, Sites: e.Sites, Host: e.Host}
			if e.Variable != "" {
				c.Says = append(c.Says, "its address is in "+e.Variable)
			}
			list = addConnection(list, c)
		}
		for _, u := range reach.Loose {
			list = addConnection(list, Connection{Name: u.URL, Kind: "address", Says: []string{"no call to it was found"}, Sites: []string{u.Site}})
		}
	}
	for _, o := range others {
		if o.How != web.Links {
			kind := map[web.How]string{web.Asks: "api", web.Loads: "loads"}[o.How]
			list = addConnection(list, Connection{ID: "exit-" + o.Host, Name: o.Host, Kind: cmp.Or(kind, "other"), Says: []string{o.How.String()}, Asks: o.Asks, Sites: []string{o.SeenIn}, Host: o.Host})
		}
	}
	for _, s := range h.mcp {
		list = append(list, ofServer(s))
	}
	for i := range list {
		c := &list[i]
		c.Asks, c.Near = append([]network.Ask{}, c.Asks...), h.near(c.Name, c.Kind)
	}
	return list
}

func (h *Facts) near(name, kind string) []Near {
	r := []Near{}
	if kind == "mcp" {
		name = scripts.ServerPrefix + name
	}
	for _, q := range h.requests() {
		if slices.Contains(q.Outside, name) {
			r = append(r, Near{q.Text, q.Site, append([]string{}, q.Reads...)})
		}
	}
	return r
}

func addConnection(list []Connection, c Connection) []Connection {
	i := slices.IndexFunc(list, func(o Connection) bool { return o.Name == c.Name })
	if i < 0 {
		return append(list, c)
	}
	o := &list[i]
	if c.Kind == "api" {
		o.Kind = c.Kind
	}
	for _, s := range c.Says {
		if !slices.Contains(o.Says, s) {
			o.Says = append(o.Says, s)
		}
	}
	o.Asks, o.Sites = slices.Concat(o.Asks, c.Asks), slices.Concat(o.Sites, c.Sites)
	return list
}

func kindOfExit(e network.Exit) string {
	switch {
	case e.How == "database" || e.How == "mail":
		return e.How
	case e.How == "what the page loads" || e.How == "opens the browser":
		return "loads"
	case isOutside(e):
		return "api"
	}
	return "other"
}

func ofServer(s mcp.Server) Connection {
	c := Connection{ID: "mcp-" + s.Name, Name: s.Name, Kind: "mcp", Says: append([]string{s.Where()}, serverParts(s)...), Sites: []string{s.Site}, Runs: s.Runs}
	for _, a := range s.Calls {
		c.Asks = append(c.Asks, network.Ask{Method: scripts.Tool, Path: a.Tool, Site: a.Site, Sends: a.Sends})
	}
	if len(s.Opens) > 0 {
		c.Says = append(c.Says, "it can open "+strings.Join(s.Opens, ", "))
	}
	if len(s.Written) > 0 {
		c.Says = append(c.Says, "the value of "+strings.Join(s.Written, ", ")+" is written in the file")
	}
	if s.Assistant {
		c.ID, c.Kind = "", "assistant"
	}
	return c
}

func askText(a network.Ask) string {
	text := strings.TrimSpace(a.Method + " " + a.Path)
	if a.Sends != "" {
		text += ", sends " + a.Sends
	}
	if a.Keys != "" {
		text += ", signs in with " + a.Keys
	}
	return text
}

func asksText(e network.Exit) string {
	var b strings.Builder
	for _, u := range e.URLs {
		if !slices.ContainsFunc(e.Asks, func(a network.Ask) bool { return a.Site == u.Site && a.Method != "" }) {
			fmt.Fprintf(&b, "  - %s (%s)\n", u.URL, u.Site)
		}
	}
	for _, a := range e.Asks {
		if a.Method != "" || !strings.HasPrefix(a.Path, "/") {
			fmt.Fprintf(&b, "  - %s (%s)\n", askText(a), a.Site)
		}
	}
	return b.String()
}
