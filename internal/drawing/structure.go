package drawing

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"hierax/internal/structure"
)

var layerPlace = map[string]Place{"entry": {0, 1.3}, "view": {0, 3.9}, "usecase": {1, 0}, "service": {1, 2.6}, "port": {2, 0}, "domain": {2, 2.6}, "model": {2, 5.2}, "store": {3, 0}, "adapter": {3, 2.6}}

var layerKind = map[string]string{"entry": "start", "view": "screen", "store": "data", "adapter": "external", "port": "background"}

func (h *Facts) Structure() *structure.Structure { return h.structure }

func (h *Facts) OfStructure() *Drawing {
	s := h.structure
	d := &Drawing{Title: h.name, Journeys: []Journey{}, Missing: []Fact{}}
	for _, l := range s.Layers {
		kind := layerKind[l.ID]
		if kind == "" {
			kind = "backend"
		}
		n := Node{ID: "layer-" + l.ID, Kind: kind, Name: l.Name, Parts: []string{plural(len(l.Files), "file")}, Weight: 1}
		for _, f := range l.Folders {
			if name := path.Base(f) + "/"; len(n.Parts) < 4 && !slices.Contains(n.Parts, name) {
				n.Parts = append(n.Parts, name)
			}
		}
		at := layerPlace[l.ID]
		n.Place = &at
		d.Nodes = append(d.Nodes, n)
	}
	for _, l := range s.Links {
		d.Flows = append(d.Flows, Flow{From: "layer-" + l.From, To: "layer-" + l.To, Carries: plural(l.Times, "use"), Seen: true, Against: l.Against, Sites: []string{l.Site}, Evidence: []string{plural(l.Times, "use")}})
	}
	if left := s.Files - s.Placed; left > 0 {
		d.Note = fmt.Sprintf("%d of %d files are in no known layer.", left, s.Files)
	}
	d.noNulls()
	return d
}

func (h *Facts) StructureText() string {
	const most = 20
	s, b := h.structure, strings.Builder{}
	b.WriteString("STRUCTURE, by the names of the folders and files and by who imports whom\n")
	if s.Style == "" {
		b.WriteString("- Style: not clear. Hierax gives no name: what follows is the evidence\n")
	} else {
		fmt.Fprintf(&b, "- Style: %s\n", s.Style)
	}
	fmt.Fprintf(&b, "- %d of %d files are in a known layer\n", s.Placed, s.Files)
	if len(s.Features) > 0 {
		fmt.Fprintf(&b, "- Divided by feature, each with its own layers: %s\n", firstOf(s.Features, most))
	}
	name := map[string]string{}
	for _, l := range s.Layers {
		name[l.ID] = l.Name
		fmt.Fprintf(&b, "- %s: %s, in %s\n", l.Name, plural(len(l.Files), "file"), firstOf(l.Folders, 6))
	}
	for _, l := range s.Links {
		fmt.Fprintf(&b, "- %s → %s: %s (first in %s)", name[l.From], name[l.To], plural(l.Times, "use"), l.Site)
		if l.Against {
			b.WriteString(" [against the style]")
		}
		b.WriteString("\n")
	}
	if len(s.Against) > 0 {
		fmt.Fprintf(&b, "AGAINST THE STYLE (%d): it is not an error by itself\n", len(s.Against))
		for _, x := range s.Against[:min(most, len(s.Against))] {
			fmt.Fprintf(&b, "- %s uses %s (%s)\n", path.Base(x.From), path.Base(x.To), x.Site)
		}
	}
	return b.String()
}
