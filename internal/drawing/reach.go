package drawing

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

const waysShown = 8

type way struct {
	requests []Request
	carries  string
	ends     map[string]string
}

type end struct {
	names   []string
	verbs   map[int]string
	columns []string
	service bool
}

type reach struct {
	*Drawing
	column map[string]int
	kind   string
}

func (h *Facts) drawReach(can []Can, rs []Request, system *Drawing, account bool) *Drawing {
	can = slices.DeleteFunc(slices.Clone(can), func(c Can) bool { return c.Kind == "usual" })
	if len(can) == 0 {
		return nil
	}
	b := reach{Drawing: &Drawing{Title: h.name, Journeys: []Journey{}, Missing: []Fact{}}, column: map[string]int{}, kind: kindOpen}
	who := "Whoever connects"
	if account {
		who, b.kind = "Anyone with an account", "enter"
	}
	b.piece(Node{ID: "outside", Kind: "screen", Name: who}, 0)
	all := waysOf(can, rs)
	shown := all[:min(waysShown, len(all))]
	for _, w := range shown {
		b.way(h, w)
	}
	for _, e := range endsOf(shown) {
		b.end(shown, e)
	}
	for _, c := range can {
		if len(c.Requests) == 0 {
			b.straight(c, system)
		}
	}
	if n := len(all) - len(shown); n > 0 {
		b.Note = "Not drawn: " + plural(n, "more way") + " in, see the list."
	}
	b.standIn(b.column, 3.6)
	b.noNulls()
	return b.Drawing
}

func waysOf(can []Can, rs []Request) (r []way) {
	for _, c := range can {
		for _, q := range rs {
			if !slices.Contains(c.Requests, q.Text) {
				continue
			}
			w := way{[]Request{q}, carriesOf(c), endsFrom(q)}
			i := slices.IndexFunc(r, func(o way) bool { return o.carries == w.carries && maps.Equal(o.ends, w.ends) })
			if i < 0 {
				r = append(r, w)
			} else if !slices.ContainsFunc(r[i].requests, func(o Request) bool { return o.Text == q.Text }) {
				r[i].requests = append(r[i].requests, q)
			}
		}
	}
	slices.SortStableFunc(r, func(a, b way) int { return b.weight() - a.weight() })
	return r
}

func carriesOf(c Can) string {
	return map[string]string{"sure": "open", "unchecked": "no check found", "account": "any account"}[c.Kind]
}

func endsFrom(q Request) map[string]string {
	r := map[string]string{}
	for _, t := range q.Reads {
		r[t] = "reads"
	}
	for _, t := range q.Writes {
		r[t] = "writes"
	}
	for _, o := range q.Outside {
		r[o] = "asks"
	}
	return r
}

func (w way) weight() int {
	n := min(len(w.ends), 1)
	for _, verb := range w.ends {
		if verb == "writes" {
			n = 2
		}
	}
	return n
}

func (w way) id() string { return "way-" + w.requests[0].Text }

func endsOf(ways []way) (r []end) {
	verbs, columns, names := map[string]map[int]string{}, map[string][]string{}, []string{}
	for i, w := range ways {
		for _, name := range slices.Sorted(maps.Keys(w.ends)) {
			if verbs[name] == nil {
				verbs[name], names = map[int]string{}, append(names, name)
			}
			verbs[name][i] = w.ends[name]
			for _, q := range w.requests {
				for _, c := range q.Columns[name] {
					if !slices.Contains(columns[name], c) {
						columns[name] = append(columns[name], c)
					}
				}
			}
		}
	}
	for _, name := range names {
		i := slices.IndexFunc(r, func(e end) bool { return maps.Equal(e.verbs, verbs[name]) })
		if i < 0 {
			i, r = len(r), append(r, end{verbs: verbs[name], service: slices.Contains(slices.Collect(maps.Values(verbs[name])), "asks")})
		}
		r[i].names, r[i].columns = append(r[i].names, name), columns[name]
	}
	return r
}

func (b *reach) way(h *Facts, w way) {
	rs := w.requests
	n := h.pieceOf(areaOf(rs))
	n.ID = w.id()
	if len(rs) == 2 && rs[0].Path != rs[1].Path {
		n.Name = limit(rs[0].Path+", "+rs[1].Path, 30)
	} else if len(rs) > 2 {
		n.Name = plural(len(rs), "request")
	}
	if len(w.ends) == 0 {
		n.Role = "what it reaches was not found"
	}
	for _, q := range rs {
		n.Evidence = append(n.Evidence, Fact{Text: q.Text, Site: q.Site})
	}
	b.piece(n, 1)
	for _, q := range rs {
		b.arrow("outside", n.ID, q, w.carries, w.carries != "no check found")
	}
}

func (b *reach) end(ways []way, e end) {
	n := Node{ID: "table-" + e.names[0], Kind: "data", Name: limit(e.names[0], 30), Parts: e.columns}
	if len(e.names) > 1 {
		n.ID, n.Name, n.Parts = "tables-"+e.names[0], plural(len(e.names), "table"), e.names
	}
	if e.service {
		n.ID, n.Kind = "service-"+e.names[0], "external"
		n.Name = cmp.Or(map[bool]string{true: plural(len(e.names), "service")}[len(e.names) > 1], n.Name)
	}
	n.Role = limit(strings.Join(n.Parts, ", "), 34)
	for i, w := range ways {
		if e.verbs[i] == "" {
			continue
		}
		for _, q := range w.requests {
			n.Evidence = append(n.Evidence, Fact{Text: q.Text, Site: q.Site})
		}
	}
	b.piece(n, 2)
	for i, w := range ways {
		for _, q := range w.requests {
			if e.verbs[i] != "" {
				b.arrow(w.id(), n.ID, q, e.verbs[i], true)
			}
		}
	}
}

func (b *reach) straight(c Can, system *Drawing) {
	site := ""
	if len(c.sites) > 0 {
		site = c.sites[0]
	}
	put := func(n Node) {
		b.piece(n, 2)
		b.arrow("outside", n.ID, Request{Text: c.Text, Site: site}, carriesOf(c), true)
	}
	for _, id := range c.Nodes {
		if i := slices.IndexFunc(system.Nodes, func(n Node) bool { return n.ID == id }); i >= 0 {
			n := system.Nodes[i]
			put(Node{ID: n.ID, Kind: n.Kind, Shape: n.Shape, Name: cmp.Or(n.Name, n.ID), Role: n.Role})
		}
	}
	if len(c.Nodes) == 0 {
		put(Node{ID: "way-" + c.Text, Kind: "background", Name: limit(c.Text, 30)})
	}
}

func (b *reach) piece(n Node, column int) {
	if _, drawn := b.column[n.ID]; drawn {
		return
	}
	b.column[n.ID] = column
	n.Weight, n.Refs = 1, []string{}
	if n.Parts == nil {
		n.Parts = []string{}
	}
	if n.Evidence == nil {
		n.Evidence = []Fact{}
	}
	b.Nodes = append(b.Nodes, n)
}

func (b *reach) arrow(from, to string, q Request, carries string, seen bool) {
	b.line(from, to, q, carries)
	for i := range b.Flows {
		if f := &b.Flows[i]; f.From == from && f.To == to {
			f.Kind, f.Seen = b.kind, seen
		}
	}
}
