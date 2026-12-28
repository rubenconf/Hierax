package drawing

import (
	"cmp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

const (
	sketchPieces  = 12
	sketchActions = 7
	sketchSteps   = 7
)

func (h *Facts) sketchFromActions(d *Drawing) {
	g := h.program
	d.Tagline = "Automatic sketch with the classes most related to each other and the real calls in the code."
	describe, utility := g.relations()
	starts, _ := g.roles()
	ids := []string{}
	for id, c := range g.classes {
		if starts[c] || !utility[c] {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		a, b = g.classes[a], g.classes[b]
		if starts[a] != starts[b] {
			return map[bool]int{true: -1, false: 1}[starts[a]]
		}
		return cmp.Or(describe[b]-describe[a], cmp.Compare(a, b))
	})
	foreign := h.talkOutside()
	for _, q := range g.queues {
		if !q.Unsure {
			foreign[q.From.Owner], foreign[q.To.Owner] = true, true
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int {
		valid := func(id string) int {
			return map[bool]int{true: 0, false: 1}[foreign[g.classes[id]] || starts[g.classes[id]]]
		}
		return valid(a) - valid(b)
	})
	if len(g.kinds) > 0 {
		ids = g.balanced(ids)
	}
	chosenOne := map[string]bool{}
	if h.fixed {
		for ids = nil; len(ids) < len(h.kept); {
			ids = append(ids, h.classID(h.kept[len(ids)]))
		}
	}
	for _, id := range ids {
		c := g.classes[id]
		if !h.fixed && (len(chosenOne) >= sketchPieces || !foreign[c] && !starts[c] && describe[c] == 0) {
			break
		}
		chosenOne[c] = true
		d.Nodes = append(d.Nodes, h.piece(c))
	}
	d.Journeys = h.chooseActions(chosenOne)
	for _, c := range h.kept {
		if !chosenOne[c] {
			d.Nodes = append(d.Nodes, h.piece(c))
		}
	}
}

func (g *program) balanced(ids []string) []string {
	room := map[string]int{"start": 2, "screen": 2, "data": 4, "external": 2, "": 6}
	first, others := []string{}, []string{}
	answers := map[string]bool{}
	for _, x := range g.startups {
		answers[x.F.Owner] = answers[x.F.Owner] || x.Kind == "request"
	}
	doors := 2
	for _, id := range ids {
		if c := g.classes[id]; doors > 0 && answers[c] && g.kinds[c] == "" {
			doors--
			room[""]--
			first = append(first, id)
		}
	}
	for _, id := range ids {
		if slices.Contains(first, id) {
			continue
		}
		if k := g.kinds[g.classes[id]]; room[k] > 0 {
			room[k]--
			first = append(first, id)
		} else {
			others = append(others, id)
		}
	}
	return append(first, others...)
}

func (h *Facts) piece(c string) Node {
	id := h.classID(c)
	describe, _ := h.program.relations()
	n := Node{ID: c, Kind: "backend", Name: c, What: h.list[id].Site, Parts: []string{}, Weight: 1 + min(4, describe[c]/25), Refs: []string{id}}
	starts, thread := h.program.roles()
	switch {
	case starts[c]:
		n.Kind, n.Weight = "start", 2
	case h.program.screen[c]:
		n.Kind = "screen"
	case thread[c]:
		n.Kind = "background"
	}
	if k := h.program.kinds[c]; k != "" && k != "helper" {
		n.Kind = k
	}
	if t := h.program.tables[c]; t != "" && plain(t) != plain(c) {
		n.Parts, n.PartSites = append(n.Parts, "table "+t), append(n.PartSites, h.list[id].Site)
	}
	for _, f := range h.methods(c) {
		if (len(f.CallsTo) > 2 || f.Writes) && len(n.Parts) < 4 {
			n.Parts, n.PartSites = append(n.Parts, f.Short()), append(n.PartSites, f.Site)
		}
	}
	return n
}

func (g *program) roles() (starts, thread map[string]bool) {
	starts, thread = map[string]bool{}, map[string]bool{}
	for _, x := range g.startups {
		starts[x.F.Owner] = starts[x.F.Owner] || x.Kind == "startup"
		thread[x.F.Owner] = thread[x.F.Owner] || x.Kind == "thread"
	}
	return starts, thread
}

func (h *Facts) talkOutside() map[string]bool {
	r, x := map[string]bool{}, h.recognize(&Drawing{}, false)
	for _, e := range x.Links {
		for _, t := range e.Code {
			for _, id := range h.order {
				if f := h.program.functions[id]; t.Side == "inside" && f != nil && strings.HasPrefix(f.Site, t.File+":") {
					r[f.Owner] = true
					break
				}
			}
		}
	}
	return r
}

func (h *Facts) methods(cls string) (r []*calls.Function) {
	for _, id := range h.order {
		if f := h.program.functions[id]; f != nil && f.Owner == cls && !f.Creates() && !f.Starts && !strings.HasPrefix(f.Name, "on") {
			r = append(r, f)
		}
	}
	return r
}

func (g *program) relations() (describe map[string]int, utility map[string]bool) {
	describe, utility = map[string]int{}, map[string]bool{}
	using, works := map[string]map[string]bool{}, map[string]bool{}
	for _, x := range g.startups {
		works[x.F.Owner] = true
	}
	for c, k := range g.kinds {
		works[c] = k != "helper"
	}
	for _, q := range g.queues {
		works[q.From.Owner], works[q.To.Owner] = true, true
	}
	for _, f := range g.functions {
		works[f.Owner] = works[f.Owner] || g.loose(f) || len(foreignCalls(f)) > 0
		for _, l := range f.CallsTo {
			if l.To.Owner != f.Owner && matters(l.To) && !l.To.Creates() {
				if using[f.Owner] == nil {
					using[f.Owner] = map[string]bool{}
				}
				using[f.Owner][l.To.Owner] = true
				describe[l.To.Owner]++
				describe[f.Owner]++
			}
		}
	}
	for change := true; change; {
		change = false
		for _, c := range g.classes {
			if !utility[c] && !works[c] {
				useful := true
				for another := range using[c] {
					useful = useful && utility[another]
				}
				utility[c], change = useful, change || useful
			}
		}
	}
	return describe, utility
}

func (h *Facts) chooseActions(chosenOne map[string]bool) []Journey {
	type candidate struct {
		Journey
		order, val int
	}
	g, cs := h.program, []candidate{}
	for _, x := range h.order {
		a, found := g.startups[x]
		order := slices.Index([]string{"startup", "repeats", "click", "request", "thread", "command"}, a.Kind)
		if !found || order < 0 || len(h.only) > 0 && !slices.Contains(h.only, x) {
			continue
		}
		c := candidate{Journey{Name: title(a), When: x}, min(order, 2), 0}
		touches := map[string]bool{}
		for _, f := range g.stepsOf(a.F, chosenOne) {
			touches[f.Owner] = true
			c.Steps = append(c.Steps, Step{Ref: g.id[f]})
		}
		c.val = 10*len(touches) + len(c.Steps)
		if len([]rune(a.Text)) > 30 {
			c.val -= 15
		}
		if len(c.Steps) > 1 {
			cs = append(cs, c)
		}
	}
	slices.SortStableFunc(cs, func(a, b candidate) int { return cmp.Or(a.order-b.order, b.val-a.val) })
	r, done, byKind := []Journey{}, map[string]bool{}, map[int]int{}
	for _, c := range cs {
		if k := c.Steps[0].Ref; len(r) < sketchActions && !done[k] && (c.order == 2 || byKind[c.order] == 0) {
			done[k] = true
			byKind[c.order]++
			r = append(r, c.Journey)
		}
	}
	return r
}

func title(d calls.Trigger) string {
	switch d.Kind {
	case "startup":
		return "The program opens"
	case "repeats":
		if d.Text != "" {
			return d.F.Owner + ": " + d.Text
		}
		return "Over and over"
	case "click":
		return "Use «" + d.Text + "»"
	case "command":
		return "Command " + d.Text
	case "request":
		return "Arrives: " + d.Text
	}
	return "Separate job of " + d.F.Owner
}

func (g *program) stepsOf(f *calls.Function, chosenOne map[string]bool) (r []*calls.Function) {
	seen := map[*calls.Function]bool{f: true}
	var enters func(f *calls.Function)
	enters = func(f *calls.Function) {
		for _, l := range f.CallsTo {
			if seen[l.To] || l.SetsUp || l.Asks {
				continue
			}
			seen[l.To] = true
			if g.id[l.To] != "" && l.To.Owner != f.Owner && chosenOne[l.To.Owner] && !l.To.Creates() && (len(l.To.CallsTo) > 0 || l.To.Says != "" || l.To.Kind != "") && len(r) < sketchSteps {
				r = append(r, l.To)
			}
			if !g.screen[l.To.Owner] || g.screen[f.Owner] {
				enters(l.To)
			}
		}
	}
	enters(f)
	return r
}
