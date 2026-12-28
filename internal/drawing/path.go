package drawing

import (
	"fmt"
	"slices"
	"strings"

	"hierax/internal/calls"
)

type place struct {
	functions []*calls.Function
	foreign   string
}

func (h *Facts) Paint(d *Drawing, from, to string) (base, painted *Drawing, err error) {
	if h.program == nil {
		painted, err = paintPieces(d, from, to)
		return d, painted, err
	}
	origin, err := h.lookup(d, from)
	if err != nil {
		return nil, nil, err
	}
	steps := []Step{}
	if to == "" {
		steps = append(steps, stepOf(origin.functions[0], nil))
	} else {
		destination, err := h.lookup(d, to)
		if err != nil {
			return nil, nil, err
		}
		if steps = h.program.shortestPath(origin.functions, destination.functions); steps == nil {
			if h.program.shortestPath(destination.functions, origin.functions) != nil {
				return nil, nil, fmt.Errorf("no call from %s to %s was found, but there is one the other way round", from, to)
			}
			return nil, nil, fmt.Errorf("no call from %s to %s was found. From %s you can reach: %s", from, to, from, firstOf(h.reaches(origin.functions), 12))
		}
		d = h.withPieces(d, steps)
		steps = d.withDevices(steps, origin.foreign, destination.foreign)
	}
	if to == "" {
		d = h.withPieces(d, steps)
		if origin.foreign != "" {
			steps = []Step{{Node: origin.foreign, Via: []string{}}}
		}
	}
	return d, d.pointOut(from, to, steps), nil
}

func (h *Facts) lookup(d *Drawing, name string) (place, error) {
	g, n := h.program, plain(name)
	if n == "" {
		return place{}, fmt.Errorf("say what to look for")
	}
	for _, x := range d.Nodes {
		if x.Shape == "" || !strings.Contains(plain(x.Name), n) && plain(x.Shape) != n {
			continue
		}
		for _, f := range d.Flows {
			if f.From == x.ID || f.To == x.ID {
				return place{h.functionsOf(d, f.From, f.To), x.ID}, nil
			}
		}
	}
	for _, id := range h.order {
		if x, found := g.startups[id]; found && (x.Text == name || h.list[id].Text == name) {
			return place{functions: []*calls.Function{x.F}}, nil
		}
	}
	same, similar := map[string][]*calls.Function{}, map[string][]*calls.Function{}
	order := []string{}
	record := func(what string, f *calls.Function, exact bool) {
		order = append(order, what)
		if exact {
			same[what] = append(same[what], f)
		} else {
			similar[what] = append(similar[what], f)
		}
	}
	for _, id := range h.order {
		if f := g.functions[id]; f != nil {
			cls, whole := plain(f.Owner), plain(f.Title())
			switch {
			case whole == n:
				return place{functions: []*calls.Function{f}}, nil
			case cls == n || plain(g.tables[f.Owner]) == n:
				record(f.Owner, f, true)
			case plain(f.Name) == n:
				record(f.Owner+"."+f.Name, f, true)
			case strings.Contains(cls, n):
				record(f.Owner, f, false)
			}
		}
		if x, found := g.startups[id]; found && x.Text != "" && strings.Contains(plain(x.Text), n) {
			parts := strings.Fields(plain(x.Text))
			record(h.list[id].Text, x.F, plain(x.Text) == n || parts[len(parts)-1] == n)
		}
	}
	for _, group := range []map[string][]*calls.Function{same, similar} {
		if len(group) == 1 {
			for _, fs := range group {
				return place{functions: fs}, nil
			}
		}
		if len(group) > 1 {
			several := slices.DeleteFunc(slices.Compact(order), func(x string) bool { return group[x] == nil })
			return place{}, fmt.Errorf("«%s» can be several things: %s", name, firstOf(several, 8))
		}
	}
	return place{}, fmt.Errorf("«%s» was not found in the code", name)
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "()", "", "::", ".")

func plain(s string) string { return accents.Replace(strings.ToLower(strings.TrimSpace(s))) }

func (h *Facts) functionsOf(d *Drawing, nodes ...string) (r []*calls.Function) {
	for _, n := range d.Nodes {
		for _, ref := range n.Refs {
			for _, id := range h.order {
				if f := h.program.functions[id]; f != nil && slices.Contains(nodes, n.ID) && f.Owner == h.program.classes[ref] {
					r = append(r, f)
				}
			}
		}
	}
	return r
}

func (g *program) shortestPath(from, to []*calls.Function) []Step {
	type arrival struct {
		cameFrom *calls.Function
		via      calls.Call
	}
	seen, queue := map[*calls.Function]arrival{}, slices.Clone(from)
	for _, f := range from {
		seen[f] = arrival{}
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		if slices.Contains(to, f) {
			r := []Step{}
			for f != nil {
				v := seen[f]
				var via *calls.Call
				if v.cameFrom != nil {
					via = &v.via
				}
				r = append(r, stepOf(f, via))
				f = v.cameFrom
			}
			slices.Reverse(r)
			return r
		}
		for _, l := range f.CallsTo {
			if _, already := seen[l.To]; !already && !l.SetsUp && (!l.Asks || slices.Contains(from, f)) {
				seen[l.To] = arrival{f, l}
				queue = append(queue, l.To)
			}
		}
		for _, q := range g.queues {
			if _, already := seen[q.To]; q.From == f && !already {
				seen[q.To] = arrival{f, calls.Call{To: q.To, Site: q.Takes, Unsure: q.Unsure, Spawns: true, Queue: q.Name}}
				queue = append(queue, q.To)
			}
		}
	}
	return nil
}

func (h *Facts) reaches(from []*calls.Function) (r []string) {
	seen := map[*calls.Function]bool{}
	for queue := slices.Clone(from); len(queue) > 0; queue = queue[1:] {
		f := queue[0]
		if seen[f] {
			continue
		}
		seen[f] = true
		if h.program.id[f] != "" && !slices.Contains(r, f.Owner) {
			r = append(r, f.Owner)
		}
		for _, l := range f.CallsTo {
			if !l.SetsUp && (!l.Asks || slices.Contains(from, f)) {
				queue = append(queue, l.To)
			}
		}
		for _, q := range h.program.queues {
			if q.From == f {
				queue = append(queue, q.To)
			}
		}
	}
	return r
}

func stepOf(f *calls.Function, via *calls.Call) Step {
	p := Step{Ref: f.Owner, Function: f.Title(), Site: f.Site, Table: f.Table, Writes: f.Writes, Via: []string{}}
	if via != nil {
		p.Site, p.Sometimes, p.Unsure, p.Spawns, p.Queue = via.Site, via.Sometimes, via.Unsure, via.Spawns, via.Queue
	}
	return p
}

func (h *Facts) withPieces(d *Drawing, steps []Step) *Drawing {
	putIn := func(d *Drawing) (lacking []string) {
		for i := range steps {
			steps[i].Node = ""
			for _, n := range d.Nodes {
				if slices.ContainsFunc(n.Refs, func(r string) bool { return h.program.classes[r] == steps[i].Ref }) {
					steps[i].Node = n.ID
				}
			}
			if steps[i].Node == "" {
				lacking = append(lacking, steps[i].Ref)
			}
		}
		return lacking
	}
	if lacking := putIn(d); len(lacking) > 0 {
		d = h.Join(d, lacking...)
		putIn(d)
	}
	before := ""
	for i := range steps {
		steps[i].CameFrom = before
		if steps[i].Node != "" {
			before = steps[i].Node
		}
	}
	return d
}

func (d *Drawing) withDevices(steps []Step, from, to string) []Step {
	goes := func(x, y string) bool {
		return slices.ContainsFunc(d.Flows, func(f Flow) bool { return f.From == x && f.To == y })
	}
	if from != "" && goes(from, steps[0].Node) {
		steps[0].CameFrom = from
		steps = append([]Step{{Node: from, Via: []string{}}}, steps...)
	}
	if end := steps[len(steps)-1].Node; to != "" && goes(end, to) {
		steps = append(steps, Step{Node: to, CameFrom: end, Via: []string{}})
	}
	return steps
}

func (d *Drawing) pointOut(from, to string, steps []Step) *Drawing {
	c := d.duplicate()
	c.Flows = slices.Clone(d.Flows)
	for _, p := range steps {
		found := slices.ContainsFunc(c.Flows, func(f Flow) bool {
			return f.From == p.CameFrom && f.To == p.Node || p.Back && f.From == p.Node && f.To == p.CameFrom
		})
		if !found && p.CameFrom != "" && p.Node != "" && p.CameFrom != p.Node {
			c.Flows = append(c.Flows, Flow{From: p.CameFrom, To: p.Node, Seen: true, Skips: true, Secondary: true, Evidence: []string{}, Sites: []string{}, Code: []Chunk{}})
		}
	}
	c.Path = &Journey{Name: from, Steps: steps}
	if to != "" {
		c.Path.Name = from + " → " + to
	}
	return c
}

func paintPieces(d *Drawing, from, to string) (*Drawing, error) {
	lookup := func(name string) (string, error) {
		n := plain(name)
		for _, exact := range []bool{true, false} {
			for _, x := range d.Nodes {
				is := func(s string) bool { return plain(s) == n || !exact && strings.Contains(plain(s), n) }
				if n != "" && (is(x.Name) || slices.ContainsFunc(x.Evidence, func(p Fact) bool { return is(p.Text) })) {
					return x.ID, nil
				}
			}
		}
		return "", fmt.Errorf("«%s» was not found in the drawing", name)
	}
	origin, err := lookup(from)
	if err != nil {
		return nil, err
	}
	if to == "" {
		return d.pointOut(from, "", []Step{{Node: origin, Via: []string{}}}), nil
	}
	destination, err := lookup(to)
	if err != nil {
		return nil, err
	}
	via, queue := map[string]*Flow{origin: nil}, []string{origin}
	for len(queue) > 0 && queue[0] != destination {
		for i, f := range d.Flows {
			if _, already := via[f.To]; f.From == queue[0] && !already {
				via[f.To] = &d.Flows[i]
				queue = append(queue, f.To)
			}
		}
		queue = queue[1:]
	}
	if len(queue) == 0 {
		return nil, fmt.Errorf("no connection from %s to %s was found", from, to)
	}
	steps := []Step{}
	for x := destination; ; x = via[x].From {
		p := Step{Node: x, Via: []string{}}
		if f := via[x]; f != nil {
			p.CameFrom, p.Unsure = f.From, !f.Seen
			p.Function = firstOf(f.Evidence, 2)
		}
		steps = append(steps, p)
		if via[x] == nil {
			break
		}
	}
	slices.Reverse(steps)
	return d.pointOut(from, to, steps), nil
}
