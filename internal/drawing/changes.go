package drawing

import (
	"cmp"
	"slices"
	"strings"
)

type Change struct {
	What   string   `json:"what"`
	Name   string   `json:"name"`
	Site   string   `json:"site"`
	Node   string   `json:"node"`
	Fresh  bool     `json:"fresh"`
	UsedBy []string `json:"usedBy,omitempty"`
	owner  string
}

type fnPrint struct {
	sum         uint64
	site, owner string
}

func (h *Facts) Since(before *Facts) []Change {
	r, explained := []Change{}, map[string]bool{}
	note := func(c Change) {
		explained[fileOf(c.Site)] = true
		r = append(r, c)
	}
	for n, f := range h.prints {
		if was, found := before.prints[n]; !found {
			note(Change{What: "new", Name: n, Site: f.site, owner: f.owner})
		} else if was.sum != f.sum {
			note(Change{What: "changed", Name: n, Site: f.site, owner: f.owner})
		}
	}
	for n, was := range before.prints {
		if _, found := h.prints[n]; !found {
			note(Change{What: "removed", Name: n, Site: was.site, owner: was.owner})
		}
	}
	files := func(a, b map[string]uint64, what string) {
		for n, sum := range a {
			was, found := b[n]
			if !explained[n] && (!found || what == "changed" && was != sum) {
				r = append(r, Change{What: map[bool]string{true: "changed", false: cmp.Or(map[string]string{"changed": "new"}[what], what)}[found], Name: n, Site: n})
			}
		}
	}
	files(h.files, before.files, "changed")
	files(before.files, h.files, "removed")
	r = slices.DeleteFunc(r, func(c Change) bool { return before.lacks(c.Site) })
	slices.SortFunc(r, func(a, b Change) int { return cmp.Or(cmp.Compare(a.Site, b.Site), cmp.Compare(a.Name, b.Name)) })
	h.usedBy(r)
	return r
}

func (h *Facts) lacks(site string) bool { return h.Leaves != nil && h.Leaves(site) }

func (h *Facts) Locate(d *Drawing, changes []Change) {
	for i := range changes {
		c := &changes[i]
		c.Node = ""
		for _, n := range d.Nodes {
			for _, ref := range n.Refs {
				ofClass := h.program != nil && c.owner != "" && h.program.classes[ref] == c.owner
				ofFile := c.owner == "" && h.list[ref] != nil && fileOf(h.list[ref].Site) == c.Name
				if c.Node == "" && (ofClass || ofFile) {
					c.Node = n.ID
				}
			}
		}
	}
}

func (h *Facts) Follow(d *Drawing, before *Facts) *Drawing {
	if h.program != nil && before.program != nil {
		for _, n := range d.Nodes {
			h.Keep(n.ID)
		}
		h.fixed = len(h.kept) > 0
		for _, c := range h.freshClasses(before) {
			h.Keep(c)
		}
	}
	r := h.Sketch()
	r.Put(d.Places())
	return r
}

const freshAtOnce = 8

func (h *Facts) freshClasses(before *Facts) (r []string) {
	for _, id := range h.order {
		if c := h.program.classes[id]; c != "" && before.classID(c) == "" && len(r) < freshAtOnce {
			r = append(r, c)
		}
	}
	return r
}

func fileOf(site string) string {
	if i := strings.LastIndex(site, ":"); i > 0 {
		return site[:i]
	}
	return site
}
