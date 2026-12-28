package drawing

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"hierax/internal/containers"
)

const betweenGrounds = 1.1

func base(name string, s *containers.System) *Drawing {
	d := &Drawing{Title: name, Journeys: []Journey{}, Missing: []Fact{}, Note: "What the files say, not what is running now."}
	columns := columnsOf(s.Containers)
	grounds := groundsOf(s)
	rows, inside := strips(grounds, columns), map[string][]string{}
	for i, c := range s.Containers {
		kind := map[bool]string{true: "backend", false: "external"}[c.Built != ""]
		if c.Data {
			kind = "data"
		}
		id := containerID(c.ID)
		inside[c.App] = append(inside[c.App], id)
		d.Nodes = append(d.Nodes, Node{ID: id, Kind: kind, Name: cmp.Or(c.Name, name), Parts: slices.Concat([]string{limit(c.Image, 40)}, routesOf(c), portsOf(c)), Weight: 1, Refs: []string{},
			Evidence: []Fact{{Text: c.Image, Site: c.Site}}, Place: &Place{columns[i], rows[i]}, IP: firstOf(c.Addresses(), 2)})
	}
	for _, app := range s.Apps {
		d.Zones = append(d.Zones, Zone{Name: strings.ToUpper(path.Base(app)), Nodes: inside[app]})
	}
	for _, g := range grounds {
		z := Zone{Name: s.Runner()}
		switch first := s.Containers[g.rooms[0]]; {
		case len(g.nets) > 0:
			z = groundOf(s, g.nets, len(g.rooms))
		case len(s.Apps) > 0:
			continue
		case first.Mode == "host":
			z.Name = "NETWORK OF THE COMPUTER"
		case first.Mode == "none":
			z.Name = "NO NETWORK"
		}
		for _, i := range g.rooms {
			z.Nodes = append(z.Nodes, containerID(s.Containers[i].ID))
		}
		d.Zones = append(d.Zones, z)
	}
	return d
}

func groundsOf(s *containers.System) (r []lane) {
	for _, app := range append([]string{""}, s.Apps...) {
		var own []int
		var nets [][]string
		for i, c := range s.Containers {
			if c.App == app {
				on := c.Networks
				if len(on) == 0 && c.Mode != "" {
					on = []string{" " + c.Mode}
				}
				own, nets = append(own, i), append(nets, on)
			}
		}
		for _, l := range lanes(s, nets) {
			for k := range l.rooms {
				l.rooms[k] = own[l.rooms[k]]
			}
			if len(l.nets) == 1 && l.nets[0][0] == ' ' {
				l.nets = nil
			}
			r = append(r, l)
		}
	}
	return r
}

func OfContainers(name string, s *containers.System) *Drawing {
	d := base(name, s)
	join := func(from, to, carries string, seen bool, where string) {
		d.Flows = append(d.Flows, Flow{From: from, To: to, Carries: carries, Seen: seen, Evidence: []string{carries}, Sites: []string{where}, Code: []Chunk{}})
	}
	outside, only := false, true
	addPlugs(d, shared(s))
	for _, c := range s.Containers {
		for _, p := range c.Ports {
			outside, only = outside || p.Outside != "", only && (p.Outside == "" || p.Computer)
		}
	}
	if outside {
		who := map[bool]string{true: "This computer", false: "Whoever connects"}[only]
		d.Nodes = append(d.Nodes, Node{ID: "outside", Kind: "external", Shape: "computer", Name: who, Parts: []string{}, Weight: 1, Refs: []string{}, Evidence: []Fact{}, Place: &Place{-1, 0}})
		for _, n := range d.Nodes {
			n.Place.Column++
		}
	}
	for _, c := range s.Containers {
		for _, p := range c.Ports {
			if p.Outside != "" {
				join("outside", containerID(c.ID), portSaid(p), true, p.Site)
			}
		}
		for _, l := range c.Links {
			carries := l.Via
			if l.Port != "" {
				carries += " · port " + l.Port
			}
			join(containerID(c.ID), containerID(l.To), carries, !l.Waits, l.Site)
			d.Flows[len(d.Flows)-1].Closed, d.Flows[len(d.Flows)-1].Waits = l.Apart, l.Waits
		}
	}
	d.Flows = oneEach(d.Flows)
	d.noNulls()
	return d
}

func shared(s *containers.System) (plugs []plug) {
	for _, n := range s.Networks {
		if n.Implicit || !crosses(s, n.Name) {
			continue
		}
		p := plug{node: Node{ID: "network-" + n.Name, Kind: "background", Role: "Network of several projects", Name: n.Name, Parts: []string{networkSaid(n)}, Evidence: []Fact{{Text: networkSaid(n), Site: n.Site}}}}
		for _, c := range s.Containers {
			if !slices.Contains(c.Networks, n.Name) {
				continue
			}
			fixed := ""
			for _, f := range c.Fixed {
				if f.Network == n.Name {
					fixed = f.Address
				}
			}
			p.wires = append(p.wires, wire(c.ID, p.node.ID, fixed, c.Site))
		}
		plugs = append(plugs, p)
	}
	return plugs
}

func crosses(s *containers.System, network string) bool {
	app := ""
	for _, c := range s.Containers {
		if slices.Contains(c.Networks, network) {
			if app != "" && c.App != app {
				return true
			}
			app = c.App
		}
	}
	return false
}

func networkSaid(n containers.Network) string {
	switch {
	case n.External:
		return "created outside"
	case n.Physical:
		return "on the network of the computer"
	case n.Internal:
		return "no way out"
	}
	return "a network"
}

func strips(grounds []lane, columns []int) []float64 {
	rows, top := make([]float64, len(columns)), 0.0
	for _, g := range grounds {
		height, used, most := map[int]int{}, map[int]int{}, 0
		for _, i := range g.rooms {
			height[columns[i]]++
			most = max(most, height[columns[i]])
		}
		for _, i := range g.rooms {
			rows[i] = (top + float64(used[columns[i]]) + float64(most-height[columns[i]])/2) * rowGap
			used[columns[i]]++
		}
		top += float64(most) + betweenGrounds
	}
	for i := range rows {
		rows[i] -= (top - 1 - betweenGrounds) / 2 * rowGap
	}
	return rows
}

func routesOf(c containers.Container) (r []string) {
	for _, x := range c.Routes {
		r = append(r, x.Where)
	}
	return r
}

func containerID(name string) string { return "container-" + name }

func portSaid(p containers.Port) string {
	s := "port " + p.Outside
	if p.Outside == "?" {
		s = "a port not written"
	}
	if p.Computer {
		s += ", only from this computer"
	} else if p.One {
		s += ", only on one address of the computer"
	}
	return s
}

func portsOf(c containers.Container) (r []string) {
	for _, p := range c.Ports {
		switch {
		case p.Outside != "":
			r = append(r, portSaid(p))
		case !slices.ContainsFunc(c.Ports, func(o containers.Port) bool { return o.Outside != "" && o.Inside == p.Inside }):
			r = append(r, "port "+p.Inside+", only inside")
		}
	}
	return r
}

func oneEach(flows []Flow) (r []Flow) {
	for _, f := range flows {
		i := slices.IndexFunc(r, func(x Flow) bool { return x.From == f.From && x.To == f.To })
		if i < 0 {
			r = append(r, f)
			continue
		}
		r[i].Evidence, r[i].Sites, r[i].Seen, r[i].Closed, r[i].Waits = append(r[i].Evidence, f.Evidence...), append(r[i].Sites, f.Sites...), r[i].Seen || f.Seen, r[i].Closed && f.Closed, r[i].Waits && f.Waits
		r[i].Carries = firstOf(r[i].Evidence, 2)
	}
	return r
}

func columnsOf(all []containers.Container) []int {
	return deepen(len(all), func(i int) (next []int) {
		for _, l := range all[i].Links {
			next = append(next, slices.IndexFunc(all, func(c containers.Container) bool { return c.ID == l.To }))
		}
		return next
	})
}

func deepen(n int, next func(i int) []int) []int {
	r, seen, open, order, on := make([]int, n), make([]bool, n), make([]bool, n), []int{}, make([][]int, n)
	var visit func(i int)
	visit = func(i int) {
		seen[i], open[i] = true, true
		for _, j := range next(i) {
			if j < 0 || open[j] {
				continue
			}
			on[i] = append(on[i], j)
			if !seen[j] {
				visit(j)
			}
		}
		open[i], order = false, append(order, i)
	}
	for i := range n {
		if !seen[i] {
			visit(i)
		}
	}
	for _, i := range slices.Backward(order) {
		for _, j := range on[i] {
			r[j] = max(r[j], r[i]+1)
		}
	}
	return r
}

func networksText(b *strings.Builder, s *containers.System) {
	if len(s.Networks) == 0 {
		return
	}
	fmt.Fprintf(b, "NETWORKS (%d). Those on the same one can talk to each other; that does not prove that they do\n", len(s.Networks))
	for _, n := range s.Networks {
		var on []string
		for _, c := range s.Containers {
			if slices.Contains(c.Networks, n.Name) {
				on = append(on, c.ID)
			}
		}
		fmt.Fprintf(b, "- %s: %s", n.Name, cmp.Or(strings.Join(on, ", "), "nobody"))
		for _, x := range []struct {
			is   bool
			text string
		}{{n.External, "created outside these files"}, {n.Internal, "without a way out to the internet"}, {n.Implicit, "Docker creates it on its own"}, {n.Cluster, "every pod of the cluster; what a NetworkPolicy closes is not read"}, {n.Physical, "its containers are devices of the network of the computer"}, {n.Closed, "the ones on it cannot talk to each other"}} {
			if x.is {
				b.WriteString(" [" + x.text + "]")
			}
		}
		fmt.Fprintf(b, " (%s)\n  - %s\n", n.Site, rangeSaid(n))
		for _, name := range s.Repeated(n.Name) {
			fmt.Fprintf(b, "  - several containers answer to the name %q here: Docker can give any of them\n", name)
		}
	}
	for _, x := range s.Overlap() {
		fmt.Fprintf(b, "- the ranges of %s and %s overlap: the same address can be in both\n", x[0], x[1])
	}
}

func rangeSaid(n containers.Network) string {
	switch {
	case n.Cluster:
		return "its addresses are given by the cluster"
	case n.Physical:
		return "its range is the one of the network of the computer"
	case len(n.Ranges) == 0 && n.External:
		return "its range is not known: it is written where it was created"
	case len(n.Ranges) == 0:
		return "its range is not written: Docker chooses a free one"
	}
	return "range " + strings.Join(n.Ranges, ", ")
}

func ContainersText(s *containers.System) string {
	var b strings.Builder
	from := s.File
	if len(s.Apps) > 0 {
		from = fmt.Sprintf("the files of %d applications (%s)", len(s.Apps), strings.Join(s.Apps, ", "))
	}
	fmt.Fprintf(&b, "CONTAINERS, according to %s. It is what the files say, not what is running\n", from)
	for _, c := range s.Containers {
		fmt.Fprintf(&b, "- %s, image %s (%s)\n", cmp.Or(c.ID, "the program"), cmp.Or(c.Image, "not known"), c.Site)
		if c.Built != "" {
			fmt.Fprintf(&b, "  - made with %s\n", c.Built)
		}
		if c.Data {
			b.WriteString("  - a database, by the name of its image\n")
		}
		for _, p := range c.Ports {
			switch {
			case p.Outside == "":
				fmt.Fprintf(&b, "  - it uses port %s inside; that alone does not open it to the outside (%s)\n", p.Inside, p.Site)
			case p.Computer, p.One:
				fmt.Fprintf(&b, "  - %s, to its %s (%s)\n", portSaid(p), p.Inside, p.Site)
			default:
				fmt.Fprintf(&b, "  - %s open on every network of the computer, to its %s (%s)\n", portSaid(p), p.Inside, p.Site)
			}
		}
		if len(c.Networks) > 0 {
			fmt.Fprintf(&b, "  - on the networks: %s\n", strings.Join(c.Networks, ", "))
		}
		if _, other, is := strings.Cut(c.Mode, ":"); is {
			fmt.Fprintf(&b, "  - it has no network of its own: it uses the one of %s\n", other)
		}
		for _, p := range c.Powers {
			fmt.Fprintf(&b, "  - %s (%s)\n", p.Text, p.Site)
		}
		if c.User != "" {
			fmt.Fprintf(&b, "  - it runs as the user %s\n", c.User)
		}
		for _, l := range c.Limits {
			fmt.Fprintf(&b, "  - closed: %s (%s)\n", l.Text, l.Site)
		}
		for _, k := range c.Keys {
			fmt.Fprintf(&b, "  - it is given %s (%s)\n", k.Text, k.Site)
		}
		if slices.Contains(s.Borrowed, c.ID) {
			b.WriteString("  - which code it runs is known by its name [inferred]\n")
		}
		reachText(&b, c, slices.Contains(s.Hidden, c.ID))
		for _, r := range c.Routes {
			fmt.Fprintf(&b, "  - Traefik gives it %s", r.Where)
			if r.Port != "" {
				fmt.Fprintf(&b, ", to its port %s", r.Port)
			}
			if r.Enter != "" {
				fmt.Fprintf(&b, ", by %s", r.Enter)
			}
			before := "no middleware in the labels"
			if len(r.Before) > 0 {
				before = "through " + strings.Join(r.Before, ", ")
			}
			fmt.Fprintf(&b, ", %s (%s)\n", before, r.Site)
		}
		for _, l := range c.Links {
			if l.Apart {
				fmt.Fprintf(&b, "  - ✗ %s, by %s: no network lets them talk, so it does not get there (%s)\n", l.To, l.Via, l.Site)
			} else if l.Waits {
				fmt.Fprintf(&b, "  - it waits for %s to start; that does not prove that they talk [inferred] (%s)\n", l.To, l.Site)
			} else {
				fmt.Fprintf(&b, "  - → %s%s, by %s (%s)\n", l.To, map[bool]string{true: ":" + l.Port}[l.Port != ""], l.Via, l.Site)
			}
		}
	}
	networksText(&b, s)
	volumesText(&b, s)
	if len(s.Hidden) > 0 {
		fmt.Fprintf(&b, "Not read: the files with variables of %s. They may name other places.\n", strings.Join(s.Hidden, ", "))
	}
	if len(s.Others) > 0 {
		fmt.Fprintf(&b, "Not drawn: %s.\n", strings.Join(s.Others, ", "))
	}
	return b.String()
}
