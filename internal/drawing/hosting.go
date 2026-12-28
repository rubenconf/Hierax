package drawing

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/containers"
	"hierax/internal/hosting"
	"hierax/internal/network"
	"hierax/internal/web"
)

type Hosting struct {
	Web       string
	Hosts     map[string]hosting.Host
	Scans     []hosting.Scan
	Entrances []web.Entrance
	Others    []web.Other
}

var domain = regexp.MustCompile(`^[\w-]+(\.[\w-]+)+$`)

func NamesOf(r *network.Reach, s *containers.System) (names []string) {
	if r != nil {
		for _, e := range r.Exits {
			if e.Zone == "internet" && domain.MatchString(e.Host) {
				names = append(names, e.Host)
			}
		}
	}
	return append(names, domainsOf(s)...)
}

func domainsOf(s *containers.System) (names []string) {
	if s == nil {
		return nil
	}
	for _, c := range s.Containers {
		for _, x := range c.Routes {
			if host, _, _ := strings.Cut(x.Where, "/"); domain.MatchString(host) && !slices.Contains(names, host) {
				names = append(names, host)
			}
		}
	}
	return names
}

func (n *Node) tell(h hosting.Host) {
	n.Role, n.Host = h.Says(), h.Name
	if len(h.IPs) > 0 {
		n.IP = h.IPs[0]
	}
	for _, ip := range h.IPs {
		n.Inside = append(n.Inside, tile("external", "plate", ip, "", nil))
	}
}

func (b *system) hosted(o Hosting) {
	i := slices.IndexFunc(b.Nodes, func(n Node) bool { return n.ID == "outside" })
	if i < 0 {
		return
	}
	names := domainsOf(b.in)
	if o.Web != "" {
		names = []string{o.Web}
	}
	enters := func(f Flow) bool { return f.From == "outside" && cmp.Or(f.Kind, "enter") == "enter" }
	var ways [][]Node
	for _, name := range names {
		var way []Node
		h := o.Hosts[name]
		for _, p := range h.Parties {
			if !p.Front && o.Web == "" {
				continue
			}
			n := Node{ID: "front-" + p.Name, Kind: "external", Name: p.Name, What: p.Why, Host: name, Role: map[bool]string{true: "in front", false: "where it is"}[p.Front], Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1}
			if len(way) == 0 {
				n.tell(h)
				n.Role = map[bool]string{true: "in front", false: "where it is"}[p.Front]
			}
			way = append(way, n)
		}
		if way != nil && !slices.ContainsFunc(ways, func(w []Node) bool { return w[0].ID == way[0].ID }) {
			ways = append(ways, way)
		}
	}
	longest := 0
	for _, w := range ways {
		longest = max(longest, len(w))
	}
	b.moveOn(longest)
	outside := *b.Nodes[i].Place
	row := outside.Row
	b.Nodes[i].Place = &Place{0, row}
	if ways != nil {
		b.goThrough(ways, enters, outside)
	}
	if ports := openAt(o.Entrances); ports != "" {
		for i := range b.Flows {
			if f := &b.Flows[i]; f.From == "outside" && cmp.Or(f.Kind, "enter") == "enter" {
				f.Ports = ports
			}
		}
	}
	below := row + float64(max(len(ways), 1))*rowGap
	for _, n := range b.Nodes {
		if !b.drawn(n.ID) {
			below = max(below, n.Place.Row+rowGap)
		}
	}
	for _, z := range b.Zones {
		if z.Place != nil {
			below = max(below, z.Place.Row+rowGap)
		}
	}
	for _, s := range o.Scans {
		below += rowGap / 2
		below += float64(b.server(s, Place{outside.Column, below})) * rowGap
	}
}

func (b *system) others(o Hosting) (r []plug, left string) {
	if len(b.Nodes) == 0 {
		return nil, ""
	}
	for _, x := range o.Others {
		if x.How == web.Links || len(r) == servicesShown {
			continue
		}
		p := plug{node: Node{ID: "exit-" + x.Host, Kind: "external", Name: limit(x.Host, 28), Parts: []string{}, Evidence: []Fact{}}}
		p.node.tell(o.Hosts[x.Host])
		p.node.Host = x.Host
		from := cmp.Or(b.page[x.SeenIn], b.Nodes[0].ID)
		does := x.How.String()
		p.wires = []Flow{{From: from, To: p.node.ID, Carries: does, Seen: true, Evidence: []string{does}, Sites: []string{x.SeenIn}, Code: []Chunk{}}}
		r = append(r, p)
	}
	if more := len(o.Others) - len(r); more > 0 {
		left = " It also links to " + plural(more, "other server") + "."
	}
	return r, left
}

func openAt(es []web.Entrance) string {
	var ports []string
	for _, e := range es {
		if e.Open {
			ports = append(ports, e.Port)
		}
	}
	return strings.Join(ports, ", ")
}

func (b *system) moveOn(columns int) {
	for i := range b.Nodes {
		if n := &b.Nodes[i]; !b.drawn(n.ID) {
			n.Place = &Place{n.Place.Column + columns, n.Place.Row}
		}
	}
	for i := range b.Zones {
		if z := &b.Zones[i]; z.Place != nil {
			z.Place = &Place{z.Place.Column + columns, z.Place.Row}
		}
	}
}

func (b *system) goThrough(ways [][]Node, enters func(Flow) bool, last Place) {
	var in, rest []Flow
	for _, f := range b.Flows {
		if enters(f) {
			in = append(in, f)
		} else {
			rest = append(rest, f)
		}
	}
	if in == nil {
		return
	}
	b.Flows = rest
	for y, way := range ways {
		from := "outside"
		for x, n := range way {
			n.Place = &Place{last.Column - len(way) + 1 + x, last.Row + float64(y)*rowGap}
			b.Nodes = append(b.Nodes, n)
			b.join(from, n.ID, n.What, true, "")
			b.Flows[len(b.Flows)-1].Kind = "enter"
			from = n.ID
		}
		for _, f := range in {
			f.From, f.Kind = from, "enter"
			b.Flows = append(b.Flows, f)
		}
	}
}

func entranceSaid(e web.Entrance) (says []string) {
	if !e.Open {
		return []string{"it does not answer"}
	}
	switch {
	case e.Invalid != "":
		says = append(says, "its certificate is refused: "+e.Invalid)
	case e.State == 0:
		says = append(says, "open, but it does not answer as a web")
	case e.Goes != "":
		says = append(says, fmt.Sprintf("answers %d and sends to %s", e.State, e.Goes))
	default:
		says = append(says, fmt.Sprintf("answers %d", e.State))
	}
	if e.Encryption != "" {
		says = append(says, e.Encryption)
	} else if e.Scheme == "http" {
		says = append(says, "without encryption")
	}
	if e.Until != "" {
		says = append(says, fmt.Sprintf("certificate of %s until %s", e.Issuer, e.Until))
	}
	if len(e.Says) > 0 {
		says = append(says, "it says it is "+strings.Join(e.Says, " and "))
	}
	return says
}

func PortsSaid(s hosting.Scan) string {
	if !s.Done {
		return fmt.Sprintf("looking, %d%%", 100*s.Tried/max(1, s.Total))
	}
	return plural(len(s.Open), "open port")
}

func HostingText(o Hosting) string {
	var b strings.Builder
	if len(o.Entrances) > 0 {
		b.WriteString("HOW IT IS SERVED. Only the ports of a web were looked at: which others the server has open is not known\n")
	}
	for _, e := range o.Entrances {
		fmt.Fprintf(&b, "- port %s: %s\n", e.Port, strings.Join(entranceSaid(e), ", "))
	}
	if len(o.Others) > 0 {
		b.WriteString("OTHER SERVERS THAT IT NAMES. They were not visited: each one has to be looked at apart. What the server of this web asks for cannot be seen from outside\n")
	}
	for _, x := range o.Others {
		fmt.Fprintf(&b, "- %s: %s (%s)\n", x.Host, x.How, x.SeenIn)
		for _, a := range x.Asks {
			fmt.Fprintf(&b, "  - %s (%s)\n", askText(a), a.Site)
		}
	}
	if len(o.Hosts) > 0 {
		b.WriteString("WHO IS BEHIND EACH NAME, according to the DNS now. A company in front hides where the server is\n")
	}
	for _, name := range slices.Sorted(maps.Keys(o.Hosts)) {
		h := o.Hosts[name]
		fmt.Fprintf(&b, "- %s: %s", name, h.Says())
		if !h.Private && len(h.IPs) > 0 {
			fmt.Fprintf(&b, " (%s)", firstOf(h.IPs, 4))
		}
		b.WriteString("\n")
		for _, p := range h.Parties {
			fmt.Fprintf(&b, "  - %s: %s\n", p.Name, p.Why)
		}
	}
	for _, s := range o.Scans {
		fmt.Fprintf(&b, "OPEN PORTS of %s, seen from this computer: %d of %d TCP ports tried\n", s.Server, s.Tried, s.Total)
		for _, p := range s.Open {
			name, guess := p.Service()
			switch {
			case name == "":
				name = "it does not say what it is"
			case guess:
				name = "by its number it could be " + name + ", but it did not say"
			case p.Version != "":
				name += " " + p.Version
			case p.NoPassword:
				name += ", and it obeys without a password"
			}
			fmt.Fprintf(&b, "- %d: %s\n", p.Port, name)
		}
		for _, n := range s.Notes {
			fmt.Fprintf(&b, "- %s\n", n)
		}
		if s.Others > 0 {
			fmt.Fprintf(&b, "- The name has %d more addresses, which were not tried.\n", s.Others)
		}
		if s.Done {
			b.WriteString("From another network it can be different, and UDP was not looked at. That a port does not appear does not prove that it is closed.\n")
		} else {
			b.WriteString("It has not finished.\n")
		}
	}
	return b.String()
}
