package drawing

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/schema"
)

type Request struct {
	Text    string              `json:"text"`
	Method  string              `json:"method"`
	Path    string              `json:"path"`
	Site    string              `json:"site"`
	Action  string              `json:"action"`
	Access  []string            `json:"access"`
	Open    string              `json:"open"`
	Reads   []string            `json:"reads"`
	Writes  []string            `json:"writes"`
	Outside []string            `json:"outside"`
	From    []string            `json:"from"`
	Sends   []string            `json:"sends"`
	Page    bool                `json:"page"`
	Untried bool                `json:"untried"`
	Says    string              `json:"says"`
	Columns map[string][]string `json:"columns,omitempty"`

	schema.Exchange

	screen bool
}

const (
	shownAtOnce  = 16
	askersShown  = 4
	tablesShown  = 8
	outsideShown = 3
	linesShown   = 14
	fewRequests  = 2
)

func (h *Facts) HasAPI() bool { return max(len(h.routes), len(h.seen)) >= fewRequests }

func (h *Facts) requests() []Request {
	if len(h.seen) > 0 {
		return slices.Clone(h.seen)
	}
	r := make([]Request, 0, len(h.routes))
	outside := h.outsideOf()
	for _, x := range h.routes {
		q := newRequest(x.Method, x.Path)
		q.Site, q.Action, q.Page, q.Open, q.screen = x.Site, x.Action, x.Page, x.Opened(), x.Page || x.View != ""
		q.Sends = append(q.Sends, x.Sends...)
		if q.Exchange = x.Exchange; q.In == nil && len(x.Sends) > 0 {
			q.In = &schema.Shape{Kind: "object"}
			for _, n := range x.Sends {
				q.In.Fields = append(q.In.Fields, schema.Shape{Name: n})
			}
		}
		for _, a := range x.Access {
			q.Access = append(q.Access, a.Text)
		}
		for _, t := range x.Tables {
			if t.Writes {
				q.Writes = append(q.Writes, t.Table)
			} else {
				q.Reads = append(q.Reads, t.Table)
			}
			if len(t.Columns) > 0 {
				if q.Columns == nil {
					q.Columns = map[string][]string{}
				}
				q.Columns[t.Table] = t.Columns
			}
		}
		for _, u := range x.UsedFrom {
			if !slices.Contains(q.From, u.Text) && !onlyServer[path.Ext(u.Text)] {
				q.From = append(q.From, u.Text)
			}
		}
		q.Outside = append(q.Outside, outside[q.Text]...)
		for m := range strings.SplitSeq(x.Method, "|") {
			q.Method = m
			r = append(r, q)
		}
	}
	return r
}

func newRequest(method, address string) Request {
	return Request{Text: method + " " + address, Method: method, Path: address, Access: []string{}, Reads: []string{}, Writes: []string{}, Outside: []string{}, From: []string{}, Sends: []string{}}
}

func (h *Facts) Requests() []Request { return h.requests() }

func (q Request) sent() string {
	return strings.TrimSpace(q.Method + " " + strings.Join(q.Sends, " + "))
}

func (h *Facts) outsideOf() map[string][]string {
	r := map[string][]string{}
	if h.program == nil {
		return r
	}
	for _, t := range h.program.startups {
		if t.Kind != "request" {
			continue
		}
		for f := range follow(t.F) {
			if h.program.kinds[f.Owner] == "external" && !slices.Contains(r[t.Text], f.Owner) {
				r[t.Text] = append(r[t.Text], f.Owner)
			}
		}
		slices.Sort(r[t.Text])
	}
	return r
}

var onlyServer = map[string]bool{".rs": true, ".go": true, ".cs": true, ".java": true, ".kt": true, ".py": true}

var aLine = regexp.MustCompile(`:\d+$`)
var aValue = regexp.MustCompile(`^(\{.*\}|:.+|<.+>|\[.+\]|\*.*)$`)

func partsOf(address string) []string {
	parts := strings.FieldsFunc(address, func(c rune) bool { return c == '/' })
	for i, p := range parts {
		if aValue.MatchString(p) {
			parts[i] = "{}"
		}
	}
	return parts
}

func split(rs []Request) [][]Request {
	same := partsOf(rs[0].Path)
	for _, q := range rs[1:] {
		p, n := partsOf(q.Path), 0
		for n < min(len(same), len(p)) && same[n] == p[n] {
			n++
		}
		same = same[:n]
	}
	groups, order := map[string][]Request{}, []string{}
	for _, q := range rs {
		k := ""
		if p := partsOf(q.Path); len(p) > len(same) {
			k = p[len(same)]
		}
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], q)
	}
	r := [][]Request{}
	for _, k := range order {
		r = append(r, groups[k])
	}
	return r
}

func shareOut(rs []Request) (pieces [][]Request) {
	largest := func(a, b []Request) int { return cmp.Or(len(b)-len(a), cmp.Compare(a[0].Path, b[0].Path)) }
	pieces = split(rs)
	for opened := true; opened; {
		opened = false
		slices.SortStableFunc(pieces, largest)
		for i, p := range pieces {
			if in := split(p); len(in) > 1 && (len(pieces)-1+len(in) <= shownAtOnce || 2*len(p) > len(rs)) {
				pieces, opened = append(slices.Delete(pieces, i, i+1), in...), true
				break
			}
		}
	}
	return pieces
}

func areaOf(rs []Request) Area {
	a := Area{Requests: rs, Classes: []string{}, Group: len(split(rs)) > 1}
	parts := partsOf(rs[0].Path)
	if a.Group {
		n := 0
		for n < len(parts) && !slices.ContainsFunc(rs, func(q Request) bool { p := partsOf(q.Path); return len(p) <= n || p[n] != parts[n] }) {
			n++
		}
		written := strings.FieldsFunc(rs[0].Path, func(c rune) bool { return c == '/' })
		a.ID, a.Name = "under /"+strings.Join(parts[:n], "/"), "/"+strings.Join(written[:n], "/")+"/…"
		a.Name = strings.Replace(a.Name, "//", "/", 1)
		return a
	}
	a.ID, a.Name = "address /"+strings.Join(parts, "/"), rs[0].Path
	return a
}

func (h *Facts) under(id string) []Request {
	kind, address, _ := strings.Cut(id, " ")
	if kind == "rest" {
		if pieces := shareOut(h.under(address)); len(pieces) > shownAtOnce {
			return slices.Concat(pieces[shownAtOnce-1:]...)
		}
		return nil
	}
	return slices.DeleteFunc(h.requests(), func(q Request) bool {
		own := "/" + strings.Join(partsOf(q.Path), "/")
		switch kind {
		case "address":
			return own != address
		case "under":
			return address != "/" && own != address && !strings.HasPrefix(own, address+"/")
		}
		return id != ""
	})
}

func (h *Facts) API(id string) (*Drawing, []Area) {
	rs := h.under(id)
	if len(rs) == 0 {
		return nil, nil
	}
	pieces, shown := shareOut(rs), []Area{}
	rest := pieces[len(pieces):]
	if len(pieces) > shownAtOnce {
		pieces, rest = pieces[:shownAtOnce-1], pieces[shownAtOnce-1:]
	}
	for _, p := range pieces {
		shown = append(shown, areaOf(p))
	}
	slices.SortFunc(shown, func(a, b Area) int { return cmp.Compare(a.Name, b.Name) })
	if len(rest) > 0 {
		shown = append(shown, Area{ID: "rest " + id, Name: fmt.Sprintf("%d more", len(rest)), Requests: slices.Concat(rest...), Classes: []string{}, Group: true})
	}

	d := &Drawing{Title: h.name, Journeys: []Journey{}, Missing: []Fact{}}
	askers := mostUsed(shown, askersShown, func(q Request) []string { return q.From })
	tables := mostUsed(shown, tablesShown, func(q Request) []string { return append(slices.Clone(q.Writes), q.Reads...) })
	outside := mostUsed(shown, outsideShown, func(q Request) []string { return q.Outside })
	for _, f := range askers.names {
		d.Nodes = append(d.Nodes, h.pageNode(f))
	}
	for _, a := range shown {
		d.Nodes = append(d.Nodes, h.pieceOf(a))
	}
	for _, t := range tables.names {
		d.add("data", "table-"+t, limit(t, 30), "")
	}
	for _, o := range outside.names {
		d.add("external", "outside-"+o, limit(o, 24), "")
	}
	for _, a := range shown {
		for _, q := range a.Requests {
			for _, f := range q.From {
				d.line("from-"+f, a.ID, q, q.sent())
			}
			for _, t := range q.Writes {
				d.line(a.ID, "table-"+t, q, "writes")
			}
			for _, t := range q.Reads {
				d.line(a.ID, "table-"+t, q, "reads")
			}
			for _, o := range q.Outside {
				d.line(a.ID, "outside-"+o, q, "uses")
			}
		}
	}
	d.inColumns(len(askers.names), len(shown))
	d.Note = leftOut(askers.left, tables.left, outside.left)
	d.noNulls()
	return d, shown
}

func crop(name string) string { return limit(cmp.Or(name, "/"), 24) }

func (d *Drawing) add(kind, id, name, what string) {
	d.Nodes = append(d.Nodes, Node{ID: id, Kind: kind, Name: name, What: what, Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1})
}

func (h *Facts) pieceOf(a Area) Node {
	n := Node{ID: a.ID, Kind: "backend", Shape: "address", Name: tail(a.Name, 30), Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1}
	many, open := map[string]int{}, 0
	asks := map[string]bool{}
	for _, q := range a.Requests {
		many[q.Method]++
		says := cmp.Or(strings.Join(q.Access, " + "), q.Open)
		asks[says] = true
		if h.followed && says == "" && !q.Page {
			open++
		}
		if !a.Group {
			n.Parts = append(n.Parts, strings.TrimSpace(q.Method+" "+lastName(q.Action)))
		}
	}
	if a.Group {
		n.Shape = "addresses"
		for m, times := range many {
			n.Parts = append(n.Parts, fmt.Sprint(m, " ", times))
		}
	}
	slices.SortFunc(n.Parts, func(a, b string) int { return cmp.Or(byMethod(a)-byMethod(b), cmp.Compare(a, b)) })
	n.Parts = slices.Compact(n.Parts)
	if open == len(a.Requests) {
		n.Parts = append(n.Parts, "- no access control")
	} else if open > 0 {
		n.Parts = append(n.Parts, fmt.Sprintf("- %d no access control", open))
	} else if h.followed && len(asks) > 1 {
		n.Parts = append(n.Parts, fmt.Sprintf("- %d kinds of access", len(asks)))
	} else {
		for says := range asks {
			if says != "" {
				n.Parts = append(n.Parts, "- "+says)
			}
		}
	}
	return n
}

func byMethod(part string) int {
	method, _, _ := strings.Cut(part, " ")
	i := slices.Index([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "ANY"}, method)
	return map[bool]int{true: 9, false: i}[i < 0]
}

func lastName(action string) string {
	if aLine.MatchString(action) {
		return ""
	}
	action = strings.TrimSuffix(action, "()")
	return action[strings.LastIndexAny(action, ".:@/\\")+1:]
}

func tail(s string, n int) string {
	for len([]rune(s)) > n {
		i := strings.Index(strings.TrimPrefix(s, "…/"), "/")
		rest := strings.TrimPrefix(strings.TrimPrefix(s, "…/"), "/")
		if i = strings.Index(rest, "/"); i < 0 || rest[i+1:] == "…" {
			return limit(s, n)
		}
		s = "…/" + rest[i+1:]
	}
	return s
}

type ranking struct {
	names []string
	left  int
}

func mostUsed(areas []Area, n int, of func(Request) []string) ranking {
	times := map[string]int{}
	for _, a := range areas {
		here := map[string]bool{}
		for _, q := range a.Requests {
			for _, x := range of(q) {
				here[x] = true
			}
		}
		for x := range here {
			times[x]++
		}
	}
	all := slices.SortedFunc(maps.Keys(times), func(a, b string) int { return cmp.Or(times[b]-times[a], cmp.Compare(a, b)) })
	names := all[:min(n, len(all))]
	slices.Sort(names)
	return ranking{names, len(all) - len(names)}
}

func (d *Drawing) line(from, to string, q Request, does string) {
	drawn := func(id string) bool { return slices.ContainsFunc(d.Nodes, func(n Node) bool { return n.ID == id }) }
	i := slices.IndexFunc(d.Flows, func(f Flow) bool { return f.From == from && f.To == to })
	if i < 0 {
		if !drawn(from) || !drawn(to) {
			return
		}
		i = len(d.Flows)
		d.Flows = append(d.Flows, Flow{From: from, To: to, Seen: true, Evidence: []string{}, Sites: []string{}})
	}
	f := &d.Flows[i]
	if does != "" && !slices.Contains(strings.Split(f.Carries, ", "), does) {
		f.Carries = strings.TrimPrefix(f.Carries+", "+does, ", ")
	}
	if !slices.Contains(f.Evidence, q.Text) {
		f.Evidence, f.Sites = append(f.Evidence, q.Text), append(f.Sites, q.Site)
	}
}

func (d *Drawing) inColumns(askers, addresses int) {
	const deep, tall = 2.6, 4
	first := map[bool]int{true: 1}[askers > 0]
	last := first + 1 + (addresses-1)/tall
	for i := range d.Nodes {
		column, at, size := 0, i, askers
		if i >= askers+addresses {
			column, at, size = last, i-askers-addresses, len(d.Nodes)-askers-addresses
		} else if i >= askers {
			column, at, size = first, i-askers, addresses
		}
		in := min(tall, size-at/tall*tall)
		d.Nodes[i].Place = &Place{Column: column + at/tall, Row: deep * (float64(at%tall) + float64(tall-in)/2)}
	}
	if len(d.Flows) > linesShown {
		d.onlyMain()
	}
}

func (d *Drawing) onlyMain() {
	main, arrive := map[string]int{}, map[string]int{}
	for _, f := range d.Flows {
		arrive[f.To]++
	}
	own := func(f Flow) float64 { return float64(len(f.Evidence)) / float64(arrive[f.To]) }
	for i, f := range d.Flows {
		if m, any := main[f.From]; !any || own(f) > own(d.Flows[m]) {
			main[f.From] = i
		}
	}
	for i := range d.Flows {
		d.Flows[i].Secondary = main[d.Flows[i].From] != i
	}
}

func leftOut(askers, tables, outside int) string {
	var s []string
	for _, x := range []struct {
		n    int
		what string
	}{{askers, "screen or script"}, {tables, "table"}, {outside, "outside piece"}} {
		if x.n > 0 {
			s = append(s, plural(x.n, x.what))
		}
	}
	if s == nil {
		return ""
	}
	return "Not drawn: " + strings.Join(s, ", ") + "."
}
