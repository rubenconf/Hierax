package drawing

import (
	"slices"
	"strings"

	"hierax/internal/code"
	"hierax/internal/network"
)

const maxViewsInside = 80

type reader struct {
	*Facts
	r       *code.Result
	views   map[string]code.View
	tables  map[string]string
	screens map[string]string
	ids     []string
}

func FromCode(r *code.Result, name string) *Facts {
	h := newFacts()
	h.name, h.present, h.files, h.deeds = name, r.Present, r.Prints, deedsOf(r)
	h.followed, h.routes, h.open, h.structure = r.Followed || len(r.Languages) == 0, r.Routes, r.Open, r.Structure
	h.pages = r.Pages
	h.given, h.mcp = givenKeys(r.Reach), r.MCP
	if r.HasCalls() {
		h.fromCalls(r.Program)
		if !h.followed {
			for _, x := range r.Routes {
				h.put("R", x.Method+" "+x.Path, x.Site, "")
			}
		}
		h.edges, h.network = r.Edges, r.Network
		return h
	}
	for _, p := range r.Packages {
		if p.Direct && !p.Development {
			h.packages = append(h.packages, p.Name)
		}
	}
	x := &reader{Facts: h, r: r, views: map[string]code.View{}, tables: map[string]string{}, screens: map[string]string{}}
	for _, v := range r.Views {
		x.views[v.File] = v
	}
	for _, route := range r.Routes {
		x.ids = append(x.ids, x.route(route))
	}
	for view, id := range x.screens {
		x.screen(view, id)
	}
	h.modules(r, x.ids)
	for _, p := range r.Pieces {
		h.put("P", p.Kind+" "+p.Name, p.Site, "")
	}
	return h
}

func givenKeys(r *network.Reach) (given []Can) {
	if r == nil {
		return nil
	}
	for _, x := range r.Issues {
		if x.Title == network.GivenKey {
			given = append(given, canTake(x.About, x.Site))
		}
	}
	return given
}

func (x *reader) route(r code.Route) string {
	id := x.put("R", r.Method+" "+r.Path, r.Site, "")
	x.access[id] = len(r.Access) > 0
	about := " " + r.Action
	if len(r.Access) > 0 {
		about += " [" + firstOf(texts(r.Access), 3) + "]"
	}
	if used := x.touched(id, r.Tables); len(used) > 0 {
		about += " tables:" + firstOf(used, 12)
	}
	if r.View != "" {
		if x.screens[r.View] == "" {
			x.screens[r.View] = x.put("V", shorten(r.View), r.View+":1", "")
		}
		x.shows[id] = x.screens[r.View]
		about += " shows:" + x.screens[r.View]
	}
	x.list[id].extra = about
	return id
}

func texts(quotes []code.Quote) (r []string) {
	for _, q := range quotes {
		r = append(r, q.Text)
	}
	return r
}

func (x *reader) touched(route string, uses []code.TableUse) (r []string) {
	for _, u := range uses {
		if x.tables[u.Table] == "" {
			x.tables[u.Table] = x.put("T", u.Table, u.Site, "")
		}
		id := x.tables[u.Table]
		if slices.Contains(x.touches[route], id) {
			continue
		}
		x.touches[route] = append(x.touches[route], id)
		if u.Writes {
			id += "*"
		}
		r = append(r, id)
	}
	return r
}

func (x *reader) screen(view, id string) {
	parts := map[string]bool{}
	x.inside(view, parts)
	var fields, using []string
	for p := range parts {
		fields = append(fields, x.views[p].Fields...)
		if p != view {
			using = append(using, strings.TrimPrefix(shorten(p), "components/"))
		}
	}
	for i, r := range x.r.Routes {
		isAsked := slices.ContainsFunc(r.UsedFrom, func(c code.Quote) bool { return parts[c.Text] })
		if isAsked && x.shows[x.ids[i]] != id {
			x.callsTo[id] = append(x.callsTo[id], x.ids[i])
		}
	}
	slices.Sort(fields)
	slices.Sort(using)
	about := ""
	add := func(title string, names []string, most int) {
		if len(names) > 0 {
			about += title + firstOf(names, most)
		}
	}
	add(" contains:", using, 10)
	add(" fields:", slices.Compact(fields), 10)
	add(" calls:", x.callsTo[id], 25)
	x.list[id].extra = about
}

func (x *reader) inside(view string, seen map[string]bool) {
	if seen[view] || len(seen) > maxViewsInside {
		return
	}
	seen[view] = true
	for _, u := range x.views[view].Using {
		if !strings.Contains(u, "layout") && !strings.Contains(u, "/_nav") && !strings.Contains(u, "/_footer") {
			x.inside(u, seen)
		}
	}
}
