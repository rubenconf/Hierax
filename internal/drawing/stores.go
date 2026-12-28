package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/containers"
)

type plug struct {
	node  Node
	wires []Flow
}

func addPlugs(d *Drawing, plugs []plug) {
	last, row, middle := 0, map[string]float64{}, 0.0
	for _, n := range d.Nodes {
		last, row[n.ID], middle = max(last, n.Place.Column), n.Place.Row, middle+n.Place.Row/float64(len(d.Nodes))
	}
	height := func(p plug) (h float64) {
		for _, w := range p.wires {
			h += row[w.From] / float64(len(p.wires))
		}
		return h
	}
	slices.SortStableFunc(plugs, func(a, b plug) int { return cmp.Compare(height(a), height(b)) })
	for i, p := range plugs {
		p.node.Shape, p.node.Weight, p.node.Refs = "plate", 1, []string{}
		p.node.Place = &Place{last + 1, middle + (float64(i)-float64(len(plugs)-1)/2)*rowGap}
		d.Nodes, d.Flows = append(d.Nodes, p.node), append(d.Flows, p.wires...)
	}
}

func wire(container, to, carries, site string) Flow {
	return Flow{From: containerID(container), To: to, Carries: carries, Seen: true, Wire: true, Evidence: []string{carries}, Sites: []string{site}, Code: []Chunk{}}
}

func stores(s *containers.System) (plugs []plug, own int) {
	for _, x := range s.Stores {
		if x.Kind == "project" && len(x.Users) == 1 {
			own++
			continue
		}
		kind, said := "background", "volume"
		if x.External {
			said = "volume created outside"
		} else if x.Kind != "volume" {
			kind, said = "external", "folder of the computer"
		}
		name := x.Name
		if name == "." {
			name = "project folder"
		}
		p := plug{node: Node{ID: "store-" + x.Name, Kind: kind, Role: strings.ToUpper(said[:1]) + said[1:], Name: limit(tail(name, 26), 28), Parts: []string{said}, Evidence: []Fact{{Text: x.Name, Site: x.Users[0].Site}}}}
		for _, u := range x.Users {
			p.wires = append(p.wires, wire(u.ID, p.node.ID, u.To+map[bool]string{true: " · read only"}[u.ReadOnly], u.Site))
		}
		plugs = append(plugs, p)
	}
	return plugs, own
}

func volumesText(b *strings.Builder, s *containers.System) {
	if len(s.Stores) == 0 {
		return
	}
	fmt.Fprintf(b, "VOLUMES AND FOLDERS (%d)\n", len(s.Stores))
	for _, x := range s.Stores {
		what := map[string]string{"volume": "volume", "folder": "folder of the computer", "project": "file or folder of the project"}[x.Kind]
		if x.External {
			what += " created outside these files"
		}
		fmt.Fprintf(b, "- %s, %s", x.Name, what)
		if len(x.Users) > 1 {
			fmt.Fprintf(b, " [shared by %d]", len(x.Users))
		}
		b.WriteString("\n")
		for _, u := range x.Users {
			fmt.Fprintf(b, "  - %s %s it at %s (%s)\n", u.ID, map[bool]string{true: "reads", false: "reads and writes"}[u.ReadOnly], u.To, u.Site)
		}
		if in := s.Inside(x); len(in) > 0 {
			fmt.Fprintf(b, "  - who has it also sees %s, which is inside\n", firstOf(in, 8))
		}
	}
}

func reachText(b *strings.Builder, c containers.Container, hidden bool) {
	r := c.Reach
	switch {
	case c.Mode == "host":
		b.WriteString("  - it reaches everything the computer reaches, all the containers too. The ports its program opens are open on the computer\n")
	case c.Mode == "none":
		b.WriteString("  - without network\n")
	default:
		fmt.Fprintf(b, "  - it can reach: %s; the internet: %s\n", cmp.Or(firstOf(r.Containers, 12), "no other container"), r.Internet)
		if len(r.Unused) > 0 {
			fmt.Fprintf(b, "    of those, nothing written says that it uses %s%s\n", firstOf(r.Unused, 12), map[bool]string{true: ". It has a file of variables that is not read and could say it"}[hidden])
		}
	}
	if len(r.Path) == 1 {
		b.WriteString("  - from outside: it answers directly\n")
	} else if len(r.Path) > 1 {
		fmt.Fprintf(b, "  - from outside: %s, by %s\n", plural(len(r.Path), "step"), strings.Join(r.Path, " → "))
	}
}
