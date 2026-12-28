package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/calls"
)

type Gate struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Site     string    `json:"site"`
	Requests []Request `json:"requests"`
}

type SignIn struct {
	Gives  []TokenUse `json:"gives"`
	Checks []TokenUse `json:"checks"`
}

type TokenUse struct {
	Who      string `json:"who"`
	Site     string `json:"site"`
	Class    string `json:"class"`
	By       string `json:"by"`
	BySite   string `json:"bySite"`
	Function string `json:"-"`
}

type Access struct {
	Gates  []Gate   `json:"gates"`
	SignIn SignIn   `json:"signIn"`
	Also   []Fact   `json:"also"`
	Draw   *Drawing `json:"drawing"`
}

const (
	gatesShown = 6
	behindAll  = 12
)

func (h *Facts) HasAccess() bool {
	return h.followed && len(h.routes) >= fewRequests || len(h.seen) >= fewRequests
}

func (h *Facts) Access() Access {
	a := Access{Gates: []Gate{}, SignIn: h.signIn(), Also: []Fact{}}
	sites := map[string]string{}
	for _, x := range h.routes {
		for _, q := range append(slices.Clone(x.Access), x.Others...) {
			sites[q.Text] = cmp.Or(sites[q.Text], q.Site)
		}
	}
	for _, q := range h.requests() {
		name, kind, site := strings.Join(q.Access, " + "), "asks", ""
		switch {
		case name != "":
			site = sites[q.Access[0]]
		case q.Open != "":
			name, kind, site = q.Open, "open", sites[q.Open]
		case q.Page:
			name, kind = "only a page", "page"
		case q.Untried:
			name, kind = "not known from outside", "unknown"
		case len(h.seen) > 0:
			name, kind = "answers without an account", "none"
		default:
			name, kind = "no access control found", "none"
		}
		i := slices.IndexFunc(a.Gates, func(g Gate) bool { return g.Name == name })
		if i < 0 {
			i = len(a.Gates)
			a.Gates = append(a.Gates, Gate{ID: "gate-" + name, Name: name, Kind: kind, Site: site})
		}
		a.Gates[i].Requests = append(a.Gates[i].Requests, q)
	}
	rank := []string{"none", "open", "unknown", "page", "asks"}
	slices.SortStableFunc(a.Gates, func(x, y Gate) int {
		return cmp.Or(slices.Index(rank, x.Kind)-slices.Index(rank, y.Kind), len(y.Requests)-len(x.Requests))
	})
	for _, q := range h.open {
		a.Also = append(a.Also, Fact{Text: q.Text, Site: q.Site})
	}
	a.Draw = h.drawAccess(a)
	return a
}

func (h *Facts) signIn() SignIn {
	r := SignIn{[]TokenUse{}, []TokenUse{}}
	if h.program == nil {
		return r
	}
	for _, id := range h.order {
		t, is := h.program.startups[id]
		if !is || t.Kind != "guard" && t.Kind != "request" {
			continue
		}
		var by *calls.Function
		for f := range follow(t.F) {
			if f.Token == map[string]string{"guard": "checks", "request": "gives"}[t.Kind] && (by == nil || f.TokenSite < by.TokenSite) {
				by = f
			}
		}
		if by == nil {
			continue
		}
		u := TokenUse{Who: t.Text, Site: t.F.Site, Class: t.F.Owner, By: by.Title(), BySite: by.TokenSite, Function: by.Owner}
		if t.Kind == "guard" {
			u.Who = t.F.Owner
			r.Checks = append(r.Checks, u)
		} else {
			r.Gives = append(r.Gives, u)
		}
	}
	return r
}

func (h *Facts) drawAccess(a Access) *Drawing {
	d := &Drawing{Title: h.name, Journeys: []Journey{}, Missing: []Fact{}}
	column := map[string]int{}
	add := func(kind, id, name string, at int, parts ...string) {
		if _, is := column[id]; is {
			return
		}
		column[id] = at
		d.add(kind, id, limit(name, 30), name)
		d.Nodes[len(d.Nodes)-1].Parts = append([]string{}, parts...)
	}
	line := func(from, to, carries, text, site string, seen bool) {
		d.line(from, to, Request{Text: text, Site: site}, carries)
		for i := range d.Flows {
			if d.Flows[i].From == from && d.Flows[i].To == to {
				d.Flows[i].Seen = seen
			}
		}
	}
	add("screen", "asker", "Whoever asks", 0)
	for _, c := range a.SignIn.Checks {
		add("backend", "guard-"+c.Class, c.Class, 1, "checks the token")
		line("asker", "guard-"+c.Class, "token", c.Who, c.Site, true)
	}
	gates := a.Gates[:min(gatesShown, len(a.Gates))]
	room := max(1, behindAll/max(1, len(gates)))
	for _, g := range gates {
		kind := map[string]string{"asks": "background", "none": "external", "open": "external", "unknown": "external", "page": "screen"}[g.Kind]
		add(kind, g.ID, g.Name, 2, plural(len(g.Requests), "request"))
		if g.Kind == "asks" && len(a.SignIn.Checks) > 0 {
			for _, c := range a.SignIn.Checks {
				line("guard-"+c.Class, g.ID, "", c.Who, c.Site, false)
			}
		} else {
			line("asker", g.ID, "", g.Name, g.Site, true)
		}
		pieces := h.byStart(g.Requests)
		for i, rs := range pieces {
			if i == room-1 && len(pieces) > room {
				rs = slices.Concat(pieces[i:]...)
			}
			area := areaOf(rs)
			n := h.pieceOf(area)
			n.ID, n.Parts = g.ID+" "+area.ID, slices.DeleteFunc(n.Parts, func(p string) bool { return p[0] == '-' })
			if i == room-1 && len(pieces) > room {
				n.Name = fmt.Sprintf("%d more", len(pieces)-i)
			}
			column[n.ID] = 3
			d.Nodes = append(d.Nodes, n)
			line(g.ID, n.ID, "", g.Name, g.Site, true)
			for _, u := range a.SignIn.Gives {
				if slices.ContainsFunc(rs, func(q Request) bool { return q.Text == u.Who }) {
					add("backend", "token-"+u.Function, u.Function, 4, "gives the token")
					line(n.ID, "token-"+u.Function, "gives a token", u.By, u.BySite, true)
				}
			}
			if i == room-1 {
				break
			}
		}
	}
	if left := len(a.Gates) - len(gates); left > 0 {
		d.Note = plural(left, "kind") + " of access not drawn: see the list."
	}
	d.standIn(column, 2.6)
	d.noNulls()
	return d
}

func (h *Facts) byStart(rs []Request) [][]Request {
	groups := split(rs)
	slices.SortStableFunc(groups, func(a, b []Request) int { return len(b) - len(a) })
	return groups
}

func (d *Drawing) standIn(column map[string]int, deep float64) {
	const tall = 4
	in := map[int][]int{}
	for i, n := range d.Nodes {
		in[column[n.ID]] = append(in[column[n.ID]], i)
	}
	at := 0
	for c := range 5 {
		for i, n := range in[c] {
			here := min(tall, len(in[c])-i/tall*tall)
			d.Nodes[n].Place = &Place{Column: at + i/tall, Row: deep * (float64(i%tall) + float64(tall-here)/2)}
		}
		if len(in[c]) > 0 {
			at += 1 + (len(in[c])-1)/tall
		}
	}
}

func (h *Facts) AccessText() string {
	const most = 40
	a, b := h.Access(), strings.Builder{}
	if len(h.seen) > 0 {
		b.WriteString("ACCESS: what the server answered to a GET without an account. The rest was not tried, because it could change something\n")
	} else {
		b.WriteString("ACCESS: what is asked for before answering, according to the code\n")
	}
	for _, g := range a.Gates {
		fmt.Fprintf(&b, "- %s: %s", g.Name, plural(len(g.Requests), "request"))
		if g.Kind == "open" {
			b.WriteString(", open on purpose")
		}
		if g.Site != "" {
			fmt.Fprintf(&b, " (%s)", g.Site)
		}
		var names []string
		for _, q := range g.Requests {
			names = append(names, q.Text)
		}
		fmt.Fprintf(&b, "\n  %s\n", firstOf(names, most))
	}
	for _, f := range a.Also {
		fmt.Fprintf(&b, "- open too, and answered by the framework or a library: %s (%s)\n", f.Text, f.Site)
	}
	for _, u := range a.SignIn.Gives {
		fmt.Fprintf(&b, "- gives a token: %s, in %s (%s)\n", u.Who, u.By, u.BySite)
	}
	for _, u := range a.SignIn.Checks {
		fmt.Fprintf(&b, "- checks the token: %s (%s), with %s (%s). That it goes before the requests is [inferred]: the framework joins them\n", u.Who, u.Site, u.By, u.BySite)
	}
	if len(h.seen) == 0 && len(a.SignIn.Gives)+len(a.SignIn.Checks) == 0 {
		b.WriteString("- who gives or checks a token was not found. It may work in another way: sessions, a library or another program\n")
	}
	return b.String()
}
