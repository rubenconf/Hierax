package drawing

import (
	"fmt"
	"slices"
	"strings"

	"hierax/internal/calls"
)

var whoever = []string{"user", "browser", "client", "outside", "internet"}

func (d *Drawing) Trip(places []string) (*Drawing, error) {
	if len(places) < 2 {
		return nil, fmt.Errorf("say at least two places, in the order the request goes through them")
	}
	name, steps := d.names(), []Step{}
	for i, p := range places {
		at, err := d.piece(p)
		if err != nil {
			return nil, err
		}
		step := Step{Node: at, Via: []string{}}
		if i > 0 {
			from := steps[i-1].Node
			f, back := d.talks(from, at)
			if f == nil {
				return nil, fmt.Errorf("nothing written says that %s talks to %s. From %s one can go to: %s", name[from], name[at], name[from], firstOf(d.nextTo(from), 12))
			}
			step.CameFrom, step.Function, step.Back, step.Unsure = from, f.Carries, back, !f.Seen
			if len(f.Sites) > 0 {
				step.Site = f.Sites[0]
			}
		}
		steps = append(steps, step)
	}
	c := d.duplicate()
	c.Path = &Journey{Name: strings.Join(places, " → "), Steps: steps, Trip: true}
	return c, nil
}

func (d *Drawing) piece(name string) (string, error) {
	n := plain(name)
	is := []func(Node) bool{
		func(x Node) bool { return plain(x.Name) == n },
		func(x Node) bool { return x.ID == "outside" && slices.Contains(whoever, n) },
		func(x Node) bool {
			return slices.ContainsFunc(x.Evidence, func(f Fact) bool { return plain(f.Text) == n })
		},
		func(x Node) bool { return strings.HasSuffix(plain(x.Name), "/"+n) },
		func(x Node) bool { return strings.Contains(plain(x.Name), n) },
	}
	for _, f := range is {
		var found []Node
		for _, x := range d.Nodes {
			if n != "" && f(x) {
				found = append(found, x)
			}
		}
		if len(found) == 1 {
			return found[0].ID, nil
		}
		if len(found) > 1 {
			return "", fmt.Errorf("«%s» can be several things: %s", name, firstOf(namesOf(found), 8))
		}
	}
	return "", fmt.Errorf("«%s» is not in the drawing. There are: %s", name, firstOf(namesOf(d.Nodes), 20))
}

func (d *Drawing) HasAll(places []string) bool {
	return !slices.ContainsFunc(places, func(p string) bool { _, err := d.piece(p); return err != nil })
}

func namesOf(nodes []Node) (r []string) {
	for _, n := range nodes {
		r = append(r, n.Name)
	}
	return r
}

func (f Flow) carriesRequests() bool { return !f.Wire && !f.Closed && !f.Waits }

func (d *Drawing) talks(from, to string) (f *Flow, back bool) {
	for _, back := range []bool{false, true} {
		for i, f := range d.Flows {
			if f.carriesRequests() && (!back && f.From == from && f.To == to || back && f.From == to && f.To == from) {
				return &d.Flows[i], back
			}
		}
	}
	return nil, false
}

func (d *Drawing) nextTo(from string) (r []string) {
	name := d.names()
	for _, f := range d.Flows {
		if f.carriesRequests() && f.From == from {
			r = append(r, name[f.To])
		}
		if f.carriesRequests() && f.To == from {
			r = append(r, name[f.From])
		}
	}
	slices.Sort(r)
	return slices.Compact(r)
}

func (d *Drawing) TripText() string {
	var b strings.Builder
	name, used := d.names(), map[string]bool{}
	inCode := slices.ContainsFunc(d.Path.Steps, func(p Step) bool { return p.Ref != "" })
	if inCode {
		b.WriteString(d.Path.AsText(d))
	}
	for i, p := range d.Path.Steps {
		used[p.Node] = true
		if inCode {
			continue
		}
		if i == 0 {
			fmt.Fprintf(&b, "1. %s\n", name[p.Node])
			continue
		}
		fmt.Fprintf(&b, "%d. %s → %s: %s", i+1, name[p.CameFrom], name[p.Node], p.Function)
		if p.Site != "" {
			fmt.Fprintf(&b, " (%s)", p.Site)
		}
		if p.Back {
			b.WriteString(" [comes back by the same connection]")
		}
		if p.Unsure {
			b.WriteString(" [inferred]")
		}
		b.WriteString("\n")
	}
	var rest []string
	for _, n := range d.Nodes {
		if !used[n.ID] && !strings.HasPrefix(n.ID, "network-") {
			rest = append(rest, n.Name)
		}
	}
	if len(rest) > 0 && !inCode {
		fmt.Fprintf(&b, "Not used: %s\n", firstOf(rest, 20))
	}
	return b.String() + "It is a simulation: nothing was sent. The connections are written in the files; the order was chosen by whoever asked for it.\n"
}

func (h *Facts) Trip(d *Drawing, places []string) (base, trip *Drawing, err error) {
	if h.program == nil {
		trip, err = d.Trip(places)
		return d, trip, err
	}
	name := strings.Join(places, " → ")
	for len(places) > 0 && slices.Contains(whoever, plain(places[0])) {
		places = places[1:]
	}
	for len(places) > 0 && slices.Contains(whoever, plain(places[len(places)-1])) {
		places = places[:len(places)-1]
	}
	if len(places) < 2 {
		return nil, nil, fmt.Errorf("say at least two places of the code: an address, a class, a function or a table")
	}
	return h.tripInCode(d, name, places)
}

func (h *Facts) tripInCode(d *Drawing, name string, places []string) (base, trip *Drawing, err error) {
	at, err := h.lookup(d, places[0])
	if err != nil {
		return nil, nil, err
	}
	first, last := at.foreign, ""
	var steps, open []Step
	for i, p := range places[1:] {
		to, err := h.lookup(d, p)
		if err != nil {
			return nil, nil, err
		}
		if last = to.foreign; i == 0 {
			if open = h.program.shortestPath(at.functions, to.functions); open == nil {
				return nil, nil, fmt.Errorf("no call from %s to %s was found. From %s you can reach: %s", places[0], p, places[0], firstOf(h.reaches(at.functions), 12))
			}
			steps = slices.Clone(open)
			continue
		}
		k, path := len(open)-1, []Step(nil)
		for ; k >= 0; k-- {
			if path = h.program.shortestPath(h.program.called(open[k]), to.functions); path != nil {
				break
			}
		}
		if path == nil {
			return nil, nil, fmt.Errorf("none of the calls that are open at %s reaches %s", places[i], p)
		}
		for j := len(open) - 2; j >= k; j-- {
			steps = append(steps, Step{Ref: open[j].Ref, Function: open[j].Function, Site: open[j+1].Site, Back: true, Via: []string{}})
		}
		steps, open = append(steps, path[1:]...), append(open[:k+1:k+1], path[1:]...)
	}
	d = h.withPieces(d, steps)
	trip = d.pointOut(name, "", d.withDevices(steps, first, last))
	trip.Path.Trip = true
	return d, trip, nil
}

func (g *program) called(s Step) (r []*calls.Function) {
	for _, f := range g.functions {
		if f.Owner == s.Ref && f.Title() == s.Function {
			r = append(r, f)
		}
	}
	return r
}
