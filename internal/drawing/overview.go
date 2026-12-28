package drawing

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
)

type Area struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Requests []Request `json:"requests"`
	Classes  []string  `json:"classes"`
	Group    bool      `json:"group"`
}

const (
	areasShown = 12
)

func (h *Facts) Overview() (*Drawing, []Area) {
	if h.program == nil {
		return nil, nil
	}
	areas := h.byFolder()
	if len(areas) < 3 {
		return nil, nil
	}
	d := &Drawing{Title: h.name, Journeys: []Journey{}, Missing: []Fact{}}
	if len(areas) > areasShown {
		d.Note = fmt.Sprintf("%d smaller areas are left out.", len(areas)-areasShown)
	}
	h.connectAreas(d, areas[:min(areasShown, len(areas))])
	for i := range d.Nodes {
		d.Nodes[i].Place = &Place{Column: i / 4, Row: 2.6 * float64(i%4)}
	}
	d.onlyMain()
	d.noNulls()
	return d, areas
}

func (h *Facts) reachedBy(starts []string) []string {
	g, times := h.program, map[string]int{}
	for _, id := range starts {
		owners := map[string]bool{}
		for f := range follow(g.startups[id].F) {
			if k := g.kinds[f.Owner]; k != "helper" && k != "start" && g.id[f] != "" {
				owners[f.Owner] = true
			}
		}
		for o := range owners {
			times[o]++
		}
	}
	return slices.SortedFunc(maps.Keys(times), func(a, b string) int { return cmp.Or(times[b]-times[a], cmp.Compare(a, b)) })
}

func (h *Facts) byFolder() []Area {
	g, found := h.program, map[string]*Area{}
	for _, id := range h.order {
		c := g.classes[id]
		if c == "" {
			continue
		}
		folder := path.Dir(fileOf(h.list[id].Site))
		if found[folder] == nil {
			found[folder] = &Area{ID: "area-" + folder, Name: folder, Requests: []Request{}}
		}
		found[folder].Classes = append(found[folder].Classes, c)
	}
	r := []Area{}
	for _, a := range found {
		r = append(r, *a)
	}
	slices.SortFunc(r, func(a, b Area) int { return cmp.Or(len(b.Classes)-len(a.Classes), cmp.Compare(a.Name, b.Name)) })
	return r
}

func (h *Facts) connectAreas(d *Drawing, areas []Area) {
	g, area, named := h.program, map[string]string{}, map[string]int{}
	for _, a := range areas {
		named[path.Base(a.Name)]++
	}
	for _, a := range areas {
		name := path.Base(a.Name)
		if folder := path.Base(path.Dir(a.Name)); named[name] > 1 && folder != "." {
			name = folder + "/" + name
		}
		for _, c := range a.Classes {
			area[c] = a.ID
		}
		d.Nodes = append(d.Nodes, Node{ID: a.ID, Kind: "backend", Name: limit(name, 24), What: a.Name, Parts: slices.Clone(a.Classes[:min(4, len(a.Classes))]),
			Refs: []string{}, Evidence: []Fact{}, Weight: 1 + min(4, len(a.Classes)/8)})
	}
	for _, id := range h.order {
		f := g.functions[id]
		if f == nil {
			continue
		}
		for _, l := range f.CallsTo {
			if a, b := area[f.Owner], area[l.To.Owner]; a != "" && b != "" && a != b && !l.SetsUp {
				d.line(a, b, Request{Text: l.To.Title(), Site: l.Site}, "")
			}
		}
	}
	for i := range d.Flows {
		d.Flows[i].Carries = plural(len(d.Flows[i].Evidence), "call")
	}
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
