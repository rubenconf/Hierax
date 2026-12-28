package drawing

import (
	"maps"
	"slices"
)

type Place struct {
	Column int     `json:"column"`
	Row    float64 `json:"row"`
}

func (h *Facts) Keep(ids ...string) {
	for _, id := range ids {
		if h.program != nil && h.classID(id) != "" && !slices.Contains(h.kept, id) {
			h.kept = append(h.kept, id)
		}
	}
}

func (h *Facts) Join(d *Drawing, classes ...string) *Drawing {
	h.Keep(classes...)
	c := d.duplicate()
	var outside []Node
	c.Nodes = slices.DeleteFunc(c.Nodes, func(n Node) bool {
		if n.Shape != "" {
			outside = append(outside, n)
		}
		return n.Shape != ""
	})
	for _, name := range classes {
		if id := h.classID(name); id != "" && !slices.ContainsFunc(c.Nodes, func(n Node) bool { return n.ID == name || slices.Contains(n.Refs, id) }) {
			n := h.piece(name)
			n.Evidence = []Fact{*h.list[id]}
			c.Nodes = append(c.Nodes, n)
		}
	}
	links := slices.DeleteFunc(slices.Clone(d.Flows), func(f Flow) bool {
		return !slices.ContainsFunc(outside, func(n Node) bool { return n.ID == f.From || n.ID == f.To })
	})
	h.connect(c)
	c.Nodes, c.Flows = append(c.Nodes, outside...), append(c.Flows, links...)
	h.countMissing(c)
	c.noNulls()
	return c
}

func (d *Drawing) Put(places map[string]Place) {
	for i := range d.Nodes {
		if p, found := places[d.Nodes[i].ID]; found {
			d.Nodes[i].Place = &p
		}
	}
}

func (d *Drawing) Places() map[string]Place {
	r := map[string]Place{}
	for _, n := range d.Nodes {
		if n.Place != nil {
			r[n.ID] = *n.Place
		}
	}
	return r
}

func (d *Drawing) ForDisk() *Drawing {
	c := d.duplicate()
	c.Path, c.Missing, c.Total = nil, []Fact{}, 0
	c.Flows = slices.Clone(d.Flows)
	for i := range c.Nodes {
		n := &c.Nodes[i]
		n.Evidence, n.IP = slices.Clone(n.Evidence), ""
		for j := range n.Evidence {
			n.Evidence[j].Says = ""
		}
	}
	for i := range c.Journeys {
		for j := range c.Journeys[i].Steps {
			c.Journeys[i].Steps[j].Says = ""
		}
	}
	for i := range c.Flows {
		c.Flows[i].Code = []Chunk{}
		if s := c.Flows[i].Network; s != nil {
			server := *s
			server.Address = server.Template
			c.Flows[i].Network = &server
		}
	}
	return c
}

func (h *Facts) classID(name string) string {
	for _, id := range slices.Sorted(maps.Keys(h.program.classes)) {
		if h.program.classes[id] == name {
			return id
		}
	}
	return ""
}
